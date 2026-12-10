package executor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/logging"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/vertexlocations"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
)

func TestVertexRegionRoutingLogsFork(t *testing.T) {
	const project, action = "private-test-project", "generateContent"
	for _, tc := range []struct {
		name, outcome string
		statuses      []int
		generic       bool
		retries       int
		wantPhase     int
		automatic     bool
		hint          string
		firstResult   string
	}{
		{name: "primary-success-quiet", statuses: []int{200}},
		{name: "primary-500", outcome: "upstream_response", statuses: []int{500}, wantPhase: 1},
		{name: "primary-504", outcome: "upstream_response", statuses: []int{504}, wantPhase: 1},
		{name: "502-recovers", outcome: "recovered", statuses: []int{502, 200}, wantPhase: 1},
		{name: "502-exhausted", outcome: "upstream_502_exhausted", statuses: []int{503, 502}, retries: 3, wantPhase: 1},
		{name: "503-recovers", outcome: "recovered", statuses: []int{503, 200}, wantPhase: 1},
		{name: "503-exhausted", outcome: "upstream_503_exhausted", statuses: []int{503, 503}, retries: 3, wantPhase: 1},
		{name: "primary-transport-error", outcome: "transport_error", statuses: []int{0}, wantPhase: 1},
		{name: "generic-hands-off", outcome: "generic_429_native_handoff", statuses: []int{429}, generic: true, wantPhase: 1, firstResult: "generic_429_native_handoff"},
		{name: "sweep-recovers", outcome: "recovered", statuses: []int{429, 200}, wantPhase: 1, firstResult: "regional_capacity_429"},
		{name: "exhausted", outcome: "capacity_exhausted", statuses: []int{429, 429}, wantPhase: 1},
		{name: "phase-two-recovers", outcome: "recovered", statuses: []int{429, 429, 200}, retries: 1, wantPhase: 2},
		{name: "alternate-transport-error", outcome: "transport_error", statuses: []int{429, 0}, wantPhase: 1},
		{name: "alternate-local-error", outcome: "local_prepare_error", statuses: []int{429}, wantPhase: 1},
		{name: "paygo-sweep-recovers", outcome: "recovered", statuses: []int{429, 200}, automatic: true, generic: true, wantPhase: 1, firstResult: "generic_paygo_429"},
		{name: "paygo-hint-cuts-sweep", outcome: "retry_hint_exceeds_budget", statuses: []int{429}, automatic: true, generic: true, hint: "20", wantPhase: 1, firstResult: "generic_paygo_429"},
		{name: "paygo-hint-cuts-phase-two", outcome: "retry_hint_exceeds_budget", statuses: []int{429, 429}, automatic: true, generic: true, hint: "20", retries: 1, wantPhase: 1, firstResult: "generic_paygo_429"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logger, hook := logtest.NewNullLogger()
			now := time.Unix(100, 0)
			p := vertexRegionRouteFork{
				automatic: tc.automatic,
				cooldown:  &helps.VertexRegionCooldownFork{},
				now:       func() time.Time { return now },
				wait:      func(_ context.Context, d time.Duration) error { now = now.Add(d); return nil },
				delay:     func(int) time.Duration { return time.Second },
				trace:     &vertexRegionTraceFork{logger: logger.WithField("model", mockVertexModelFork), primary: "global"},
			}
			sent := 0
			client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				_ = r.Body.Close()
				if sent >= len(tc.statuses) {
					t.Fatal("unexpected upstream attempt")
				}
				status := tc.statuses[sent]
				sent++
				if status == 0 {
					return nil, fmt.Errorf("test-private-transport-error")
				}
				body := "test-private-success-body"
				if status == 429 {
					body = mockCapacityFork
					if tc.generic {
						body = mockGeneric429Fork
					}
				}
				headers := http.Header{"X-Test-Private": []string{"test-private-header"}}
				if tc.hint != "" && sent == len(tc.statuses) {
					headers.Set("Retry-After", tc.hint)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: headers}, nil
			})}
			req, err := http.NewRequest(http.MethodPost, vertexBaseURL("global")+vertexRegionPathFork(project, mockVertexModelFork, "global", action), strings.NewReader(mockVertexBodyFork))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer test-private-token")
			if tc.outcome == "local_prepare_error" {
				getBody := req.GetBody
				req.GetBody = func() (io.ReadCloser, error) {
					if sent > 0 {
						return nil, fmt.Errorf("test-private-local-error")
					}
					return getBody()
				}
			}
			resp, stop, routeErr := p.do(client, req, project, mockVertexModelFork, action, []string{"global", "us"}, tc.retries, 8*time.Second, func(*http.Request) {}, func(*http.Response, []byte) {})
			if tc.name == "primary-500" && (routeErr != nil || resp == nil || resp.StatusCode != 500) {
				t.Fatalf("primary error response changed: response=%v err=%v", resp, routeErr)
			}
			if tc.name == "primary-transport-error" && (resp != nil || routeErr == nil || !strings.Contains(routeErr.Error(), "test-private-transport-error")) {
				t.Fatalf("primary transport result changed: response=%v err=%v", resp, routeErr)
			}
			if resp != nil {
				_ = resp.Body.Close()
			}
			events := hook.AllEntries()
			if tc.outcome == "" {
				if len(events) != 0 {
					t.Fatalf("normal success logged %d diagnostic events", len(events))
				}
				return
			}
			for _, entry := range events {
				line := fmt.Sprint(entry.Message, entry.Data)
				if strings.Contains(line, "test-private-") || strings.Contains(line, project) || strings.Contains(line, "aiplatform.googleapis.com") {
					t.Fatal("diagnostic included private sentinel data")
				}
			}
			if len(events) != sent+1 || stop != (tc.automatic || !tc.generic) {
				t.Fatalf("diagnostic count=%d, sent=%d, stop native=%v", len(events), sent, stop)
			}
			if tc.firstResult != "" && events[0].Data["result"] != tc.firstResult {
				t.Fatalf("first attempt result=%v, want %q", events[0].Data["result"], tc.firstResult)
			}
			terminal := events[len(events)-1]
			lastAttempt := events[len(events)-2]
			wantTerminalStatus := tc.statuses[sent-1]
			if tc.outcome == "local_prepare_error" {
				wantTerminalStatus = 0
			}
			if terminal.Level > log.InfoLevel || !strings.HasPrefix(terminal.Message, "vertex regional routing finished") ||
				terminal.Data["reason"] != tc.outcome || terminal.Data["attempts"] != sent ||
				terminal.Data["status"] != wantTerminalStatus || !strings.HasPrefix(lastAttempt.Message, "vertex regional HTTP attempt") ||
				lastAttempt.Data["phase"] != tc.wantPhase || lastAttempt.Data["attempt"] != sent {
				t.Fatalf("unexpected attempt/terminal: %v / %v", lastAttempt, terminal)
			}
		})
	}
}

