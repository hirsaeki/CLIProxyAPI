package executor

import (
	"bytes"
	"context"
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
	log "github.com/sirupsen/logrus"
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

func TestVertexPayGoPriorityOn429EscalationAndCircuitBreakerFork(t *testing.T) {
	const (
		project = "mock-project-escalation"
		model   = "gemini-3.1-pro-preview"
		action  = "generateContent"
	)

	type recordedAttempt struct {
		location   string
		sharedType string
		reqType    string
	}

	t.Run("escalates-after-standard-sweep-429-and-trips-breaker", func(t *testing.T) {
		now := time.Unix(1000, 0)
		breaker := &helps.VertexPayGoBreakerFork{}
		var attempts []recordedAttempt
		client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			loc := strings.Split(r.URL.Path, "/")[5]
			shared := r.Header.Get(vertexLLMSharedRequestTypeHeaderFork)
			attempts = append(attempts, recordedAttempt{
				location:   loc,
				sharedType: shared,
				reqType:    r.Header.Get(vertexLLMRequestTypeHeaderFork),
			})
			_ = r.Body.Close()
			if shared != vertexlocations.PayGoTierPriorityFork {
				return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(mockGeneric429Fork))}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
		})}

		router := vertexRegionRouteFork{
			automatic:         true,
			tier:              vertexlocations.PayGoTierStandardFork,
			escalateOn429:     true,
			sendSharedHeader:  true,
			priorityLocations: []string{"us", "global"},
			cooldown:          &helps.VertexRegionCooldownFork{},
			breaker:           breaker,
			congestionTTL:     30 * time.Second,
			now:               func() time.Time { return now },
			wait:              func(context.Context, time.Duration) error { return nil },
			delay:             func(int) time.Duration { return time.Second },
			trace:             newVertexRegionTraceFork(context.Background(), model, "us-central1"),
		}
		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("us-central1")+vertexRegionPathFork(project, model, "us-central1", action), strings.NewReader(mockVertexBodyFork))
		if err != nil {
			t.Fatal(err)
		}
		resp, stop, err := router.do(client, req, project, model, action, []string{"us-central1", "global"}, 2, 8*time.Second, func(*http.Request) {}, func(*http.Response, []byte) {})
		if err != nil || !stop || resp == nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("escalation failed: resp=%v stop=%t err=%v", resp, stop, err)
		}
		_ = resp.Body.Close()

		want := []recordedAttempt{
			{location: "us-central1", sharedType: "", reqType: ""},
			{location: "global", sharedType: "", reqType: ""},
			{location: "us", sharedType: "priority", reqType: "shared"},
		}
		if !slices.Equal(attempts, want) {
			t.Fatalf("attempts = %+v, want %+v", attempts, want)
		}
		if !breaker.IsCongested(helps.VertexPayGoBreakerKeyFork{Project: project, Model: model}, now.Add(10*time.Second)) {
			t.Fatal("breaker did not record Standard congestion")
		}

		// Subsequent request while congested routes directly to Priority on first attempt.
		auth := &cliproxyauth.Auth{Metadata: map[string]any{vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoModePriorityOn429Fork}}
		req2, err := http.NewRequest(http.MethodPost, vertexBaseURL("us-central1")+vertexRegionPathFork(project, model, "us-central1", action), strings.NewReader(mockVertexBodyFork))
		if err != nil {
			t.Fatal(err)
		}
		plan := resolveVertexPayGoPlanWithBreakerFork(auth, req2, cliproxyexecutor.Options{}, project, model, "us-central1", action, []byte(mockVertexBodyFork), len(mockVertexBodyFork), breaker, now.Add(5*time.Second))
		if plan.tier != vertexlocations.PayGoTierPriorityFork || plan.location != "us" || !plan.preEscalated {
			t.Fatalf("congested plan = %+v, want direct priority to us", plan)
		}
		if breaker.IsCongested(helps.VertexPayGoBreakerKeyFork{Project: project, Model: model}, now.Add(31*time.Second)) {
			t.Fatal("breaker stayed congested past TTL")
		}
	})

	t.Run("service_tier-precedence-over-model-and-credential-policy", func(t *testing.T) {
		auth := &cliproxyauth.Auth{
			Metadata: map[string]any{
				vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoTierStandardFork,
				vertexlocations.PayGoModelsKeyFork: map[string]any{
					model: vertexlocations.PayGoTierFlexFork,
				},
			},
		}
		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("global")+vertexRegionPathFork(project, model, "global", action), strings.NewReader(mockVertexBodyFork))
		if err != nil {
			t.Fatal(err)
		}
		// Model policy overrides credential default.
		modelPlan := resolveVertexPayGoPlanFork(auth, req, cliproxyexecutor.Options{}, model, "global", action, len(mockVertexBodyFork))
		if modelPlan.tier != vertexlocations.PayGoTierFlexFork {
			t.Fatalf("model policy tier = %q, want flex", modelPlan.tier)
		}
		// Client service_tier=fast overrides model policy -> priority.
		clientPlan := resolveVertexPayGoPlanFork(auth, req, cliproxyexecutor.Options{
			OriginalRequest: []byte(`{"model":"` + model + `","service_tier":"fast"}`),
		}, model, "global", action, len(mockVertexBodyFork))
		if clientPlan.tier != vertexlocations.PayGoTierPriorityFork {
			t.Fatalf("client service_tier=fast -> %q, want priority", clientPlan.tier)
		}
	})
}

