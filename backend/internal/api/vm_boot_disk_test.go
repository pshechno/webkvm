package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"webkvm/internal/audit"
	"webkvm/internal/compute"
	"webkvm/internal/models"
)

type bootDiskBackend struct {
	compute.Backend
	vm      models.VM
	pinned  string
	callErr error
}

func (b *bootDiskBackend) GetDomain(string) (models.VM, error) { return b.vm, nil }

func (b *bootDiskBackend) SetBootDisk(_ string, target string) error {
	if b.callErr != nil {
		return b.callErr
	}
	b.pinned = target
	return nil
}

func newBootDiskHandler(t *testing.T, b *bootDiskBackend) (http.Handler, *audit.Logger) {
	t.Helper()
	logger, err := audit.New(filepath.Join(t.TempDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logger.Close() })
	h := &Handler{compute: b, audit: logger}
	r := chi.NewRouter()
	r.Post("/vms/{id}/boot-disk", h.SetBootDisk)
	return r, logger
}

func bootDiskRequest(handler http.Handler, id, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/vms/"+id+"/boot-disk", strings.NewReader(body))
	req.Header.Set("X-User", "tester")
	req.Header.Set("X-Role", models.RoleAdmin)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestSetBootDiskSuccessAndAudit(t *testing.T) {
	backend := &bootDiskBackend{vm: models.VM{
		ID: "vm-1", Name: "web", Type: "vm",
		Disks: []models.DiskInfo{
			{Target: "vda", Device: "disk"},
			{Target: "vdb", Device: "disk"},
			{Target: "sda", Device: "cdrom"},
		},
	}}
	handler, logger := newBootDiskHandler(t, backend)
	rec := bootDiskRequest(handler, "vm-1", `{"target":"vdb"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if backend.pinned != "vdb" {
		t.Errorf("SetBootDisk target = %q, want vdb", backend.pinned)
	}
	rows, _, err := logger.List(audit.ListOptions{}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0].Action != "vm.boot_disk_set" {
		t.Fatalf("audit rows = %+v, error = %v", rows, err)
	}
	if rows[0].Detail["target"] != "vdb" {
		t.Errorf("audit detail target = %v, want vdb", rows[0].Detail["target"])
	}
}

func TestSetBootDiskValidation(t *testing.T) {
	backend := &bootDiskBackend{vm: models.VM{
		ID: "vm-1", Type: "vm",
		Disks: []models.DiskInfo{
			{Target: "vda", Device: "disk"},
			{Target: "sda", Device: "cdrom"},
		},
	}}
	handler, _ := newBootDiskHandler(t, backend)

	for name, body := range map[string]string{
		"empty target":   `{}`,
		"blank target":   `{"target":"  "}`,
		"unknown target": `{"target":"vdz"}`,
		"cdrom target":   `{"target":"sda"}`,
		"bad json":       `{`,
	} {
		t.Run(name, func(t *testing.T) {
			rec := bootDiskRequest(handler, "vm-1", body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s, want 400", rec.Code, rec.Body.String())
			}
			if backend.pinned != "" {
				t.Errorf("SetBootDisk must not be called, got target %q", backend.pinned)
			}
		})
	}
}

func TestSetBootDiskNotFound(t *testing.T) {
	backend := &bootDiskBackend{
		vm:      models.VM{ID: "vm-1", Type: "vm", Disks: []models.DiskInfo{{Target: "vda", Device: "disk"}}},
		callErr: compute.ErrNotFound,
	}
	handler, _ := newBootDiskHandler(t, backend)
	rec := bootDiskRequest(handler, "missing", `{"target":"vda"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
