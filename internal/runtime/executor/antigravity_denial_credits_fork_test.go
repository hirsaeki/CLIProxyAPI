package executor

import (
	"context"
	"testing"
	"time"

	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

// Load the paid quota fixture before testing request policy. Execute normally
// schedules a background refresh, which need not complete before a denial.
func primeAntigravityDenialTestCreditsFork(t *testing.T, ctx context.Context, exec *AntigravityExecutor, auth *cliproxyauth.Auth) {
	t.Helper()
	t.Cleanup(func() {
		cliproxyauth.SetAntigravityCreditsHintForAuth(auth, cliproxyauth.AntigravityCreditsHint{})
	})
	exec.updateAntigravityCreditsBalance(ctx, auth, metaStringValue(auth.Metadata, "access_token"))
	hint, ok := cliproxyauth.GetAntigravityCreditsHintForAuth(auth)
	if !ok || !hint.Available || !cliproxyauth.IsAntigravityCreditsHintFresh(hint, time.Now()) {
		t.Fatalf("expected a fresh available credits hint after mock quota probe, got %+v (present=%v)", hint, ok)
	}
}
