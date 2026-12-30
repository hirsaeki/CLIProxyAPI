package auth

import (
	"context"
	"net/http"
	"testing"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

type closedStreamResultHookFork struct {
	NoopHook
	results chan Result
}

func (h closedStreamResultHookFork) OnResult(_ context.Context, result Result) {
	h.results <- result
}

func TestClosedStreamRetainsObservedTransientFailureFork(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hook := closedStreamResultHookFork{results: make(chan Result, 2)}
	manager := NewManager(nil, nil, hook)
	auth, errRegister := manager.Register(t.Context(), &Auth{ID: "closed-stream", Provider: "aistudio"})
	if errRegister != nil {
		t.Fatal(errRegister)
	}
	failureFrame := "event: error\ndata: {\"type\":\"error\",\"error\":{\"message\":\"Gemini response finished with MALFORMED_FUNCTION_CALL\"}}\n\n"
	upstream := make(chan cliproxyexecutor.StreamChunk, 1)
	defer close(upstream)
	res := manager.wrapStreamResult(ctx, auth, auth.Provider, "model", "model", nil,
		[]cliproxyexecutor.StreamChunk{{Payload: []byte(failureFrame)}}, upstream,
		OAuthModelAliasResult{}, false, cliproxyexecutor.Options{}, 0)
	select {
	case chunk := <-res.Chunks:
		if string(chunk.Payload) != failureFrame {
			t.Fatalf("translated error frame = %q", chunk.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("translated error frame not forwarded")
	}
	cancel()
	select {
	case _, open := <-res.Chunks:
		if open {
			t.Fatal("unexpected extra caller chunk")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation must close the caller's stream without waiting for upstream")
	}
	// Queue the typed failure after the consumer is gone, forcing the
	// interleaving that previously lost the conductor result.
	upstream <- cliproxyexecutor.StreamChunk{Err: &Error{
		HTTPStatus: http.StatusBadGateway, Code: transientTransportErrorCode, Message: "upstream zero output",
	}}
	select {
	case got := <-hook.results:
		if got.Success || got.Error == nil || got.Error.Code != transientTransportErrorCode {
			t.Fatalf("unexpected observed result: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("conductor dropped the confirmed upstream failure")
	}
	current, ok := manager.GetByID(auth.ID)
	if !ok || current.Success != 0 || current.Failed != 1 || current.Unavailable || !current.NextRetryAfter.IsZero() {
		t.Fatalf("confirmed failure unexpectedly changed credential availability: %+v", current)
	}
}

func TestAIStudioObservedFailureFrameKeepsOtherIncompleteMarkersFork(t *testing.T) {
	frame := "event: error\ndata: {\"type\":\"error\",\"error\":{\"message\":\"Gemini response finished with MALFORMED_FUNCTION_CALL\"}}\n\n"
	if !isAIStudioObservedFailureFrameFork([]byte(frame)) {
		t.Fatal("AI Studio translated zero-output error must be recognized")
	}
	terminal := "data: {\"type\":\"response.incomplete\",\"response\":{\"status\":\"incomplete\"}}\n\n"
	if isAIStudioObservedFailureFrameFork([]byte(frame + terminal)) {
		t.Fatal("translated frame must not override a genuine incomplete terminal")
	}
}

func TestCanceledOrdinaryPayloadDoesNotRecordUnpaired502Fork(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hook := closedStreamResultHookFork{results: make(chan Result, 2)}
	manager := NewManager(nil, nil, hook)
	auth, err := manager.Register(t.Context(), &Auth{ID: "ordinary-payload", Provider: "aistudio"})
	if err != nil {
		t.Fatal(err)
	}
	upstream := make(chan cliproxyexecutor.StreamChunk)
	res := manager.wrapStreamResult(ctx, auth, auth.Provider, "model", "model", nil,
		[]cliproxyexecutor.StreamChunk{{Payload: []byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\"}\n\n")}},
		upstream, OAuthModelAliasResult{}, false, cliproxyexecutor.Options{}, 0)
	select {
	case <-res.Chunks:
	case <-time.After(time.Second):
		t.Fatal("ordinary payload not forwarded")
	}
	cancel()
	select {
	case _, open := <-res.Chunks:
		if open {
			t.Fatal("unexpected extra chunk")
		}
	case <-time.After(time.Second):
		t.Fatal("stream not closed")
	}
	select {
	case upstream <- cliproxyexecutor.StreamChunk{Err: &Error{HTTPStatus: http.StatusBadGateway, Code: transientTransportErrorCode, Message: "unpaired upstream error"}}:
	case <-time.After(time.Second):
		t.Fatal("drain did not receive error")
	}
	// A second unbuffered send proves the first error was processed.
	select {
	case upstream <- cliproxyexecutor.StreamChunk{}:
	case <-time.After(time.Second):
		t.Fatal("drain did not proceed")
	}
	close(upstream)
	current, ok := manager.GetByID(auth.ID)
	if !ok || current.Failed != 0 || current.Success != 0 || current.Unavailable {
		t.Fatalf("unpaired canceled error changed auth: %+v", current)
	}
	select {
	case got := <-hook.results:
		t.Fatalf("unexpected result: %+v", got)
	default:
	}
}
