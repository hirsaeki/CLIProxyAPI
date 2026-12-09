package executor

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/vertexlocations"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

const (
	vertexLLMRequestTypeHeaderFork       = "X-Vertex-AI-LLM-Request-Type"
	vertexLLMSharedRequestTypeHeaderFork = "X-Vertex-AI-LLM-Shared-Request-Type"
	vertexServerTimeoutHeaderFork        = "X-Server-Timeout"

	vertexFlexMaxPayloadBytesFork = 20 << 20
	vertexPayGoCongestionTTLFork  = 45 * time.Second
)

var vertexPayGoBreakerFork = &helps.VertexPayGoBreakerFork{}

type vertexPayGoPlanFork struct {
	tier                        string
	location                    string
	sendSharedRequestTypeHeader bool
	flexServerTimeoutSeconds    int
	fallbackReason              string
	escalateOn429               bool
	preEscalated                bool
	regionBound                 bool
	bypass                      bool
}

// vertexPayloadHasRegionBoundResourcesFork reports whether a translated Gemini
// request references region-pinned resources (cachedContent or fileData) that
// must never be re-routed to a different Vertex location.
func vertexPayloadHasRegionBoundResourcesFork(body []byte) bool {
	if len(body) == 0 || !ojson.ValidBytes(body) {
		return false
	}
	root := ojson.ParseBytes(body)
	for _, key := range []string{"cachedContent", "cached_content"} {
		if v := root.Get(key); v.Exists() && strings.TrimSpace(v.String()) != "" {
			return true
		}
	}
	hasFileData := func(content ojson.Result) bool {
		if !content.IsObject() {
			return false
		}
		parts := content.Get("parts")
		if !parts.IsArray() {
			return false
		}
		found := false
		parts.ForEach(func(_, part ojson.Result) bool {
			if part.Get("fileData").Exists() || part.Get("file_data").Exists() {
				found = true
				return false
			}
			for _, responseKey := range []string{"functionResponse", "function_response"} {
				nestedParts := part.Get(responseKey + ".parts")
				if !nestedParts.IsArray() {
					continue
				}
				nestedParts.ForEach(func(_, nested ojson.Result) bool {
					if nested.Get("fileData").Exists() || nested.Get("file_data").Exists() {
						found = true
						return false
					}
					return true
				})
				if found {
					return false
				}
			}
			return true
		})
		return found
	}
	if contents := root.Get("contents"); contents.IsArray() {
		found := false
		contents.ForEach(func(_, item ojson.Result) bool {
			if hasFileData(item) {
				found = true
				return false
			}
			return true
		})
		if found {
			return true
		}
	}
	if hasFileData(root.Get("systemInstruction")) || hasFileData(root.Get("system_instruction")) {
		return true
	}
	return false
}

func vertexPriorityAllowedLocationFork(location string) bool {
	switch strings.ToLower(strings.TrimSpace(location)) {
	case "global", "us", "eu":
		return true
	default:
		return false
	}
}

// vertexPriorityLocationFork maps any Vertex location to a Priority PayGo
// supported endpoint (global, us, eu). Already-supported endpoints are kept.
func vertexPriorityLocationFork(location string) string {
	loc := strings.ToLower(strings.TrimSpace(location))
	switch {
	case loc == "global", loc == "us", loc == "eu":
		return loc
	case strings.HasPrefix(loc, "us-"):
		return "us"
	case strings.HasPrefix(loc, "europe-"):
		return "eu"
	default:
		return "global"
	}
}

// vertexFlexSupportedModelFork reports whether the upstream model ID is in the
// Gemini 3.x family supported by Vertex Flex PayGo (Gemini 2.5 and Gemini 4+
// are not supported).
func vertexFlexSupportedModelFork(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(model))
	if !strings.HasPrefix(lower, "gemini-3.") && !strings.HasPrefix(lower, "gemini-3-") {
		return false
	}
	for _, blocked := range []string{"tts", "live", "embedding"} {
		if strings.Contains(lower, blocked) {
			return false
		}
	}
	return true
}

