package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// A typed, availability-neutral upstream 502 can be known to the producer
// before the caller cancels on its translated frame. Do not treat a transport
// error caused by the caller, or a credential cooldown hint, as that outcome.
func retainObservedStreamFailureFork(err error) bool {
	return statusCodeFromError(err) == http.StatusBadGateway &&
		errorCodeFromError(err) == transientTransportErrorCode &&
		!isCredentialScopedError(err) && retryAfterFromError(err) == nil &&
		!errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

// Watch only the first terminal error, without delaying closure of the caller's
// stream. As with the ordinary drain, keep reading until the producer stops.
func drainObservedStreamFailureFork(ch <-chan cliproxyexecutor.StreamChunk, record func(error)) {
	if ch == nil {
		return
	}
	go func() {
		for chunk := range ch {
			if chunk.Err == nil {
				continue
			}
			if retainObservedStreamFailureFork(chunk.Err) {
				record(chunk.Err)
			}
			for range ch {
			}
			return
		}
	}()
}

// A translated AI Studio error frame describes the same typed 502 that follows
// it. It is not a separately delivered incomplete response. Do not let it mask
// that outcome, but keep any other incomplete marker in the same chunk.
func isAIStudioObservedFailureFrameFork(payload []byte) bool {
	var match bool
	var event bool
	for _, raw := range bytes.Split(payload, []byte("\n")) {
		line := bytes.TrimSpace(raw)
		if bytes.Equal(line, []byte("event: error")) {
			event = true
			continue
		}
		data := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(data) == 0 || data[0] != '{' {
			continue
		}
		var frame struct {
			Type  string `json:"type"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &frame) == nil && frame.Type == "error" &&
			strings.Contains(frame.Error.Message, "MALFORMED_FUNCTION_CALL") {
			match = true
			continue
		}
		if _, incomplete := jsonObjectCompletionFlags(data); incomplete {
			return false
		}
	}
	return event && match
}

type observedStreamFailureFork struct {
	auth                              *Auth
	provider, resultModel, routeModel string
	opts                              cliproxyexecutor.Options
	accessToken                       string
	start                             time.Time
	ephemeral                         bool
	executionSeq                      uint64
}

// record only handles already observed, transport-only failures after delivery.
func (f observedStreamFailureFork) record(ctx context.Context, m *Manager, err error) error {
	entry := logEntryWithRequestID(ctx)
	warnLogUpstreamFailure(ctx, entry, f.provider, f.resultModel, f.auth, time.Since(f.start), err)
	result := Result{AuthID: f.auth.ID, Provider: f.provider, Model: f.resultModel, RouteModel: f.routeModel, Options: f.opts, AccessToken: f.accessToken, CredentialVersion: f.auth.CredentialVersion, RegistrationEpoch: f.auth.RegistrationEpoch, ExecutionSeq: f.executionSeq, Error: resultErrorFromError(err)}
	action, ok := m.ApplyRequestScopedErrorResult(ctx, f.auth, err, &result)
	m.recordExecutionResult(ctx, result, f.auth, f.ephemeral)
	if ok && !isRequestTerminatedError(err) && !isRequestStopError(err) && !isTOSViolationError(err) {
		if isRequestScopedStop(action, ok) {
			return wrapRequestStopError(err)
		}
		return wrapRequestScopedContinueError(err)
	}
	return err
}

// observeCanceledStreamErrorFork gates the upstream cancellation path on the
// initial context snapshot. A live snapshot must not be reclassified as
// canceled by a later Err call. An already-canceled context stays canceled.
func observeCanceledStreamErrorFork(ctx context.Context, chunk *cliproxyexecutor.StreamChunk, failed *bool, record func(error, error) (error, bool)) error {
	ctxErr := ctx.Err()
	if ctxErr != nil {
		if err, recorded := record(chunk.Err, ctxErr); recorded {
			chunk.Err = err
			*failed = true
			return nil
		}
	}
	return ctxErr
}

type observedStreamRecorderKeyFork struct{}

func withObservedStreamRecorderFork(ctx context.Context, record func(error) bool) context.Context {
	return context.WithValue(ctx, observedStreamRecorderKeyFork{}, record)
}

// Keep the observer independent of the upstream drain recorder signature.
// The optional pairing flag belongs to the upstream recorder, not the fork.
func wrapObservedStreamRecorderFork[T func(error) bool | func(error, bool) bool](ctx context.Context, next T) T {
	if ctx == nil {
		return next
	}
	observe, _ := ctx.Value(observedStreamRecorderKeyFork{}).(func(error) bool)
	if observe == nil {
		return next
	}
	switch fn := any(next).(type) {
	case func(error) bool:
		return any(func(err error) bool { return observe(err) || fn(err) }).(T)
	case func(error, bool) bool:
		return any(func(err error, paired bool) bool { return observe(err) || fn(err, paired) }).(T)
	}
	return next
}

// The fork records an already-presented error, not an error that arrives
// after cancellation of an ordinary successful content chunk.
func containsObservedStreamErrorFrameFork(payload []byte) bool {
	for _, line := range bytes.Split(payload, []byte("\n")) {
		if bytes.Equal(bytes.TrimSpace(line), []byte("event: error")) {
			return true
		}
	}
	return false
}
