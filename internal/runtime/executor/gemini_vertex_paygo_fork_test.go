package executor

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/vertexlocations"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestVertexRegionAgentToolFailoverFork(t *testing.T) {
	const (
		project = "mock-project"
		model   = "gemini-3.1-pro-preview"
		action  = "streamGenerateContent"
	)
	toolBody := `{"contents":[{"role":"user","parts":[{"text":"list files"}]}],"tools":[{"functionDeclarations":[{"name":"ls"}]}]}`

	for _, format := range []sdktranslator.Format{sdktranslator.FormatClaude, sdktranslator.FormatOpenAIResponse} {
		t.Run(string(format), func(t *testing.T) {
			var locations []string
			client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				loc := strings.Split(r.URL.Path, "/")[5]
				locations = append(locations, loc)
				_ = r.Body.Close()
				if len(locations) == 1 {
					return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(mockGeneric429Fork))}, nil
				}
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
			})}

			exec := &GeminiVertexExecutor{
				vertexLocations: testVertexEvidenceFork(func(m, loc string, _ time.Time) bool {
					return m == model && (loc == "global" || loc == "us")
				}),
			}
			auth := &cliproxyauth.Auth{
				Metadata: map[string]any{
					vertexlocations.ModeKeyFork: vertexlocations.ModeAutomaticFork,
				},
			}
			req, err := http.NewRequest(http.MethodPost, vertexBaseURL("global")+vertexRegionPathFork(project, model, "global", action)+"?alt=sse", strings.NewReader(toolBody))
			if err != nil {
				t.Fatal(err)
			}
			resp, stop, err := exec.doVertexRegionRequestFork(client, req, auth, cliproxyexecutor.Options{SourceFormat: format}, project, model, "global", action, helps.UpstreamRequestLog{Body: []byte(toolBody)})
			if err != nil || !stop || resp == nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("failover failed: resp=%v stop=%t err=%v", resp, stop, err)
			}
			_ = resp.Body.Close()
			if !slices.Equal(locations, []string{"global", "us"}) {
				t.Fatalf("locations = %v, want [global us]", locations)
			}
		})
	}
}

func TestVertexPayGoPriorityLocationAndHeadersFork(t *testing.T) {
	cases := []struct {
		name     string
		primary  string
		wantLoc  string
		wantHost string
	}{
		{"global-kept", "global", "global", "aiplatform.googleapis.com"},
		{"us-kept", "us", "us", "aiplatform.us.rep.googleapis.com"},
		{"eu-kept", "eu", "eu", "aiplatform.eu.rep.googleapis.com"},
		{"us-regional-mapped", "us-central1", "us", "aiplatform.us.rep.googleapis.com"},
		{"eu-regional-mapped", "europe-west4", "eu", "aiplatform.eu.rep.googleapis.com"},
		{"asia-mapped-global", "asia-northeast1", "global", "aiplatform.googleapis.com"},
	}

	const (
		project = "mock-project"
		model   = "gemini-3.1-pro-preview"
		action  = "streamGenerateContent"
	)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotHost, gotPath, gotQuery, gotReqType, gotSharedType string
			client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				gotHost = r.URL.Host
				gotPath = r.URL.Path
				gotQuery = r.URL.RawQuery
				gotReqType = r.Header.Get(vertexLLMRequestTypeHeaderFork)
				gotSharedType = r.Header.Get(vertexLLMSharedRequestTypeHeaderFork)
				_ = r.Body.Close()
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})}

			exec := &GeminiVertexExecutor{}
			auth := &cliproxyauth.Auth{
				Metadata: map[string]any{
					vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoTierPriorityFork,
				},
			}
			req, err := http.NewRequest(http.MethodPost, vertexBaseURL(tc.primary)+vertexRegionPathFork(project, model, tc.primary, action)+"?alt=sse", strings.NewReader(mockVertexBodyFork))
			if err != nil {
				t.Fatal(err)
			}
			resp, _, err := exec.doVertexRegionRequestFork(client, req, auth, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatGemini}, project, model, tc.primary, action, helps.UpstreamRequestLog{Body: []byte(mockVertexBodyFork)})
			if err != nil || resp == nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("request failed: resp=%v err=%v", resp, err)
			}
			_ = resp.Body.Close()

			wantPath := vertexRegionPathFork(project, model, tc.wantLoc, action)
			if gotHost != tc.wantHost || gotPath != wantPath || gotQuery != "alt=sse" {
				t.Fatalf("url = https://%s%s?%s, want https://%s%s?alt=sse", gotHost, gotPath, gotQuery, tc.wantHost, wantPath)
			}
			if gotSharedType != "priority" || gotReqType != "shared" {
				t.Fatalf("headers shared=%q reqType=%q, want priority/shared", gotSharedType, gotReqType)
			}
		})
	}
}