func vertexServiceTierFromPayloadFork(payload []byte) string {
	if len(payload) == 0 || !ojson.ValidBytes(payload) {
		return ""
	}
	raw := ojson.GetBytesNoCopy(payload, "service_tier")
	if !raw.Exists() || raw.Type != ojson.String {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(raw.String())) {
	case "priority", "fast":
		return vertexlocations.PayGoTierPriorityFork
	case "flex":
		return vertexlocations.PayGoTierFlexFork
	case "standard", "default":
		return vertexlocations.PayGoTierStandardFork
	default:
		return ""
	}
}

func resolveVertexPayGoPlanFork(auth *cliproxyauth.Auth, req *http.Request, opts cliproxyexecutor.Options, model, primary, action string, bodyLen int) vertexPayGoPlanFork {
	return resolveVertexPayGoPlanWithBreakerFork(auth, req, opts, "", model, primary, action, nil, bodyLen, nil, time.Time{})
}

func resolveVertexPayGoPlanWithBreakerFork(auth *cliproxyauth.Auth, req *http.Request, opts cliproxyexecutor.Options, project, model, primary, action string, body []byte, bodyLen int, breaker *helps.VertexPayGoBreakerFork, now time.Time) vertexPayGoPlanFork {
	regionBound := vertexPayloadHasRegionBoundResourcesFork(body)
	plan := vertexPayGoPlanFork{
		tier:        vertexlocations.PayGoTierStandardFork,
		location:    primary,
		regionBound: regionBound,
	}
	if req == nil || (action != "generateContent" && action != "streamGenerateContent") {
		plan.bypass = true
		return plan
	}
	if reqType := strings.ToLower(strings.TrimSpace(req.Header.Get(vertexLLMRequestTypeHeaderFork))); reqType != "" && reqType != vertexlocations.PayGoRequestTypeSharedFork {
		plan.bypass = true
		return plan
	}

	// Precedence: client explicit header/service_tier > per-model policy > credential default.
	requestedMode := ""
	if hdr := strings.ToLower(strings.TrimSpace(req.Header.Get(vertexLLMSharedRequestTypeHeaderFork))); hdr == vertexlocations.PayGoTierPriorityFork || hdr == vertexlocations.PayGoTierFlexFork {
		requestedMode = hdr
	}
	if requestedMode == "" {
		requestedMode = vertexServiceTierFromPayloadFork(opts.OriginalRequest)
	}
	var metadata map[string]any
	if auth != nil {
		metadata = auth.Metadata
	}
	if requestedMode == "" {
		if modelMode, ok := vertexlocations.CredentialPayGoModelModeFork(metadata, model); ok {
			requestedMode = modelMode
		}
	}
	if requestedMode == "" {
		requestedMode, _ = vertexlocations.CredentialPayGoModeFork(metadata)
	}

	sendShared := vertexlocations.CredentialPayGoRequestTypeFork(metadata) == vertexlocations.PayGoRequestTypeSharedFork
	plan.sendSharedRequestTypeHeader = sendShared

	switch requestedMode {
	case vertexlocations.PayGoModePriorityOn429Fork:
		if regionBound && !vertexPriorityAllowedLocationFork(primary) {
			plan.tier = vertexlocations.PayGoTierStandardFork
			plan.location = primary
			plan.fallbackReason = "region_bound_resource"
			return plan
		}
		if breaker != nil && breaker.IsCongested(helps.VertexPayGoBreakerKeyFork{Project: project, Model: model}, now) {
			plan.tier = vertexlocations.PayGoTierPriorityFork
			if regionBound {
				plan.location = primary
			} else {
				plan.location = vertexPriorityLocationFork(primary)
			}
			plan.preEscalated = true
		} else {
			plan.tier = vertexlocations.PayGoTierStandardFork
			plan.location = primary
			plan.escalateOn429 = true
		}
	case vertexlocations.PayGoTierPriorityFork:
		if regionBound && !vertexPriorityAllowedLocationFork(primary) {
			plan.tier = vertexlocations.PayGoTierStandardFork
			plan.location = primary
			plan.fallbackReason = "region_bound_resource"
			return plan
		}
		plan.tier = vertexlocations.PayGoTierPriorityFork
		if regionBound {
			plan.location = primary
		} else {
			plan.location = vertexPriorityLocationFork(primary)
		}
	case vertexlocations.PayGoTierFlexFork:
		if regionBound && !strings.EqualFold(strings.TrimSpace(primary), "global") {
			plan.tier = vertexlocations.PayGoTierStandardFork
			plan.location = primary
			plan.fallbackReason = "region_bound_resource"
			return plan
		}
		if bodyLen > vertexFlexMaxPayloadBytesFork {
			plan.tier = vertexlocations.PayGoTierStandardFork
			plan.location = primary
			plan.fallbackReason = "flex_payload_too_large"
			return plan
		}
		if !vertexFlexSupportedModelFork(model) {
			plan.tier = vertexlocations.PayGoTierStandardFork
			plan.location = primary
			plan.fallbackReason = "flex_model_unsupported"
			return plan
		}
		plan.tier = vertexlocations.PayGoTierFlexFork
		plan.location = "global"
		plan.flexServerTimeoutSeconds = vertexlocations.CredentialFlexServerTimeoutFork(metadata)
	default:
		plan.tier = vertexlocations.PayGoTierStandardFork
		plan.location = primary
	}
	return plan
}

