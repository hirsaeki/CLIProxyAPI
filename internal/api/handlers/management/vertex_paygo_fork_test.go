package management

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/vertex"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/vertexlocations"
	fileauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/auth"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestVertexPayGoManagementPersistenceAndRevisionFork(t *testing.T) {
	dir := t.TempDir()
	store := &vertexFailoverStoreFork{FileTokenStore: fileauth.NewFileTokenStore()}
	store.SetBaseDir(dir)
	manager := coreauth.NewManager(store, nil, nil)
	ctx := context.Background()
	account := map[string]any{"project_id": "fixture", "private_key": "synthetic-key-never-expose"}
	record := &coreauth.Auth{
		ID:       testVertexFailoverCredentialFork,
		FileName: testVertexFailoverCredentialFork,
		Provider: "vertex",
		Storage:  &vertex.VertexCredentialStorage{ServiceAccount: account, ProjectID: "fixture", Location: "global", Type: "vertex"},
		Metadata: map[string]any{
			"type":            "vertex",
			"service_account": account,
			"project_id":      "fixture",
			"location":        "global",
		},
	}
	if _, err := manager.Register(ctx, record); err != nil {
		t.Fatal(err)
	}

	call := func(m *coreauth.Manager, method, query, raw string, wantStatus int, wantMode string, wantExplicit bool) string {
		t.Helper()
		h := NewHandlerWithoutConfigFilePath(&config.Config{AuthDir: dir}, m)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(method, "/v8/management/credentials/vertex-paygo"+query, strings.NewReader(raw))
		if method == http.MethodGet {
			h.GetVertexPayGoFork(c)
		} else {
			h.PatchVertexPayGoFork(c)
		}
		if rec.Code != wantStatus {
			t.Fatalf("%s status=%d want=%d body=%s", method, rec.Code, wantStatus, rec.Body.String())
		}
		if wantStatus != http.StatusOK {
			return ""
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid json: %s", rec.Body.String())
		}
		rev, _ := body["revision"].(string)
		if len(body) != 3 || body["paygo_mode"] != wantMode || body["explicit"] != wantExplicit || !validVertexFailoverRevisionFork(rev) || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected response: %s", rec.Body.String())
		}
		return rev
	}

	query := "?name=" + testVertexFailoverCredentialFork
	rev := call(manager, http.MethodGet, query, "", http.StatusOK, vertexlocations.PayGoTierStandardFork, false)

	// Invalid mode rejected with 400.
	call(manager, http.MethodPatch, "", `{"name":"`+testVertexFailoverCredentialFork+`","paygo_mode":"turbo","revision":"`+rev+`"}`, http.StatusBadRequest, "", false)

	// Valid transitions with revision check + conflict on stale revision.
	for _, mode := range []string{
		vertexlocations.PayGoModePriorityOn429Fork,
		vertexlocations.PayGoTierPriorityFork,
		vertexlocations.PayGoTierFlexFork,
		vertexlocations.PayGoTierStandardFork,
	} {
		stale := `{"name":"` + testVertexFailoverCredentialFork + `","paygo_mode":"standard","revision":"` + rev + `"}`
		patch := `{"name":"` + testVertexFailoverCredentialFork + `","paygo_mode":"` + mode + `","revision":"` + rev + `"}`
		rev = call(manager, http.MethodPatch, "", patch, http.StatusOK, mode, true)
		call(manager, http.MethodPatch, "", stale, http.StatusConflict, "", false)

		raw, err := os.ReadFile(filepath.Join(dir, testVertexFailoverCredentialFork))
		if err != nil {
			t.Fatal(err)
		}
		var saved map[string]any
		if err := json.Unmarshal(raw, &saved); err != nil || saved[vertexlocations.PayGoModeKeyFork] != mode {
			t.Fatalf("persisted paygo_mode = %v, want %s", saved[vertexlocations.PayGoModeKeyFork], mode)
		}

		restarted := coreauth.NewManager(store, nil, nil)
		if err := restarted.Load(ctx); err != nil {
			t.Fatal(err)
		}
		call(restarted, http.MethodGet, query, "", http.StatusOK, mode, true)
	}

	// Modifying vertex_paygo_models changes the revision hash directly.
	current, ok := manager.GetByID(testVertexFailoverCredentialFork)
	if !ok {
		t.Fatal("credential missing from manager")
	}
	revBefore, err := vertexFailoverRevisionFork(current)
	if err != nil {
		t.Fatal(err)
	}
	withModels := current.Clone()
	withModels.Metadata[vertexlocations.PayGoModelsKeyFork] = map[string]any{"gemini-3.1-pro-preview": vertexlocations.PayGoTierPriorityFork}
	revAfter, err := vertexFailoverRevisionFork(withModels)
	if err != nil {
		t.Fatal(err)
	}
	if revBefore == revAfter {
		t.Fatal("revision did not change after vertex_paygo_models update")
	}

	// Modifying vertex_paygo_models on disk invalidates the in-flight PATCH with 409.
	path := filepath.Join(dir, testVertexFailoverCredentialFork)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatal(err)
	}
	onDisk[vertexlocations.PayGoModelsKeyFork] = map[string]any{"gemini-3.1-pro-preview": vertexlocations.PayGoTierPriorityFork}
	updatedRaw, err := json.Marshal(onDisk)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, updatedRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	call(manager, http.MethodPatch, "", `{"name":"`+testVertexFailoverCredentialFork+`","paygo_mode":"flex","revision":"`+rev+`"}`, http.StatusConflict, "", false)

	// Reloading the updated credential yields a fresh revision that allows PATCH again.
	reloaded := coreauth.NewManager(store, nil, nil)
	if err := reloaded.Load(ctx); err != nil {
		t.Fatal(err)
	}
	newRev := call(reloaded, http.MethodGet, query, "", http.StatusOK, vertexlocations.PayGoTierStandardFork, true)
	call(reloaded, http.MethodPatch, "", `{"name":"`+testVertexFailoverCredentialFork+`","paygo_mode":"flex","revision":"`+rev+`"}`, http.StatusConflict, "", false)
	call(reloaded, http.MethodPatch, "", `{"name":"`+testVertexFailoverCredentialFork+`","paygo_mode":"flex","revision":"`+newRev+`"}`, http.StatusOK, vertexlocations.PayGoTierFlexFork, true)
}
