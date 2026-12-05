package auth

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// Model cancellation immediately after the conductor observes a live context.
// A second Err check in the same classification then sees cancellation.
type cancelAfterLiveSnapshotFork struct {
	context.Context
	cancel context.CancelFunc
	armed  atomic.Bool
}

func (c *cancelAfterLiveSnapshotFork) Err() error {
	err := c.Context.Err()
	if c.armed.CompareAndSwap(true, false) {
		c.cancel()
	}
	return err
}

func TestObserved502SurvivesCancellationBetweenErrorChecksFork(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := &cancelAfterLiveSnapshotFork{Context: parent, cancel: cancel}
	hook := closedStreamResultHookFork{results: make(chan Result, 2)}
	manager := NewManager(nil, nil, hook)
	auth, err := manager.Register(t.Context(), &Auth{ID: "observed-502", Provider: "aistudio"})
	if err != nil {
		t.Fatal(err)
	}

	upstream := make(chan cliproxyexecutor.StreamChunk, 1)
	defer close(upstream)
	stream := manager.wrapStreamResult(ctx, auth, auth.Provider, "model", "model", nil,
		[]cliproxyexecutor.StreamChunk{{Payload: []byte("event: error\n\n")}}, upstream,
		OAuthModelAliasResult{}, false, cliproxyexecutor.Options{}, 0)
	select {
	case chunk := <-stream.Chunks:
		if string(chunk.Payload) != "event: error\n\n" {
			t.Fatalf("unexpected payload: %q", chunk.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("translated error frame not forwarded")
	}

	ctx.armed.Store(true)
	upstream <- cliproxyexecutor.StreamChunk{Err: &Error{
		HTTPStatus: http.StatusBadGateway, Code: transientTransportErrorCode, Message: "upstream zero output",
	}}

	select {
	case got := <-hook.results:
		if got.Success || got.Error == nil || got.Error.Code != transientTransportErrorCode {
			t.Fatalf("unexpected result: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("observed typed failure was dropped across cancellation")
	}
	current, ok := manager.GetByID(auth.ID)
	if !ok || current.Failed != 1 || current.Success != 0 || current.Unavailable {
		t.Fatalf("expected one availability-neutral failed result: %+v", current)
	}
}
