package api

import (
	"encoding/json"

	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"webkvm/internal/compute"
	"webkvm/internal/models"
	"webkvm/internal/user"
)

func decodeISOList(t *testing.T, w *httptest.ResponseRecorder) []models.ISOScanResult {
	t.Helper()
	var isos []models.ISOScanResult
	if err := json.Unmarshal(w.Body.Bytes(), &isos); err != nil {
		t.Fatalf("decode ISO list: %v (%s)", err, w.Body.String())
	}
	return isos
}

// isoExtBackend is a minimal compute.Backend stub for the external-ISO
// listing and guard tests: everything not overridden panics via the
// embedded nil interface, which is exactly what we want.
type isoExtBackend struct {
	compute.Backend
	pools     []models.StoragePool
	poolISOs  []models.ISOScanResult
	external  []models.ISOScanResult
	deleted   []string
	deleteErr error
}

func (b *isoExtBackend) ListStoragePools() ([]models.StoragePool, error) {
	return b.pools, nil
}
func (b *isoExtBackend) GetISOs(poolName string) ([]models.ISOScanResult, error) {
	return b.poolISOs, nil
}
func (b *isoExtBackend) GetExternalISOs() []models.ISOScanResult { return b.external }
func (b *isoExtBackend) FindVolumeAttachments(pool, name string) ([]models.VolumeAttachment, error) {
	return nil, nil
}
func (b *isoExtBackend) DeleteISO(name, poolName string) error {
	if b.deleteErr != nil {
		return b.deleteErr
	}
	b.deleted = append(b.deleted, poolName+"/"+name)
	return nil
}

func newISOExtHandler(t *testing.T, be *isoExtBackend) *Handler {
	t.Helper()
	us, err := user.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &Handler{userStore: us, compute: be}
}

func isoExtRequest(h *Handler, method, target string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	r.Header.Set("X-User", "admin")
	r.Header.Set("X-Role", models.RoleAdmin)
	w := httptest.NewRecorder()
	h.ListISOs(w, r)
	return w
}

func TestListISOsIncludesExternal(t *testing.T) {
	extDir := filepath.Join(t.TempDir(), "isoshelf")
	be := &isoExtBackend{
		pools:    []models.StoragePool{{Name: "ISOS", Purpose: compute.PoolPurposeISO}},
		poolISOs: []models.ISOScanResult{{Path: "/p/in-pool.iso", Name: "in-pool.iso", Pool: "ISOS"}},
		external: []models.ISOScanResult{{Path: extDir + "/ext.iso", Name: "ext.iso", Pool: "", External: true, Dir: extDir}},
	}
	h := newISOExtHandler(t, be)

	w := isoExtRequest(h, http.MethodGet, "/api/storage/isos")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	isos := decodeISOList(t, w)
	var poolOK, extOK bool
	for _, iso := range isos {
		if iso.External {
			extOK = iso.Name == "ext.iso" && iso.Pool == "" && iso.Dir == extDir
		} else {
			poolOK = iso.Name == "in-pool.iso"
		}
	}
	if !poolOK || !extOK {
		t.Fatalf("listing missing entries: %+v", isos)
	}

	// A pool-specific query stays pool-only: external entries are not
	// pool volumes and must not be duplicated per pool.
	w = isoExtRequest(h, http.MethodGet, "/api/storage/isos?pool=ISOS")
	isos = decodeISOList(t, w)
	if len(isos) != 1 || isos[0].External {
		t.Fatalf("pool query returned %+v, want only the pool volume", isos)
	}
}

func deleteISORequest(h *Handler, pool, name string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Delete("/api/storage/isos/{pool}/{name}", h.DeleteISO)
	req := httptest.NewRequest(http.MethodDelete, "/api/storage/isos/"+pool+"/"+name, nil)
	req.Header.Set("X-User", "admin")
	req.Header.Set("X-Role", models.RoleAdmin)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestDeleteISOExternalRefused(t *testing.T) {
	extDir := t.TempDir()
	be := &isoExtBackend{
		pools:    []models.StoragePool{{Name: "ISOS", Purpose: compute.PoolPurposeISO}},
		poolISOs: []models.ISOScanResult{{Name: "in-pool.iso", Pool: "ISOS"}},
		external: []models.ISOScanResult{{Name: "ext.iso", Pool: "", External: true, Dir: extDir}},
	}
	h := newISOExtHandler(t, be)

	w := deleteISORequest(h, "ISOS", "ext.iso")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("external delete status = %d body=%s", w.Code, w.Body.String())
	}
	if len(be.deleted) != 0 {
		t.Fatalf("external ISO reached DeleteISO: %v", be.deleted)
	}

	// A pool volume with the same name as an external file still wins:
	// the request targets the pool.
	be2 := &isoExtBackend{
		pools:    []models.StoragePool{{Name: "ISOS", Purpose: compute.PoolPurposeISO}},
		poolISOs: []models.ISOScanResult{{Name: "ext.iso", Pool: "ISOS"}},
		external: []models.ISOScanResult{{Name: "ext.iso", External: true, Dir: extDir}},
	}
	h2 := newISOExtHandler(t, be2)
	w2 := deleteISORequest(h2, "ISOS", "ext.iso")
	if w2.Code != http.StatusOK || len(be2.deleted) != 1 {
		t.Fatalf("pool-volume delete status = %d deleted=%v", w2.Code, be2.deleted)
	}
}

func TestListISOsDedupesPoolCoveredExternal(t *testing.T) {
	extDir := filepath.Join(t.TempDir(), "isg-iso-release")
	// A dir pool already serves this directory: the aggregated listing
	// must show each file once (the pool entry wins), not pool + external
	// copies of the same path.
	be := &isoExtBackend{
		pools:    []models.StoragePool{{Name: "isg-iso-release", Path: extDir, Purpose: compute.PoolPurposeISO}},
		poolISOs: []models.ISOScanResult{{Path: extDir + "/same.iso", Name: "same.iso", Pool: "isg-iso-release"}},
		external: []models.ISOScanResult{
			{Path: extDir + "/same.iso", Name: "same.iso", External: true, Dir: extDir},
			{Path: extDir + "/other.iso", Name: "other.iso", External: true, Dir: extDir},
		},
	}
	h := newISOExtHandler(t, be)

	w := isoExtRequest(h, http.MethodGet, "/api/storage/isos")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	isos := decodeISOList(t, w)
	if len(isos) != 2 {
		t.Fatalf("got %d entries (%+v), want 2", len(isos), isos)
	}
	poolCount, otherCount := 0, 0
	for _, iso := range isos {
		if iso.Name == "same.iso" && !iso.External {
			poolCount++
		}
		if iso.Name == "other.iso" && iso.External {
			otherCount++
		}
	}
	if poolCount != 1 || otherCount != 1 {
		t.Fatalf("dedup wrong: poolCount=%d otherCount=%d (%+v)", poolCount, otherCount, isos)
	}
}
