package api

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"webkvm/internal/compute"
	"webkvm/internal/config"
	"webkvm/internal/models"
)

func (h *Handler) ListISOs(w http.ResponseWriter, r *http.Request) {
	poolName := r.URL.Query().Get("pool")
	if poolName != "" {
		if !h.poolVisibleTo(r, poolName) {
			jsonResp(w, http.StatusOK, []models.ISOScanResult{})
			return
		}
		isos, err := h.compute.GetISOs(poolName)
		if err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResp(w, http.StatusOK, isos)
		return
	}
	allPools, err := h.compute.ListStoragePools()
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var isos []models.ISOScanResult
	for _, p := range allPools {
		if !h.poolVisibleTo(r, p.Name) {
			continue
		}
		poolISOs, err := h.compute.GetISOs(p.Name)
		if err != nil {
			continue
		}
		isos = append(isos, poolISOs...)
	}
	// External ISO directories (storage.iso_dirs) are appended only to
	// the aggregate listing: their entries are not pool volumes (empty
	// Pool), so per-pool queries stay untouched. An external entry whose
	// path is already covered by a pool volume — a dir pool pointing at
	// a configured directory — is skipped: the same file must not be
	// listed twice, or every keyed ISO list in the UI collides
	// (svelte each_key_duplicate kills the whole render).
	poolPaths := make(map[string]struct{}, len(isos))
	for _, iso := range isos {
		poolPaths[h.canonicalPath(iso.Path)] = struct{}{}
	}
	for _, ext := range h.compute.GetExternalISOs() {
		if _, dup := poolPaths[h.canonicalPath(ext.Path)]; dup {
			continue
		}
		isos = append(isos, ext)
	}
	if isos == nil {
		isos = []models.ISOScanResult{}
	}
	jsonResp(w, http.StatusOK, isos)
}

// canonicalPath best-effort normalizes a path for duplicate detection:
// symlink-resolved on the local host, lexically cleaned everywhere (on a
// remote node the file is not on this host, so symlinks stay unresolved).
func (h *Handler) canonicalPath(p string) string {
	if p == "" {
		return ""
	}
	if !h.isRemote() {
		if real, err := h.evalSymlinks(p); err == nil {
			return filepath.Clean(real)
		}
	}
	return filepath.Clean(p)
}

// rejectExternalISO answers 400 when `name` only exists in the configured
// external ISO directories (not as a pool volume): those files stay on the
// host and are managed outside WebKVM.
func (h *Handler) rejectExternalISO(w http.ResponseWriter, pool, name string) bool {
	// A pool volume with the same name wins: the request targets the
	// pool, and only files that exist solely in an external directory
	// are refused.
	if poolIsos, err := h.compute.GetISOs(pool); err == nil {
		for _, iso := range poolIsos {
			if iso.Name == name {
				return false
			}
		}
	}
	for _, ext := range h.compute.GetExternalISOs() {
		if ext.Name != name {
			continue
		}
		jsonErr(w, http.StatusBadRequest, "external ISO: the file lives in a storage.iso_dirs directory and cannot be deleted or renamed from WebKVM")
		return true
	}
	return false
}

func (h *Handler) DeleteISO(w http.ResponseWriter, r *http.Request) {
	pool := chi.URLParam(r, "pool")
	name := chi.URLParam(r, "name")
	if strings.Contains(name, "..") || strings.Contains(name, "/") || strings.Contains(name, "\\") {
		jsonErr(w, http.StatusBadRequest, "invalid name: path traversal not allowed")
		return
	}
	if pool == "" {
		pool = config.ISOPoolName
	}
	if !h.poolVisibleTo(r, pool) {
		jsonErr(w, http.StatusForbidden, "access denied to storage pool")
		return
	}
	if h.rejectExternalISO(w, pool, name) {
		return
	}
	if atts, err := h.compute.FindVolumeAttachments(pool, name); err == nil && len(atts) > 0 {
		volumeInUse(w, fmt.Sprintf("ISO %s/%s", pool, name), atts)
		return
	}
	if err := h.compute.DeleteISO(name, pool); err != nil {
		if errors.Is(err, compute.ErrVolumeNotFound) || isNotFoundError(err) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResp(w, http.StatusOK, map[string]string{"status": "iso deleted"})
}

func (h *Handler) RenameISO(w http.ResponseWriter, r *http.Request) {
	pool := chi.URLParam(r, "pool")
	name := chi.URLParam(r, "name")
	if strings.Contains(name, "..") || strings.Contains(name, "/") || strings.Contains(name, "\\") {
		jsonErr(w, http.StatusBadRequest, "invalid name: path traversal not allowed")
		return
	}
	if pool == "" {
		pool = config.ISOPoolName
	}
	if !h.poolVisibleTo(r, pool) {
		jsonErr(w, http.StatusForbidden, "access denied to storage pool")
		return
	}
	if h.rejectExternalISO(w, pool, name) {
		return
	}
	var req struct {
		NewName string `json:"new_name"`
	}
	if err := decodeBody(r, &req); err != nil {
		jsonErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.NewName == "" {
		jsonErr(w, http.StatusBadRequest, "new_name is required")
		return
	}
	safeNew, err := safeISOFilename(req.NewName)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.compute.RenameISO(name, safeNew, pool); err != nil {
		if errors.Is(err, compute.ErrVolumeNotFound) {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResp(w, http.StatusOK, map[string]string{"status": "renamed", "name": safeNew})
}