func TestVertexRegionBypassed429LogsFork(t *testing.T) {
	logger := log.StandardLogger()
	previous := logger.ReplaceHooks(make(log.LevelHooks))
	t.Cleanup(func() { logger.ReplaceHooks(previous) })
	hook := logtest.NewGlobal()
	const project, action, requestID = "test-private-project", "generateContent", "01969287-6c54-7121-8fa2-ec8903556ce8"
	for _, tc := range []struct {
		mode, reason string
		status       int
		fresh        bool
	}{
		{"off", "policy_off", 429, false},
		{"automatic", "inventory_unavailable", 429, false},
		{"automatic", "no_verified_secondary", 429, true},
		{"automatic", "", 200, false},
	} {
		hook.Reset()
		ctx := logging.WithRequestID(context.Background(), requestID)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, vertexBaseURL("global")+vertexRegionPathFork(project, mockVertexModelFork, "global", action), strings.NewReader(mockVertexBodyFork))
		if err != nil {
			t.Fatal(err)
		}
		auth := &cliproxyauth.Auth{Metadata: map[string]any{vertexlocations.ModeKeyFork: tc.mode}}
		exec := NewGeminiVertexExecutorWithLocationsFork(nil, &vertexlocations.Inventory{})
		if tc.fresh {
			exec.vertexLocations = testVertexEvidenceFork(func(_, _ string, _ time.Time) bool { return false })
		}
		client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			_ = r.Body.Close()
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader("test-private-body")), Header: http.Header{"Retry-After": []string{"17"}}}, nil
		})}
		resp, stop, err := exec.doVertexRegionRequestFork(client, req, auth, cliproxyexecutor.Options{}, project, mockVertexModelFork, "global", action, helps.UpstreamRequestLog{})
		if err != nil || stop || resp == nil || resp.StatusCode != tc.status {
			t.Fatalf("native response not preserved: status=%d, stop=%t, err=%v", tc.status, stop, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || string(body) != "test-private-body" || resp.Header.Get("Retry-After") != "17" {
			t.Fatal("native body or headers not preserved")
		}
		events := hook.AllEntries()
		if tc.reason == "" {
			if len(events) != 0 {
				t.Fatalf("normal native success logged %d events", len(events))
			}
			continue
		}
		if len(events) != 1 || events[0].Data["reason"] != tc.reason || events[0].Data["request_id"] != requestID ||
			events[0].Data["primary_region"] != "global" || events[0].Data["status"] != tc.status || events[0].Data["model"] != nil {
			t.Fatalf("native 429 diagnostic not reported: %v", events)
		}
	}
}

