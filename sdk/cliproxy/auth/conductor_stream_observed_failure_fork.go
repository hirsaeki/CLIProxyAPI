package auth

import (
	"context"
	"errors"
	"net/http"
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