func applyVertexPayGoRequestFork(req *http.Request, plan vertexPayGoPlanFork, project, model, primary, action string) {
	if req == nil || plan.bypass {
		return
	}
	if plan.tier == vertexlocations.PayGoTierStandardFork {
		if plan.fallbackReason != "" {
			sharedVal := strings.ToLower(strings.TrimSpace(req.Header.Get(vertexLLMSharedRequestTypeHeaderFork)))
			if sharedVal == vertexlocations.PayGoTierFlexFork || sharedVal == vertexlocations.PayGoTierPriorityFork {
				req.Header.Del(vertexLLMSharedRequestTypeHeaderFork)
			}
			if strings.EqualFold(strings.TrimSpace(req.Header.Get(vertexLLMRequestTypeHeaderFork)), vertexlocations.PayGoRequestTypeSharedFork) {
				req.Header.Del(vertexLLMRequestTypeHeaderFork)
			}
		}
		return
	}

	if plan.location != "" && plan.location != primary {
		if target, err := url.Parse(vertexBaseURL(plan.location)); err == nil && target.Host != "" {
			req.URL.Scheme = target.Scheme
			req.URL.Host = target.Host
			req.Host = target.Host
			req.URL.Path = vertexRegionPathFork(project, model, plan.location, action)
		}
	}

	req.Header.Set(vertexLLMSharedRequestTypeHeaderFork, plan.tier)
	if plan.sendSharedRequestTypeHeader {
		req.Header.Set(vertexLLMRequestTypeHeaderFork, vertexlocations.PayGoRequestTypeSharedFork)
	} else {
		req.Header.Del(vertexLLMRequestTypeHeaderFork)
	}
	if plan.tier == vertexlocations.PayGoTierFlexFork && plan.flexServerTimeoutSeconds > 0 && strings.TrimSpace(req.Header.Get(vertexServerTimeoutHeaderFork)) == "" {
		req.Header.Set(vertexServerTimeoutHeaderFork, strconv.Itoa(plan.flexServerTimeoutSeconds))
	}
}

func vertexTierFilterLocationsFork(tier string, locations []string) []string {
	switch tier {
	case vertexlocations.PayGoTierFlexFork:
		return []string{"global"}
	case vertexlocations.PayGoTierPriorityFork:
		out := make([]string, 0, min(len(locations), 3))
		for _, loc := range locations {
			if vertexPriorityAllowedLocationFork(loc) {
				out = append(out, loc)
			}
		}
		return out
	default:
		return locations
	}
}

func vertexPriorityEscalationLocationsFork(primary, model string, now time.Time, evidence vertexLocationEvidenceFork, regionBound bool) []string {
	if regionBound {
		if vertexPriorityAllowedLocationFork(primary) {
			return []string{strings.ToLower(strings.TrimSpace(primary))}
		}
		return nil
	}
	first := vertexPriorityLocationFork(primary)
	order := []string{first}
	for _, candidate := range []string{"global", "us", "eu"} {
		if candidate == first {
			continue
		}
		if evidence != nil && evidence.Supports(model, candidate, now) {
			order = append(order, candidate)
		}
	}
	return order
}
