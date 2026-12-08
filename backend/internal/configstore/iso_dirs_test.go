package configstore

import (
	"testing"
)

func TestValidateDirList(t *testing.T) {
	f := Field{Key: "storage.iso_dirs", Type: FieldList}
	cases := []struct {
		name string
		in   interface{}
		ok   bool
	}{
		{"empty list", []string{}, true},
		{"nil", nil, true},
		{"absolute", []string{"/var/lib/isos"}, true},
		{"several", []string{"/a", "/mnt/b/"}, true},
		{"relative", []string{"isos"}, false},
		{"dot-relative", []string{"./isos"}, false},
		{"traversal", []string{"/a/../b"}, false},
		{"root", []string{"/"}, false},
		{"newline", []string{"/a\n/b"}, false},
		{"empty entry", []string{""}, false},
		{"duplicate", []string{"/a", "/a/"}, false},
		{"json shape", []interface{}{"/var/isos"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := validateDirList(f, tc.in)
			if tc.ok && got != "" {
				t.Fatalf("validateDirList(%v) = %q, want \"\"", tc.in, got)
			}
			if !tc.ok && got == "" {
				t.Fatalf("validateDirList(%v) accepted, want rejection", tc.in)
			}
		})
	}
}

func TestSetManyISODirs(t *testing.T) {
	s, err := New(t.TempDir(), DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	applied, failed, err := s.SetMany(Set{
		"storage.iso_dirs": []interface{}{"/var/lib/isos", "/mnt/media"},
	})
	if err != nil {
		t.Fatalf("SetMany: %v", err)
	}
	if len(failed) != 0 || len(applied) != 1 || applied[0] != "storage.iso_dirs" {
		t.Fatalf("applied=%v failed=%v", applied, failed)
	}
	got := s.GetList("storage.iso_dirs")
	if len(got) != 2 || got[0] != "/var/lib/isos" || got[1] != "/mnt/media" {
		t.Fatalf("GetList = %v", got)
	}

	// Relative paths are refused with a readable reason.
	_, failed, err = s.SetMany(Set{"storage.iso_dirs": []string{"relative/dir"}})
	if err != nil {
		t.Fatalf("SetMany: %v", err)
	}
	if _, ok := failed["storage.iso_dirs"]; !ok {
		t.Fatal("relative dir accepted")
	}
	if got := s.GetList("storage.iso_dirs"); len(got) != 2 {
		t.Fatalf("failed SetMany must not clobber stored value, got %v", got)
	}
}