func TestVertexRegionDiagnosticRejectsUntrustedContextIDFork(t *testing.T) {
	ctx := logging.WithRequestID(context.Background(), "private-embedding-identifier")
	trace := newVertexRegionTraceFork(ctx, "gemini-test", "global")
	if data := trace.entry().Data; data["request_id"] != nil {
		t.Fatal("non-CPA request ID emitted")
	}
}

func TestVertexRegion503RetryAfterAndBodyFork(t *testing.T) {
	const project, action = "private-test-project", "generateContent"
	for _, within := range []bool{true, false} {
		t.Run(fmt.Sprint(within), func(t *testing.T) {
			now := time.Unix(100, 0)
			var waits []time.Duration
			var attempts int
			body := &vertex503CountingBodyFork{Reader: strings.NewReader("opaque upstream 503")}
			p := vertexRegionRouteFork{
				cooldown: &helps.VertexRegionCooldownFork{},
				now:      func() time.Time { return now },
				wait: func(_ context.Context, d time.Duration) error {
					waits = append(waits, d)
					now = now.Add(d)
					return nil
				},
				delay: func(int) time.Duration { t.Fatal("503-only sweep entered Phase 2"); return 0 },
			}
			client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				_ = r.Body.Close()
				attempts++
				if attempts == 1 {
					return &http.Response{StatusCode: 503, Body: body, Header: http.Header{"Retry-After": []string{"2"}}}, nil
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("success"))}, nil
			})}
			req, err := http.NewRequest(http.MethodPost, vertexBaseURL("global")+vertexRegionPathFork(project, mockVertexModelFork, "global", action), strings.NewReader(mockVertexBodyFork))
			if err != nil {
				t.Fatal(err)
			}
			window := time.Second
			if within {
				window = 4 * time.Second
			}
			resp, stop, err := p.do(client, req, project, mockVertexModelFork, action, []string{"global", "us"}, 3, window, func(*http.Request) {}, func(*http.Response, []byte) {})
			if err != nil || !stop || resp == nil {
				t.Fatalf("route stopped=%t response=%v err=%v", stop, resp, err)
			}
			defer resp.Body.Close()
			if within {
				if attempts != 2 || resp.StatusCode != 200 || len(waits) != 1 || waits[0] != 2*time.Second || body.closed != 1 {
					t.Fatalf("retry floor/cleanup mismatch: attempts=%d status=%d waits=%v closes=%d", attempts, resp.StatusCode, waits, body.closed)
				}
			} else {
				data, err := io.ReadAll(resp.Body)
				if attempts != 1 || resp.StatusCode != 503 || resp.Header.Get("Retry-After") != "2" ||
					len(waits) != 0 || body.closed != 0 || string(data) != "opaque upstream 503" || err != nil {
					t.Fatalf("did not preserve untouched 503: attempts=%d status=%d waits=%v closes=%d err=%v", attempts, resp.StatusCode, waits, body.closed, err)
				}
			}
			key := helps.VertexRegionKeyFork{Project: project, Model: mockVertexModelFork, Location: "global"}
			if ready := p.cooldown.Ready(key, now); ready.After(now) {
				t.Fatal("503 changed shared regional cooldown")
			}
		})
	}
}

type vertex503CountingBodyFork struct {
	io.Reader
	closed int
}

func (b *vertex503CountingBodyFork) Close() error {
	b.closed++
	return nil
}