func TestVertexPayGoPriorityFailoverFiltersToMultiRegionOnlyFork(t *testing.T) {
	const (
		project = "mock-project"
		model   = "gemini-3.1-pro-preview"
		action  = "generateContent"
	)
	var visited []string
	client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		loc := strings.Split(r.URL.Path, "/")[5]
		visited = append(visited, loc)
		_ = r.Body.Close()
		if len(visited) < 3 {
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(mockGeneric429Fork))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}

	exec := &GeminiVertexExecutor{
		vertexLocations: testVertexEvidenceFork(func(m, loc string, _ time.Time) bool {
			return m == model && slices.Contains([]string{"global", "us", "eu", "us-central1", "asia-northeast1"}, loc)
		}),
	}
	auth := &cliproxyauth.Auth{
		Metadata: map[string]any{
			vertexlocations.ModeKeyFork:      vertexlocations.ModeAutomaticFork,
			vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoTierPriorityFork,
		},
	}
	req, err := http.NewRequest(http.MethodPost, vertexBaseURL("asia-northeast1")+vertexRegionPathFork(project, model, "asia-northeast1", action), strings.NewReader(mockVertexBodyFork))
	if err != nil {
		t.Fatal(err)
	}
	resp, stop, err := exec.doVertexRegionRequestFork(client, req, auth, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatGemini}, project, model, "asia-northeast1", action, helps.UpstreamRequestLog{Body: []byte(mockVertexBodyFork)})
	if err != nil || !stop || resp == nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("priority failover failed: resp=%v stop=%t err=%v", resp, stop, err)
	}
	_ = resp.Body.Close()
	if !slices.Equal(visited, []string{"global", "us", "eu"}) {
		t.Fatalf("visited = %v, want [global us eu]", visited)
	}
}

func TestVertexPayGoFlexGuardsAndTimeoutFork(t *testing.T) {
	const (
		project = "mock-project"
		action  = "generateContent"
	)

	t.Run("supported-model-forces-global-and-timeout", func(t *testing.T) {
		const model = "gemini-3.1-pro-preview"
		var gotHost, gotPath, gotReqType, gotSharedType, gotTimeout string
		client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			gotHost = r.URL.Host
			gotPath = r.URL.Path
			gotReqType = r.Header.Get(vertexLLMRequestTypeHeaderFork)
			gotSharedType = r.Header.Get(vertexLLMSharedRequestTypeHeaderFork)
			gotTimeout = r.Header.Get(vertexServerTimeoutHeaderFork)
			_ = r.Body.Close()
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})}

		exec := &GeminiVertexExecutor{}
		auth := &cliproxyauth.Auth{
			Metadata: map[string]any{
				vertexlocations.PayGoModeKeyFork:         vertexlocations.PayGoTierFlexFork,
				vertexlocations.FlexServerTimeoutKeyFork: 1200,
			},
		}
		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("us-central1")+vertexRegionPathFork(project, model, "us-central1", action), strings.NewReader(mockVertexBodyFork))
		if err != nil {
			t.Fatal(err)
		}
		resp, _, err := exec.doVertexRegionRequestFork(client, req, auth, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatGemini}, project, model, "us-central1", action, helps.UpstreamRequestLog{Body: []byte(mockVertexBodyFork)})
		if err != nil || resp == nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("flex request failed: resp=%v err=%v", resp, err)
		}
		_ = resp.Body.Close()

		if gotHost != "aiplatform.googleapis.com" || gotPath != vertexRegionPathFork(project, model, "global", action) {
			t.Fatalf("flex target = https://%s%s, want global", gotHost, gotPath)
		}
		if gotSharedType != "flex" || gotReqType != "shared" || gotTimeout != "1200" {
			t.Fatalf("flex headers = shared:%q reqType:%q timeout:%q", gotSharedType, gotReqType, gotTimeout)
		}
	})

	t.Run("unsupported-model-falls-back-to-standard", func(t *testing.T) {
		for _, model := range []string{"gemini-2.5-pro", "gemini-4-argon"} {
			req, err := http.NewRequest(http.MethodPost, vertexBaseURL("us-central1")+vertexRegionPathFork(project, model, "us-central1", action), strings.NewReader(mockVertexBodyFork))
			if err != nil {
				t.Fatal(err)
			}
			auth := &cliproxyauth.Auth{Metadata: map[string]any{vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoTierFlexFork}}
			plan := resolveVertexPayGoPlanFork(auth, req, cliproxyexecutor.Options{}, model, "us-central1", action, len(mockVertexBodyFork))
			if plan.tier != vertexlocations.PayGoTierStandardFork || plan.location != "us-central1" || plan.fallbackReason != "flex_model_unsupported" {
				t.Fatalf("model %s plan = %+v, want standard fallback", model, plan)
			}
		}
	})

	t.Run("oversized-payload-falls-back-to-standard", func(t *testing.T) {
		const model = "gemini-3-flash-preview"
		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("us")+vertexRegionPathFork(project, model, "us", action), strings.NewReader(mockVertexBodyFork))
		if err != nil {
			t.Fatal(err)
		}
		auth := &cliproxyauth.Auth{Metadata: map[string]any{vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoTierFlexFork}}
		plan := resolveVertexPayGoPlanFork(auth, req, cliproxyexecutor.Options{}, model, "us", action, vertexFlexMaxPayloadBytesFork+1)
		if plan.tier != vertexlocations.PayGoTierStandardFork || plan.location != "us" || plan.fallbackReason != "flex_payload_too_large" {
			t.Fatalf("oversized plan = %+v, want standard fallback", plan)
		}
	})
}

