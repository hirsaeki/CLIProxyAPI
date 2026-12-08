package vertexlocations

import (
	"strconv"
	"strings"
)

const (
	PolicyKeyFork     = "vertex_region_failover"
	ModeKeyFork       = "vertex_region_failover_mode"
	ModeOffFork       = "off"
	ModeAutomaticFork = "automatic"
	ModeLegacyFork    = "legacy"

	PayGoModeKeyFork         = "vertex_paygo_mode"
	PayGoModelsKeyFork       = "vertex_paygo_models"
	PayGoRequestTypeKeyFork  = "vertex_paygo_request_type"
	FlexServerTimeoutKeyFork = "vertex_flex_server_timeout_seconds"

	PayGoTierStandardFork      = "standard"
	PayGoTierPriorityFork      = "priority"
	PayGoTierFlexFork          = "flex"
	PayGoModePriorityOn429Fork = "priority_on_429"

	PayGoRequestTypeSharedFork = "shared"
	PayGoRequestTypeAutoFork   = "auto"

	DefaultFlexServerTimeoutSecondsFork = 600
	MaxFlexServerTimeoutSecondsFork     = 1800
)

// ValidPayGoModeFork reports whether mode is an accepted Vertex PayGo policy value.
func ValidPayGoModeFork(mode string) bool {
	switch mode {
	case PayGoTierStandardFork, PayGoTierPriorityFork, PayGoModePriorityOn429Fork, PayGoTierFlexFork:
		return true
	default:
		return false
	}
}

// CredentialPayGoModelModeFork returns a per-model PayGo mode override when
// configured in metadata[PayGoModelsKeyFork][model].
func CredentialPayGoModelModeFork(metadata map[string]any, model string) (string, bool) {
	if metadata == nil || strings.TrimSpace(model) == "" {
		return "", false
	}
	models, ok := metadata[PayGoModelsKeyFork].(map[string]any)
	if !ok {
		return "", false
	}
	raw, ok := models[model].(string)
	if !ok {
		return "", false
	}
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if !ValidPayGoModeFork(normalized) {
		return "", false
	}
	return normalized, true
}

// CredentialPayGoModeFork returns the normalized PayGo mode configured on a
// Vertex credential. Unknown or malformed values fail closed to standard.
func CredentialPayGoModeFork(metadata map[string]any) (mode string, explicit bool) {
	if metadata == nil {
		return PayGoTierStandardFork, false
	}
	raw, present := metadata[PayGoModeKeyFork]
	if !present {
		return PayGoTierStandardFork, false
	}
	value, ok := raw.(string)
	if !ok {
		return PayGoTierStandardFork, true
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case PayGoTierPriorityFork:
		return PayGoTierPriorityFork, true
	case PayGoTierFlexFork:
		return PayGoTierFlexFork, true
	case PayGoModePriorityOn429Fork:
		return PayGoModePriorityOn429Fork, true
	default:
		return PayGoTierStandardFork, true
	}
}

// CredentialPayGoRequestTypeFork returns whether Vertex PayGo requests should
// send X-Vertex-AI-LLM-Request-Type: shared ("shared", default) or omit it so
// Provisioned Throughput is consumed first ("auto").
func CredentialPayGoRequestTypeFork(metadata map[string]any) string {
	if metadata == nil {
		return PayGoRequestTypeSharedFork
	}
	if raw, ok := metadata[PayGoRequestTypeKeyFork].(string); ok {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case PayGoRequestTypeAutoFork, "pt_first":
			return PayGoRequestTypeAutoFork
		}
	}
	return PayGoRequestTypeSharedFork
}

// CredentialFlexServerTimeoutFork returns the X-Server-Timeout value in seconds
// for Flex PayGo requests, clamped to [1, MaxFlexServerTimeoutSecondsFork].
func CredentialFlexServerTimeoutFork(metadata map[string]any) int {
	if metadata == nil {
		return DefaultFlexServerTimeoutSecondsFork
	}
	raw, present := metadata[FlexServerTimeoutKeyFork]
	if !present {
		return DefaultFlexServerTimeoutSecondsFork
	}
	var seconds int
	switch v := raw.(type) {
	case int:
		seconds = v
	case int64:
		seconds = int(v)
	case float64:
		seconds = int(v)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return DefaultFlexServerTimeoutSecondsFork
		}
		seconds = parsed
	default:
		return DefaultFlexServerTimeoutSecondsFork
	}
	if seconds <= 0 {
		return DefaultFlexServerTimeoutSecondsFork
	}
	if seconds > MaxFlexServerTimeoutSecondsFork {
		return MaxFlexServerTimeoutSecondsFork
	}
	return seconds
}

// CredentialModeFork distinguishes old policies from an explicitly saved mode.
// Invalid explicit values fail closed rather than reactivating a legacy policy.
func CredentialModeFork(metadata map[string]any) (mode string, explicit bool) {
	raw, present := metadata[ModeKeyFork]
	if present {
		if value, ok := raw.(string); ok && value == ModeAutomaticFork {
			return ModeAutomaticFork, true
		}
		return ModeOffFork, true
	}
	if legacy, ok := metadata[PolicyKeyFork].(map[string]any); ok && len(legacy) != 0 {
		return ModeLegacyFork, false
	}
	return ModeOffFork, false
}

// AutomaticCandidatesFork returns a primary-first plan in the fixed order of
// the built-in groups and their columns. Secondary support is checked separately
// against a fresh, exact-model snapshot; this is only a list of safe addresses.
func AutomaticCandidatesFork(primary string) []string {
	if !KnownLocation(primary) {
		return nil
	}
	out := make([]string, 1, len(knownRegionsFork))
	out[0] = primary
	for _, group := range regionGroupsFork {
		for _, location := range group {
			if location != primary {
				out = append(out, location)
			}
		}
	}
	return out
}
