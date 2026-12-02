package executor

import (
	"context"
	"errors"
	"net/http"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// A translated zero-output error can be known before its typed result reaches
// the conductor. If cancellation leaves an undelivered payload in the single
// producer's buffered channel, replace that payload with the known result.
func configureAIStudioTerminalDeliveryFork(streamUsage *helps.StreamUsageBuffer, out chan cliproxyexecutor.StreamChunk) {
	if cap(out) != 0 {
		streamUsage.SetTranslatedTerminalDeliveryFork(func(ctx context.Context, err error) bool {
			return deliverAIStudioTerminalErrorFork(ctx, err, out)
		})
	}
}

func deliverAIStudioTerminalErrorFork(ctx context.Context, err error, out chan cliproxyexecutor.StreamChunk) bool {
	var terminal statusErr
	if !errors.As(err, &terminal) || terminal.code != http.StatusBadGateway || !terminal.transientTransport {
		return false
	}
	chunk := cliproxyexecutor.StreamChunk{Err: err}
	select {
	case out <- chunk:
		return true
	case <-ctx.Done():
	}
	select {
	case out <- chunk:
		return true
	default:
	}
	// Only this producer sends to out. A competing reader can only make
	// additional capacity available once the caller has canceled.
	select {
	case <-out:
	default:
	}
	out <- chunk
	return true
}
