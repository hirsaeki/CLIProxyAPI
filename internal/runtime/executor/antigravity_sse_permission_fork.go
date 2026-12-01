package executor

import (
	"net/http"

	"github.com/MoeForge/moego/ojson"
)

// antigravitySSEStatusFork retains the upstream mapping except when a
// permission response derived from an ambiguous RPC envelope could quarantine
// a credential. An explicit HTTP 403 keeps the upstream handling.
func antigravitySSEStatusFork(frame ojson.Result) int {
	mapped := antigravityInBandErrorStatusCode(frame)
	if mapped != http.StatusForbidden {
		return mapped
	}
	code, status := frame.Get("code"), frame.Get("status")
	if code.Int() == http.StatusForbidden {
		return mapped
	}
	canonicalStatus := status.Type == ojson.String && status.String() == "PERMISSION_DENIED"
	canonicalCode := code.Type == ojson.Number && code.Raw == "7"
	if ojson.Valid(frame.Raw) &&
		((canonicalCode && (!status.Exists() || canonicalStatus)) || (!code.Exists() && canonicalStatus)) {
		return mapped
	}
	return http.StatusBadGateway
}
