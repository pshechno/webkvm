package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"webkvm/internal/compute"
	"webkvm/internal/configstore"
	"webkvm/internal/models"
	"webkvm/internal/user"
)

// isoDirBackend is a minimal compute.Backend stub: just enough pool data
// for the source-path validators; everything else panics via the
// embedded nil interface.
type isoDirBackend struct {
	compute.Backend
	pools []models.StoragePool
}

func (b *isoDirBackend) ListStoragePools() ([]models.StoragePool, error) {
	return b.pools, nil
}

func newIsoDirHandler(t *testing.T, extDir string, pools []models.StoragePool) *Handler {
	t.Helper()
	settings, err := configstore.New(t.TempDir(), configstore.DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	if _, failed, err := settings.SetMany(map[string]any{
		"storage.iso_dirs": []string{extDir},
	}); err != nil || len(failed) > 0 {
		t.Fatalf("settings: %v %v", err, failed)
	}
	us, err := user.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &Handler{userStore: us, settings: settings, compute: &isoDirBackend{pools: pools}}
}

func isoDirRequest(role string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/vms/x/disks", nil)
	r.Header.Set("X-User", "tester")
	r.Header.Set("X-Role", role)
	return r
}

func TestValidateCdromSourcePathExternalDir(t *testing.T) {
	base := t.TempDir()
	extDir := filepath.Join(base, "isos")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	iso := filepath.Join(extDir, "image.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	qcow2 := filepath.Join(extDir, "data.qcow2")
	if err := os.WriteFile(qcow2, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	poolDir := filepath.Join(base, "pools", "disks")
	if err := os.MkdirAll(poolDir, 0o755); err != nil {
		t.Fatal(err)
	}
	poolISO := filepath.Join(poolDir, "in-pool.iso")
	if err := os.WriteFile(poolISO, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newIsoDirHandler(t, extDir, []models.StoragePool{
		{Name: "disks", Path: poolDir, Purpose: compute.PoolPurposeDisk},
	})

	// An .iso inside a configured external directory is accepted in place.
	got, err := h.validateCdromSourcePath(iso)
	if err != nil {
		t.Fatalf("external iso rejected: %v", err)
	}
	if got != filepath.Clean(iso) {
		t.Fatalf("safePath = %q, want %q", got, filepath.Clean(iso))
	}

	// A pool file keeps working through the same entry point.
	if got, err := h.validateCdromSourcePath(poolISO); err != nil || got == "" {
		t.Fatalf("pool iso rejected: %v", err)
	}

	// A non-ISO image in an external directory is refused: the exemption
	// must never open the door to writable disk images outside pools.
	if _, err := h.validateCdromSourcePath(qcow2); err == nil || !strings.Contains(err.Error(), ".iso/.img") {
		t.Fatalf("qcow2 in external dir accepted: %v", err)
	}

	// A path in neither pools nor configured directories stays closed.
	outside := filepath.Join(base, "elsewhere.iso")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.validateCdromSourcePath(outside); err == nil || !strings.Contains(err.Error(), "external ISO directory") {
		t.Fatalf("outside path accepted: %v", err)
	}

	// Traversal never reaches the exemption.
	if _, err := h.validateCdromSourcePath(filepath.Join(extDir, "..", "..", "escape.iso")); err == nil {
		t.Fatal("traversal path accepted")
	}
}

func TestValidateDiskSourceForCallerCdromExternal(t *testing.T) {
	base := t.TempDir()
	extDir := filepath.Join(base, "isos")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	iso := filepath.Join(extDir, "image.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "elsewhere.iso")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newIsoDirHandler(t, extDir, nil)

	// Admin: cdrom from an external directory works.
	if err := h.validateDiskSourceForCaller(isoDirRequest(models.RoleAdmin), iso, "cdrom"); err != nil {
		t.Fatalf("admin cdrom external iso rejected: %v", err)
	}
	// Operator: the configured directories are admin-curated read-only
	// media — a cdrom may use them without a pool ACL.
	if err := h.validateDiskSourceForCaller(isoDirRequest(models.RoleOperator), iso, "cdrom"); err != nil {
		t.Fatalf("operator cdrom external iso rejected: %v", err)
	}
	// Operator: a DATA disk outside pools stays forbidden.
	if err := h.validateDiskSourceForCaller(isoDirRequest(models.RoleOperator), iso, "disk"); err == nil {
		t.Fatal("operator data disk outside pools accepted")
	}
	// Operator: a cdrom outside every allowed root stays forbidden.
	if err := h.validateDiskSourceForCaller(isoDirRequest(models.RoleOperator), outside, "cdrom"); err == nil {
		t.Fatal("operator cdrom outside allowed roots accepted")
	}
}
