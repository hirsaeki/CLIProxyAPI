package executor

import (
	"net/http"
	"strings"

	"github.com/MoeForge/moego/ojson"
)

// classifyAntigravitySSEPermissionFork only opts in to permission policy if
// the in-band response carries evidence in the form expected by the fork.
func classifyAntigravitySSEPermissionFork(frame ojson.Result) (int, bool) {
	code, status := frame.Get("code"), frame.Get("status")
	if code.Type == ojson.Number && code.Raw == "7" &&
		(!status.Exists() || (status.Type == ojson.String && status.String() == "PERMISSION_DENIED")) &&
		ojson.Valid(frame.Raw) {
		return http.StatusForbidden, false
	}
	if int(code.Int()) != http.StatusForbidden &&
		(code.Int() == 7 || strings.EqualFold(strings.TrimSpace(status.String()), "PERMISSION_DENIED")) {
		return http.StatusBadGateway, true
	}
	return antigravityInBandErrorStatusCode(frame), false
}