func TestVertexRegionLogFormatterVisibilityFork(t *testing.T) {
	var buf bytes.Buffer
	logger := log.New()
	logger.SetOutput(&buf)
	logger.SetFormatter(&logging.LogFormatter{})

	trace := &vertexRegionTraceFork{
		logger:    logger.WithField("primary_region", "global").WithField("model", "gemini-4-carbon"),
		primary:   "global",
		paygoTier: vertexlocations.PayGoTierPriorityFork,
		escalated: true,
	}
	trace.skip("us-east1", 1, "shared_cooldown")
	trace.attempt("global", 1, 429, "generic_paygo_429")
	trace.attempt("us", 2, 200, "recovered")
	trace.finish("recovered", 200)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 formatted log lines, got %d:\n%s", len(lines), buf.String())
	}
	for _, want := range []string{
		"vertex regional candidate skipped",
		"primary_region=global",
		"region=us-east1",
		"phase=1",
		"model=gemini-4-carbon",
		`reason="shared_cooldown"`,
	} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("skip line missing %q: %s", want, lines[0])
		}
	}
	for _, want := range []string{
		"vertex regional HTTP attempt",
		"primary_region=global",
		"region=global",
		"phase=1",
		"attempt=1",
		"status=429",
		"result=generic_paygo_429",
		"paygo_tier=priority",
		"escalated=true",
		"model=gemini-4-carbon",
	} {
		if !strings.Contains(lines[1], want) {
			t.Fatalf("first attempt line missing %q: %s", want, lines[1])
		}
	}
	for _, want := range []string{
		"vertex regional HTTP attempt",
		"primary_region=global",
		"region=us",
		"phase=2",
		"attempt=2",
		"status=200",
		"result=recovered",
		"paygo_tier=priority",
		"escalated=true",
	} {
		if !strings.Contains(lines[2], want) {
			t.Fatalf("second attempt line missing %q: %s", want, lines[2])
		}
	}
	for _, want := range []string{
		"vertex regional routing finished",
		"primary_region=global",
		"attempts=2",
		"status=200",
		"last_region=us",
		"paygo_tier=priority",
		"escalated=true",
		"model=gemini-4-carbon",
		`reason="recovered"`,
	} {
		if !strings.Contains(lines[3], want) {
			t.Fatalf("finish line missing %q: %s", want, lines[3])
		}
	}

	t.Run("sanitizes-unrecognized-region", func(t *testing.T) {
		var sanitizeBuf bytes.Buffer
		sanitizeLogger := log.New()
		sanitizeLogger.SetOutput(&sanitizeBuf)
		sanitizeLogger.SetFormatter(&logging.LogFormatter{})
		badTrace := &vertexRegionTraceFork{
			logger:  sanitizeLogger.WithField("primary_region", "unrecognized"),
			primary: "private/secret-primary",
		}
		badTrace.attempt("private/secret-region", 1, 429, "generic_paygo_429")
		badTrace.finish("paygo_retry_exhausted", 429)
		out := sanitizeBuf.String()
		if strings.Contains(out, "secret-primary") || strings.Contains(out, "secret-region") {
			t.Fatalf("unsanitized region leaked into formatted log: %s", out)
		}
		if !strings.Contains(out, "primary_region=unrecognized") || !strings.Contains(out, "region=unrecognized") || !strings.Contains(out, "last_region=unrecognized") {
			t.Fatalf("expected unrecognized placeholders in formatted log: %s", out)
		}
	})

	t.Run("paygo-downgrade-warning", func(t *testing.T) {
		std := log.StandardLogger()
		prevOut := std.Out
		prevFmt := std.Formatter
		var warnBuf bytes.Buffer
		std.SetOutput(&warnBuf)
		std.SetFormatter(&logging.LogFormatter{})
		t.Cleanup(func() {
			std.SetOutput(prevOut)
			std.SetFormatter(prevFmt)
		})

		req, err := http.NewRequest(http.MethodPost, vertexBaseURL("global")+"/v1/test", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(vertexLLMSharedRequestTypeHeaderFork, vertexlocations.PayGoTierPriorityFork)
		observeVertexPayGoUsageFork(context.Background(), req, "gemini-4-carbon", usage.Detail{UpstreamServiceTier: "ON_DEMAND"})
		out := warnBuf.String()
		for _, want := range []string{
			"vertex paygo priority downgraded to standard",
			"requested_tier=priority",
			"actual_traffic_type=ON_DEMAND",
			"model=gemini-4-carbon",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("downgrade warning missing %q: %s", want, out)
			}
		}
	})
}
