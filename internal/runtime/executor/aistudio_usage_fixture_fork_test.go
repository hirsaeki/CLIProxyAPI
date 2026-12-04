package executor

import (
	"context"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
)

type captureAIStudioScopedUsagePluginFork struct {
	authID  string
	records chan usage.Record
}

func (p *captureAIStudioScopedUsagePluginFork) HandleUsage(_ context.Context, record usage.Record) {
	// Usage from a previous test can still be pending when this fixture registers.
	if p == nil || record.Provider != "aistudio" || record.AuthID != p.authID {
		return
	}
	select {
	case p.records <- record:
	default:
	}
}
