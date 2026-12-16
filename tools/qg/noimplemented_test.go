package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestNoImplementedAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "noimplemented", "GOPATH")
	analysistest.Run(t, gopath, NoImplementedAnalyzer, "stubpanic", "stubpanicskip")
}

func TestNoImplementedMetadata(t *testing.T) {
	if NoImplementedAnalyzer.Name != "noimplemented" {
		t.Fatalf("NoImplementedAnalyzer.Name = %q, want noimplemented", NoImplementedAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-603", "TODO", "not implemented", "unimplemented", "out of scope"} {
		if !strings.Contains(NoImplementedAnalyzer.Doc, fragment) {
			t.Fatalf("NoImplementedAnalyzer.Doc = %q, want fragment %q", NoImplementedAnalyzer.Doc, fragment)
		}
	}
	if NoImplementedAnalyzer.URL != qualityGateURL {
		t.Fatalf("NoImplementedAnalyzer.URL = %q, want %q", NoImplementedAnalyzer.URL, qualityGateURL)
	}
}

func TestNoImplementedMalformedPassDoesNotPanic(t *testing.T) {
	for _, pass := range []*analysis.Pass{nil, &analysis.Pass{}} {
		if _, err := NoImplementedAnalyzer.Run(pass); err != nil {
			t.Fatalf("NoImplementedAnalyzer.Run(%#v) returned error: %v", pass, err)
		}
	}
}
