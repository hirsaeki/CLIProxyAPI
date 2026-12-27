package cliproxy

import (
	"context"
	"slices"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/constant"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/pluginhost"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

// resolvePluginModelsForAuth is a narrow fork integration seam that keeps
// native model candidate handling out of upstream-owned service files.
var resolvePluginModelsForAuth = func(host *pluginhost.Host, ctx context.Context, auth *coreauth.Auth, candidates []*ModelInfo) pluginhost.AuthModelResult {
	if host == nil {
		return pluginhost.AuthModelResult{}
	}
	return host.ModelsForAuth(ctx, auth, candidates)
}

// Cached native catalogs must still pass through plugin discovery before the
// upstream fenced-publication shortcut. Candidates retain raw model IDs so
// aliases and prefixes are applied only after the plugin resolves its models.
func (s *Service) tryRegisterPluginModelsForAntigravityHints(ctx context.Context, cfg *config.Config, auth *coreauth.Auth, fence modelRegistrationFence, authKind string, excluded []string, hints antigravityModelCapabilityHints) (bool, bool) {
	if s == nil || s.pluginHost == nil {
		return false, true
	}
	models := filterAntigravityModelsFork(registry.GetAntigravityModels(), hints)
	models = applyAntigravityFetchedModelCapabilitiesFork(models, hints)
	models = s.applyOAuthModelAvailability("antigravity", auth.ID, authKind, models)
	models = applyExcludedModelsFork(models, excluded)
	return s.tryRegisterPluginModelsWithCandidatesFork(ctx, cfg, auth, fence, "antigravity", authKind, excluded, models)
}

func providerHasNativeModelCandidates(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case constant.Gemini,
		constant.GeminiInteractions,
		"vertex",
		"aistudio",
		"antigravity",
		"claude",
		"codex",
		"kimi",
		"xai":
		return true
	default:
		return false
	}
}

// The early, upstream-shaped registration hook handles only providers that
// don't publish a native candidate catalog later in the registration flow.
func (s *Service) tryRegisterPluginModelsBeforeNativeCandidatesFork(ctx context.Context, cfg *config.Config, auth *coreauth.Auth, fence modelRegistrationFence, provider, authKind string, excluded []string) (bool, bool) {
	if providerHasNativeModelCandidates(provider) {
		return false, true
	}
	return s.tryRegisterPluginModelsWithCandidatesFork(ctx, cfg, auth, fence, provider, authKind, excluded, nil)
}

func filterAntigravityModelsFork(models []*ModelInfo, hints antigravityModelCapabilityHints) []*ModelInfo {
	if hints.ModelIDs == nil {
		return models
	}

	filtered := make([]*ModelInfo, 0, len(models))
	for _, model := range models {
		if model != nil {
			if _, ok := hints.ModelIDs[normalizeAntigravityFetchedModelID(model.ID)]; ok {
				filtered = append(filtered, model)
			}
		}
	}
	return filtered
}

func applyAntigravityFetchedModelCapabilitiesFork(models []*ModelInfo, hints antigravityModelCapabilityHints) []*ModelInfo {
	explicitWS := resolvedAntigravityExplicitThinkingWebSearch(hints)
	if len(models) == 0 || (len(hints.WebSearchModelIDs) == 0 && len(hints.modelThinkingLevels) == 0 && len(explicitWS) == 0) {
		return models
	}

	for _, model := range models {
		if model == nil {
			continue
		}
		modelID := normalizeAntigravityFetchedModelID(model.ID)
		if _, ok := hints.WebSearchModelIDs[modelID]; ok {
			model.SupportsWebSearch = true
		}
		explicit, hasExplicit := explicitWS[modelID]
		if !hasExplicit && model.SourceModelID != "" {
			explicit, hasExplicit = explicitWS[normalizeAntigravityFetchedModelID(model.SourceModelID)]
		}
		if hasExplicit {
			ws := explicit
			model.SupportsWebSearch = ws
			if model.NativeCapabilities != nil {
				caps := *model.NativeCapabilities
				caps.WebSearch = &ws
				model.NativeCapabilities = &caps
			} else {
				model.NativeCapabilities = &registry.NativeCapabilities{WebSearch: &ws}
			}
		}
		if level := strings.TrimSpace(hints.modelThinkingLevels[modelID]); level != "" {
			if model.Thinking == nil {
				model.Thinking = &registry.ThinkingSupport{
					Levels: []string{strings.Clone(level)},
				}
			} else if model.Thinking.Min == 0 && model.Thinking.Max == 0 && len(model.Thinking.Levels) > 0 && !slices.Contains(model.Thinking.Levels, level) {
				copyThinking := *model.Thinking
				copyThinking.Levels = append(append([]string(nil), model.Thinking.Levels...), strings.Clone(level))
				model.Thinking = &copyThinking
			}
		}
	}
	return models
}
