package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestSpecPureAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "GOPATH")
	analysistest.Run(t, gopath, SpecPureAnalyzer, "pure", "pureskip")
}

func TestSpecPureAnalyzerMetadata(t *testing.T) {
	if SpecPureAnalyzer.Name != "specpure" {
		t.Fatalf("SpecPureAnalyzer.Name = %q, want specpure", SpecPureAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-024", "zero-field", "not full"} {
		if !strings.Contains(SpecPureAnalyzer.Doc, fragment) {
			t.Fatalf("SpecPureAnalyzer.Doc = %q, want fragment %q", SpecPureAnalyzer.Doc, fragment)
		}
	}
}
