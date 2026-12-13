package pluginhost

import "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"

// rpcCapabilitiesFork keeps fork fields in the existing capabilities object.
type rpcCapabilitiesFork struct {
	rpcCapabilities
	ModelProviderIdentifiers []string `json:"model_provider_identifiers,omitempty"`
}

// The explicit Capabilities field takes precedence over the embedded base field.
type rpcRegistrationFork struct {
	rpcRegistration
	Capabilities rpcCapabilitiesFork `json:"capabilities"`
}

func rpcCapabilitiesFromPluginFork(plugin pluginapi.Plugin) rpcCapabilitiesFork {
	return rpcCapabilitiesFork{
		rpcCapabilities:          rpcCapabilitiesFromPlugin(plugin),
		ModelProviderIdentifiers: append([]string(nil), plugin.Capabilities.ModelProviderIdentifiers...),
	}
}