func TestVertexPayGoDowngradeLoggingAndUsageTrafficTypeFork(t *testing.T) {
	// Verify ParseGeminiUsage maps ON_DEMAND_PRIORITY / ON_DEMAND_FLEX / ON_DEMAND cleanly.
	for _, trafficType := range []string{"ON_DEMAND_PRIORITY", "ON_DEMAND_FLEX", "ON_DEMAND"} {
		payload := []byte(`{"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":20,"totalTokenCount":30,"trafficType":"` + trafficType + `"}}`)
		detail := helps.ParseGeminiUsage(payload)
		if detail.UpstreamServiceTier != trafficType {
			t.Fatalf("trafficType %s -> UpstreamServiceTier=%q", trafficType, detail.UpstreamServiceTier)
		}
	}

	var buf bytes.Buffer
	origOut := log.StandardLogger().Out
	origLevel := log.StandardLogger().GetLevel()
	log.SetOutput(&buf)
	log.SetLevel(log.InfoLevel)
	defer func() {
		log.SetOutput(origOut)
		log.SetLevel(origLevel)
	}()

	req, _ := http.NewRequest(http.MethodPost, "https://aiplatform.googleapis.com/v1/projects/p/locations/global/publishers/google/models/gemini-3.1-pro-preview:generateContent", nil)
	req.Header.Set(vertexLLMSharedRequestTypeHeaderFork, vertexlocations.PayGoTierPriorityFork)

	// Matching ON_DEMAND_PRIORITY produces no warning.
	observeVertexPayGoUsageFork(context.Background(), req, "gemini-3.1-pro-preview", helps.ParseGeminiUsage([]byte(`{"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"trafficType":"ON_DEMAND_PRIORITY"}}`)))
	if buf.Len() != 0 {
		t.Fatalf("unexpected log for matching priority trafficType: %s", buf.String())
	}

	// Downgraded ON_DEMAND emits structured warning.
	observeVertexPayGoUsageFork(context.Background(), req, "gemini-3.1-pro-preview", helps.ParseGeminiUsage([]byte(`{"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"trafficType":"ON_DEMAND"}}`)))
	if !strings.Contains(buf.String(), "vertex paygo priority downgraded to standard") || !strings.Contains(buf.String(), "ON_DEMAND") {
		t.Fatalf("missing downgrade warning log: %s", buf.String())
	}
}

