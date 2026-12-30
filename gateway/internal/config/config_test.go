package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Se4u01a/SkyrimTools/gateway/internal/backend"
)

func TestDefaultSpecsValid(t *testing.T) {
	specs := DefaultSpecs("/repo")
	if err := ValidateSpecs(specs); err != nil {
		t.Fatalf("DefaultSpecs invalid: %v", err)
	}
	if len(specs) != 5 {
		t.Fatalf("got %d specs, want 5", len(specs))
	}
}

func TestValidateSpecsRejectsBadEntries(t *testing.T) {
	cases := [][]backend.Spec{
		{{Name: "../evil", Command: []string{"cmd"}}},
		{{Name: "", Command: []string{"cmd"}}},
		{{Name: "a", Command: []string{"cmd"}}, {Name: "a", Command: []string{"cmd"}}},
		{{Name: "a", Command: nil}},
		{{Name: "a", Command: []string{"cmd"}, CallTimeoutS: -1}},
		{{Name: "a", Command: []string{"cmd"}, MaxConcurrent: -1}},
	}
	for i, specs := range cases {
		if err := ValidateSpecs(specs); err == nil {
			t.Errorf("case %d (%+v): expected validation error", i, specs)
		}
	}
}

func TestLoadSpecsValidates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "specs.json")
	if err := os.WriteFile(p, []byte(`[{"name":"../bad","command":["x"]}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSpecs(p); err == nil {
		t.Fatal("LoadSpecs must reject traversal backend name")
	}
}
