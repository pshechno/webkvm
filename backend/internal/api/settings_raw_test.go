package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"webkvm/internal/audit"
	"webkvm/internal/configstore"
)

func newRawSettingsHandler(t *testing.T) (*configstore.Store, *chi.Mux, *audit.Logger) {
	t.Helper()
	logger, err := audit.New(filepath.Join(t.TempDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logger.Close() })
	// Seed a hand-edited config.json carrying an unknown key, the shape of
	// an upgraded-from-older-schema or manually edited file.
	dir := t.TempDir()
	seed := `{"version":1,"values":{"some.unknown.key":true},"saved_at":"2026-01-01T00:00:00Z"}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := configstore.New(dir, configstore.DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	// A real secret so masking is exercised.
	if _, failed, err := store.SetMany(configstore.Set{"ha.fence_pve_token_secret": "s3cr3t-value"}); err != nil || len(failed) != 0 {
		t.Fatalf("seed secret: err=%v failed=%v", err, failed)
	}
	h := &Handler{settings: store, audit: logger}
	r := chi.NewRouter()
	r.Get("/settings/raw", h.GetSettingsRaw)
	r.Put("/settings/raw", h.PutSettingsRaw)
	return store, r, logger
}

// TestGetSettingsRawMasksSecrets: the raw view carries schema values and any
// unknown keys, but a populated secret comes back masked.
func TestGetSettingsRawMasksSecrets(t *testing.T) {
	_, r, _ := newRawSettingsHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/settings/raw", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Values map[string]any `json:"values"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if got := body.Values["ha.fence_pve_token_secret"]; got != configstore.MaskedSecret {
		t.Fatalf("secret = %v, want mask", got)
	}
	if got := body.Values["server.port"]; got != float64(8080) {
		t.Fatalf("port = %v, want 8080", got)
	}
	if strings.Contains(rec.Body.String(), "s3cr3t-value") {
		t.Fatal("raw response leaked the secret value")
	}
}

// TestPutSettingsRawSyntaxErrorReturnsPosition: a JSON syntax error is a 400
// with a line/column and nothing is saved.
func TestPutSettingsRawSyntaxErrorReturnsPosition(t *testing.T) {
	_, r, _ := newRawSettingsHandler(t)
	body := "{\n  \"server.port\": 9090,\n  broken"
	req := httptest.NewRequest(http.MethodPut, "/settings/raw", strings.NewReader(body))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "line 3") {
		t.Fatalf("body = %s, want line 3", rec.Body.String())
	}
}

// TestPutSettingsRawInvalidValueRejected: any schema violation is a 400 with
// the reason list and NOTHING is persisted — neither the invalid key nor the
// valid ones riding along in the same payload.
func TestPutSettingsRawInvalidValueRejected(t *testing.T) {
	store, r, _ := newRawSettingsHandler(t)
	payload := `{"server.port": 70000, "server.bind_addr": "127.0.0.1"}`
	req := httptest.NewRequest(http.MethodPut, "/settings/raw", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp SettingsRawSaveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if msg, ok := resp.Failed["server.port"]; !ok || msg == "" {
		t.Fatalf("failed = %v, want server.port reason", resp.Failed)
	}
	// All-or-nothing: the valid bind_addr must NOT have been applied either.
	if store.GetString("server.bind_addr") != "0.0.0.0" {
		t.Fatal("valid key applied despite a rejected batch: not all-or-nothing")
	}
}

// TestPutSettingsRawMaskDoesNotOverwriteSecret: submitting the mask back
// leaves the stored secret untouched.
func TestPutSettingsRawMaskDoesNotOverwriteSecret(t *testing.T) {
	store, r, _ := newRawSettingsHandler(t)
	payload := `{"ha.fence_pve_token_secret": "` + configstore.MaskedSecret + `", "server.port": 9090}`
	req := httptest.NewRequest(http.MethodPut, "/settings/raw", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	v, _ := store.Get("ha.fence_pve_token_secret")
	if s, ok := v.(string); !ok || s != "s3cr3t-value" {
		t.Fatalf("secret overwritten with the mask: %v", v)
	}
	if store.GetInt("server.port") != 9090 {
		t.Fatal("valid key in the same payload not applied")
	}
}

// TestPutSettingsRawSuccessAppliesThroughSetMany: a valid payload is applied,
// audited as settings.raw_save and returns the recomputed problem list.
func TestPutSettingsRawSuccessAppliesThroughSetMany(t *testing.T) {
	_, r, logger := newRawSettingsHandler(t)
	payload := `{"server.port": 9090, "some.unknown.key": true}`
	req := httptest.NewRequest(http.MethodPut, "/settings/raw", strings.NewReader(payload))
	req.Header.Set("X-User", "admin")
	req.Header.Set("X-Role", "admin")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp SettingsRawSaveResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Applied) != 1 || resp.Applied[0] != "server.port" {
		t.Fatalf("applied = %v, want [server.port]", resp.Applied)
	}
	rows, _, err := logger.List(audit.ListOptions{}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0].Action != "settings.raw_save" {
		t.Fatalf("audit rows = %+v err = %v", rows, err)
	}
	// The unknown key must survive in the raw view.
	req2 := httptest.NewRequest(http.MethodGet, "/settings/raw", nil)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if !strings.Contains(rec2.Body.String(), "some.unknown.key") {
		t.Fatal("unknown key lost across a raw save")
	}
}
