package libvirt

import (
	"os"
	"path/filepath"
	"testing"

	"webkvm/internal/config"
	"webkvm/internal/models"
)

func setISODirsForTest(t *testing.T, dirs []string) {
	t.Helper()
	SetISODirs(func() []string { return dirs })
	t.Cleanup(func() { SetISODirs(nil) })
}

func TestGetExternalISOs(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ubuntu.iso"), make([]byte, 10), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir.iso"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "does-not-exist")

	setISODirsForTest(t, []string{dir, missing})
	c := &Connector{}

	got := c.GetExternalISOs()
	if len(got) != 1 {
		t.Fatalf("GetExternalISOs = %+v, want exactly ubuntu.iso", got)
	}
	e := got[0]
	if !e.External || e.Pool != "" || e.Dir != dir || e.Name != "ubuntu.iso" || e.Size != 10 {
		t.Fatalf("entry = %+v", e)
	}
	if e.Modified <= 0 {
		t.Fatalf("entry missing mtime: %+v", e)
	}

	// No getter wired: no external entries.
	SetISODirs(nil)
	if got := c.GetExternalISOs(); len(got) != 0 {
		t.Fatalf("unwired getter returned %+v", got)
	}
}

func TestGetExternalISOsDedup(t *testing.T) {
	dir := t.TempDir()
	setISODirsForTest(t, []string{dir, dir + "/", dir})
	c := &Connector{}
	if got := c.GetExternalISOs(); len(got) != 0 {
		t.Fatalf("empty dir returned %+v", got)
	}
}

func TestMediaRootsIncludeISODirs(t *testing.T) {
	dir := t.TempDir()
	setISODirsForTest(t, []string{dir})
	c := &Connector{cfg: &config.Config{DataDir: t.TempDir()}}

	roots := c.mediaRoots(models.MediaScope{})
	found := false
	for _, r := range roots {
		if r == dir {
			found = true
		}
	}
	if !found {
		t.Fatalf("mediaRoots = %v, want external dir %q", roots, dir)
	}

	// External dirs ride on the ISO pool permission.
	if roots := c.mediaRoots(models.MediaScope{AllowedPools: map[string]bool{"nothing": true}}); len(roots) != 0 {
		t.Fatalf("blocked scope roots = %v, want none", roots)
	}
}

func TestResolveMediaPathExternalDir(t *testing.T) {
	dir := t.TempDir()
	iso := filepath.Join(dir, "ext.iso")
	if err := os.WriteFile(iso, []byte("iso"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "other.iso")
	if err := os.WriteFile(outside, []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	setISODirsForTest(t, []string{dir})
	c := &Connector{cfg: &config.Config{DataDir: t.TempDir()}}
	user := models.MediaScope{}

	if got, err := c.resolveMediaPath(iso, user); err != nil || got != iso {
		t.Fatalf("external ISO for non-admin: %q %v", got, err)
	}
	if _, err := c.resolveMediaPath(outside, user); err == nil {
		t.Fatalf("non-admin accepted %q outside configured dirs", outside)
	}
}
