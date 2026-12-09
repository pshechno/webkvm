package libvirt

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"log/slog"

	"webkvm/internal/models"
)

// isoDirsFn is set once at startup (SetISODirs) by cmd/server/main.go. It
// returns the configured external ISO directories (storage.iso_dirs),
// re-read on every call so hot-reloaded settings apply without restart.
// The libvirt package must not import configstore directly — the getter
// closure keeps the seam one-directional, the same way SetNetStore does.
var (
	isoDirsMu sync.RWMutex
	isoDirsFn func() []string
)

// SetISODirs wires the getter for external ISO directories. Called once
// at startup; a nil fn disables the feature (no external entries, and
// mediaRoots falls back to pools only).
func SetISODirs(fn func() []string) {
	isoDirsMu.Lock()
	defer isoDirsMu.Unlock()
	isoDirsFn = fn
}

// isoDirs returns a normalized, deduplicated snapshot of the configured
// external ISO directories. Never nil for a wired getter; empty when the
// setting is unset or the getter is missing.
func isoDirs() []string {
	isoDirsMu.RLock()
	fn := isoDirsFn
	isoDirsMu.RUnlock()
	if fn == nil {
		return nil
	}
	raw := fn()
	if len(raw) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var dirs []string
	for _, d := range raw {
		d = strings.TrimSpace(d)
		if d == "" || !filepath.IsAbs(d) || strings.Contains(d, "..") {
			continue
		}
		clean := filepath.Clean(d)
		if clean == "/" || seen[clean] {
			continue
		}
		seen[clean] = true
		dirs = append(dirs, clean)
	}
	sort.Strings(dirs)
	return dirs
}

// GetExternalISOs scans the configured external ISO directories and
// returns one entry per .iso/.img file found directly inside them (same
// extension filter as pool-backed ISOs; no recursion). Entries carry
// External=true, their directory in Dir and an empty Pool — they are not
// pool volumes, so they can't be renamed, moved or deleted through
// WebKVM. Fail-open per directory: an unreadable directory logs a
// warning and is skipped rather than failing the whole listing.
func (c *Connector) GetExternalISOs() []models.ISOScanResult {
	dirs := isoDirs()
	if len(dirs) == 0 {
		return nil
	}
	var result []models.ISOScanResult
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			slog.Warn("external_iso_dir_unreadable", "dir", dir, "err", err)
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !isISOPoolFile(e.Name()) {
				continue
			}
			full := filepath.Join(dir, e.Name())
			info, err := os.Stat(full)
			if err != nil || !info.Mode().IsRegular() {
				if err != nil {
					slog.Warn("external_iso_stat_failed", "path", full, "err", err)
				}
				continue
			}
			result = append(result, models.ISOScanResult{
				Path:     full,
				Name:     e.Name(),
				Size:     info.Size(),
				Modified: info.ModTime().Unix(),
				Pool:     "",
				External: true,
				Dir:      dir,
			})
		}
	}
	return result
}
