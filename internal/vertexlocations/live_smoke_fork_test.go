package vertexlocations

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"testing"
)

// TestLiveOfficialLocationMatrixFork is deliberately opt-in. It checks the live
// source using the same fetcher and parsers as the native inventory and plugin
// (the plugin's parseLocationMatrix delegates to ParseDiscoveryMatrix).
// Ordinary unit tests stay offline and deterministic.
func TestLiveOfficialLocationMatrixFork(t *testing.T) {
	if os.Getenv("CPA_VERTEX_LIVE_SMOKE") != "1" {
		t.Skip("set CPA_VERTEX_LIVE_SMOKE=1 to check the official live HTML")
	}

	client := &http.Client{CheckRedirect: allowOfficialRedirectFork}
	body, err := fetchOfficialFork(context.Background(), client)
	if err != nil {
		t.Fatalf("fetch official Vertex locations: %v", err)
	}
	t.Logf("official locations HTML: %d bytes", len(body))

	discovery, err := ParseDiscoveryMatrix(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("plugin discovery parser: %v", err)
	}
	inventory, err := parseVerifiedMatrix(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("native failover inventory parser: %v", err)
	}

	// Validate structural coverage without pinning model IDs, which Google
	// can legitimately introduce or retire. Empty documented locations are
	// allowed, including the verified blank Middle East group.
	for _, group := range regionGroupsFork {
		for _, location := range group {
			if _, ok := discovery[location]; !ok {
				t.Errorf("plugin discovery missing location %q", location)
			}
		}
	}
	for _, loc := range []string{"global", "us", "eu"} {
		nativeCount := 0
		for _, regions := range inventory {
			if regions[loc] {
				nativeCount++
			}
		}
		if len(discovery[loc]) == 0 || nativeCount == 0 {
			t.Errorf("%s has no positively supported models: plugin=%d native=%d", loc, len(discovery[loc]), nativeCount)
		}
		t.Logf("%s: plugin=%d native_text=%d", loc, len(discovery[loc]), nativeCount)
	}

	// The broad discovery catalog can include non-text models. Every exact
	// positive native text-model pair must also be visible to the plugin.
	pluginIDs := make(map[string]map[string]bool, len(discovery))
	for location, models := range discovery {
		ids := make(map[string]bool, len(models))
		for _, model := range models {
			ids[model.ID] = true
		}
		pluginIDs[location] = ids
	}
	pairs := 0
	for model, regions := range inventory {
		for location, supported := range regions {
			if !supported {
				continue
			}
			pairs++
			if !pluginIDs[location][model] {
				t.Errorf("plugin discovery missing native support: %s / %s", model, location)
			}
		}
	}
	if pairs == 0 {
		t.Fatal("native inventory has no positive model/location pairs")
	}
	t.Logf("validated %d region groups, %d plugin locations, %d native text model IDs, %d positive native pairs",
		len(regionGroupsFork), len(discovery), len(inventory), pairs)
}
