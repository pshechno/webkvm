package configstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCorruptConfigRenamedAndDefaultsLoaded covers the startup recovery for
// an unparseable config.json: the file is renamed aside, defaults load and
// a parse problem is recorded.
func TestCorruptConfigRenamedAndDefaultsLoaded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("{ this is not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, DefaultSchema())
	if err != nil {
		t.Fatalf("New on corrupt config must not fail: %v", err)
	}
	probs := s.Problems()
	if len(probs) != 1 || probs[0].Kind != ProblemParse {
		t.Fatalf("problems = %+v, want one parse problem", probs)
	}
	if probs[0].File == "" || !strings.HasPrefix(filepath.Base(probs[0].File), "config.json.corrupt-") {
		t.Fatalf("problem file = %q, want a config.json.corrupt-* name", probs[0].File)
	}
	if _, err := os.Stat(probs[0].File); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("fresh config.json not persisted after recovery: %v", err)
	}
	if got := s.GetInt("server.port"); got != 8080 {
		t.Fatalf("port = %d, want default 8080", got)
	}
	// The stored message must mention where the original went.
	if !strings.Contains(probs[0].Message, "original kept at") {
		t.Fatalf("message = %q, want a pointer to the renamed file", probs[0].Message)
	}
}

// TestInvalidKeyResetToDefault covers per-key validation at load: a value
// with the wrong type (string in an int field) and one outside an enum are
// both reset to their defaults and reported, while a valid edited value
// survives.
func TestInvalidKeyResetToDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{"version":1,"values":{"server.port":"not-a-number","logging.level":"loud","server.bind_addr":"127.0.0.1"},"saved_at":"2026-01-01T00:00:00Z"}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	if got := s.GetInt("server.port"); got != 8080 {
		t.Fatalf("port = %v, want default 8080", got)
	}
	if got := s.GetString("logging.level"); got != "info" {
		t.Fatalf("logging.level = %q, want default info", got)
	}
	if got := s.GetString("server.bind_addr"); got != "127.0.0.1" {
		t.Fatalf("valid edited value lost: %q", got)
	}
	kinds := map[string]Problem{}
	for _, p := range s.Problems() {
		kinds[p.Key] = p
	}
	p, ok := kinds["server.port"]
	if !ok || p.Kind != ProblemInvalid || !strings.Contains(p.Message, "expected int") {
		t.Fatalf("port problem = %+v, want invalid/expected int", p)
	}
	p, ok = kinds["logging.level"]
	if !ok || p.Kind != ProblemInvalid || !strings.Contains(p.Message, "enum") {
		t.Fatalf("logging.level problem = %+v, want invalid/enum", p)
	}
	if _, ok := kinds["server.bind_addr"]; ok {
		t.Fatalf("valid key must not be reported as a problem")
	}
}

// TestUnknownKeyKeptAndReported covers unknown keys: they stay in the file
// (and in memory), are ignored by accessors and produce an unknown problem.
func TestUnknownKeyKeptAndReported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{"version":1,"values":{"some.future.key":42,"server.port":9090},"saved_at":"2026-01-01T00:00:00Z"}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	if got := s.GetInt("server.port"); got != 9090 {
		t.Fatalf("port = %d, want 9090", got)
	}
	found := false
	for _, p := range s.Problems() {
		if p.Key == "some.future.key" && p.Kind == ProblemUnknown {
			found = true
		}
	}
	if !found {
		t.Fatalf("problems = %+v, want unknown problem for some.future.key", s.Problems())
	}
	// The unknown key survives persistence.
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "some.future.key") {
		t.Fatalf("unknown key dropped from file")
	}
}

// TestSetManyRecomputesProblems covers the recompute after a successful
// write: fixing the offending keys clears the invalid problems.
func TestSetManyRecomputesProblems(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{"version":1,"values":{"logging.level":"loud"},"saved_at":"2026-01-01T00:00:00Z"}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Problems()) == 0 {
		t.Fatal("expected an invalid problem after load")
	}
	if _, failed, _ := s.SetMany(Set{"logging.level": "debug"}); len(failed) != 0 {
		t.Fatalf("SetMany failed: %v", failed)
	}
	for _, p := range s.Problems() {
		if p.Kind == ProblemInvalid {
			t.Fatalf("invalid problems should be cleared after fix, got %+v", s.Problems())
		}
	}
}

// TestValidateRawRejectsWithoutApplying covers the raw-editor pre-check.
func TestValidateRawRejectsWithoutApplying(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	failed := s.ValidateRaw(Set{"server.port": float64(70000), "made.up.key": "x"})
	if msg, ok := failed["server.port"]; !ok || !strings.Contains(msg, "<=") {
		t.Fatalf("failed = %v, want server.port rejected", failed)
	}
	if _, ok := failed["made.up.key"]; ok {
		t.Fatal("unknown keys must be skipped, not rejected")
	}
	if s.GetInt("server.port") != 8080 {
		t.Fatal("ValidateRaw must not modify values")
	}
}