func TestVertexPayGoRegionBoundResourcesNeverCrossRegionFork(t *testing.T) {
	const (
		project = "mock-project-cached"
		model   = "gemini-3.1-pro-preview"
		action  = "generateContent"
	)
	cachedBody := `{"cachedContent":"projects/mock-project-cached/locations/us-central1/cachedContents/c1","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`
	fileDataBody := `{"contents":[{"role":"user","parts":[{"fileData":{"mimeType":"application/pdf","fileUri":"gs://bucket/doc.pdf"}}]}]}`
	functionResponseFileDataBody := `{"contents":[{"role":"user","parts":[{"functionResponse":{"name":"fetch_doc","response":{"ok":true},"parts":[{"fileData":{"mimeType":"application/pdf","fileUri":"gs://bucket/doc.pdf"}}]}}]}]}`
	functionResponseSnakeFileDataBody := `{"contents":[{"role":"user","parts":[{"function_response":{"name":"fetch_doc","response":{"ok":true},"parts":[{"file_data":{"mime_type":"application/pdf","file_uri":"gs://bucket/doc.pdf"}}]}}]}]}`

	t.Run("regional-primary-cachedContent-priority_on_429-does-not-cross-region", func(t *testing.T) {
		var visited []string
		client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			visited = append(visited, strings.Split(r.URL.Path, "/")[5])
			_ = r.Body.Close()
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(mockGeneric429Fork))}, nil
		})}
		exec := &GeminiVertexExecutor{
			vertexLocations: testVertexEvidenceFork(func(m, loc string, _ time.Time) bool {
				return m == model && slices.Contains([]string{"global", "us", "eu", "us-central1"}, loc)
			}),
		}
		auth := &cliproxyauth.Auth{
			Metadata: map[string]any{
				vertexlocations.ModeKeyFork:      vertexlocations.ModeAutomaticFork,
				vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoModePriorityOn429Fork,
			},
		}
		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("us-central1")+vertexRegionPathFork(project, model, "us-central1", action), strings.NewReader(cachedBody))
		if err != nil {
			t.Fatal(err)
		}
		resp, stop, err := exec.doVertexRegionRequestFork(client, req, auth, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatGemini}, project, model, "us-central1", action, helps.UpstreamRequestLog{Body: []byte(cachedBody)})
		if err != nil || stop || resp == nil || resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("unexpected result: resp=%v stop=%t err=%v", resp, stop, err)
		}
		_ = resp.Body.Close()
		if !slices.Equal(visited, []string{"us-central1"}) {
			t.Fatalf("cachedContent crossed regions: visited=%v, want [us-central1]", visited)
		}
	})

	t.Run("multiregion-primary-cachedContent-priority_on_429-stays-on-primary-only", func(t *testing.T) {
		type attempt struct {
			loc        string
			sharedType string
		}
		var attempts []attempt
		client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			attempts = append(attempts, attempt{
				loc:        strings.Split(r.URL.Path, "/")[5],
				sharedType: r.Header.Get(vertexLLMSharedRequestTypeHeaderFork),
			})
			_ = r.Body.Close()
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(mockGeneric429Fork))}, nil
		})}
		exec := &GeminiVertexExecutor{
			vertexLocations: testVertexEvidenceFork(func(m, loc string, _ time.Time) bool {
				return m == model && slices.Contains([]string{"global", "us", "eu"}, loc)
			}),
		}
		auth := &cliproxyauth.Auth{
			Metadata: map[string]any{
				vertexlocations.ModeKeyFork:      vertexlocations.ModeAutomaticFork,
				vertexlocations.PayGoModeKeyFork: vertexlocations.PayGoModePriorityOn429Fork,
			},
		}
		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("us")+vertexRegionPathFork(project, model, "us", action), strings.NewReader(cachedBody))
		if err != nil {
			t.Fatal(err)
		}
		resp, stop, err := exec.doVertexRegionRequestFork(client, req, auth, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatGemini}, project, model, "us", action, helps.UpstreamRequestLog{Body: []byte(cachedBody)})
		if err != nil || !stop || resp == nil || resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("unexpected result: resp=%v stop=%t err=%v", resp, stop, err)
		}
		_ = resp.Body.Close()
		want := []attempt{
			{loc: "us", sharedType: ""},
			{loc: "us", sharedType: "priority"},
		}
		if !slices.Equal(attempts, want) {
			t.Fatalf("attempts = %+v, want %+v (must not cross to global/eu)", attempts, want)
		}
	})

	t.Run("regional-primary-fileData-and-cachedContent-block-priority-and-flex-rewrite", func(t *testing.T) {
		for _, body := range []string{cachedBody, fileDataBody, functionResponseFileDataBody, functionResponseSnakeFileDataBody} {
			for _, mode := range []string{vertexlocations.PayGoTierPriorityFork, vertexlocations.PayGoTierFlexFork} {
				req, _ := http.NewRequest(http.MethodPost, vertexBaseURL("us-central1")+vertexRegionPathFork(project, model, "us-central1", action), strings.NewReader(body))
				auth := &cliproxyauth.Auth{Metadata: map[string]any{vertexlocations.PayGoModeKeyFork: mode}}
				plan := resolveVertexPayGoPlanWithBreakerFork(auth, req, cliproxyexecutor.Options{}, project, model, "us-central1", action, []byte(body), len(body), nil, time.Now())
				if plan.tier != vertexlocations.PayGoTierStandardFork || plan.location != "us-central1" || plan.fallbackReason != "region_bound_resource" {
					t.Fatalf("mode=%s plan=%+v, want standard fallback on us-central1", mode, plan)
				}
			}
		}
	})
}