func TestVertexPayGoHeaderEligibilityAndDedicatedBypassFork(t *testing.T) {
	const (
		project = "mock-project"
		model   = "gemini-3.1-pro-preview"
		action  = "generateContent"
	)

	makeReq := func(headers map[string]string) *http.Request {
		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("global")+vertexRegionPathFork(project, model, "global", action), strings.NewReader(mockVertexBodyFork))
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return req
	}

	if !vertexRegionRequestEligibleFork(makeReq(map[string]string{
		vertexLLMRequestTypeHeaderFork:       "shared",
		vertexLLMSharedRequestTypeHeaderFork: "priority",
	}), project, model, "global", action) {
		t.Fatal("CPA-managed shared/priority headers should be eligible for failover")
	}

	dedicatedReq := makeReq(map[string]string{vertexLLMRequestTypeHeaderFork: "dedicated"})
	if vertexRegionRequestEligibleFork(dedicatedReq, project, model, "global", action) {
		t.Fatal("dedicated Provisioned Throughput header must not be eligible for failover")
	}
	auth := &cliproxyauth.Auth{Metadata: map[string]any{vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoTierPriorityFork}}
	plan := resolveVertexPayGoPlanFork(auth, dedicatedReq, cliproxyexecutor.Options{}, model, "global", action, len(mockVertexBodyFork))
	if !plan.bypass {
		t.Fatal("dedicated header must bypass PayGo injection")
	}

	autoReq := makeReq(map[string]string{vertexLLMRequestTypeHeaderFork: "shared"})
	autoAuth := &cliproxyauth.Auth{Metadata: map[string]any{
		vertexlocations.PayGoModeKeyFork:        vertexlocations.PayGoTierPriorityFork,
		vertexlocations.PayGoRequestTypeKeyFork: vertexlocations.PayGoRequestTypeAutoFork,
	}}
	autoPlan := resolveVertexPayGoPlanFork(autoAuth, autoReq, cliproxyexecutor.Options{}, model, "global", action, len(mockVertexBodyFork))
	applyVertexPayGoRequestFork(autoReq, autoPlan, project, model, "global", action)
	if got := autoReq.Header.Get(vertexLLMRequestTypeHeaderFork); got != "" {
		t.Fatalf("auto request_type kept stale X-Vertex-AI-LLM-Request-Type=%q, want empty", got)
	}
	if got := autoReq.Header.Get(vertexLLMSharedRequestTypeHeaderFork); got != "priority" {
		t.Fatalf("auto request_type shared header = %q, want priority", got)
	}
}
