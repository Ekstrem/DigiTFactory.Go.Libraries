package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAPIAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "api", "GOPATH")
	analysistest.Run(t, gopath, APIAnalyzer, "routes", "apiskip")
}

func TestAPIMetadata(t *testing.T) {
	if APIAnalyzer.Name != "api" {
		t.Fatalf("APIAnalyzer.Name = %q, want api", APIAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-401", "chi", "QG-410", "QG-402", "not mechanically ported"} {
		if !strings.Contains(APIAnalyzer.Doc, fragment) {
			t.Fatalf("APIAnalyzer.Doc = %q, want fragment %q", APIAnalyzer.Doc, fragment)
		}
	}
	if APIAnalyzer.URL != qualityGateURL {
		t.Fatalf("APIAnalyzer.URL = %q, want %q", APIAnalyzer.URL, qualityGateURL)
	}
}

func TestAPIMalformedPassDoesNotPanic(t *testing.T) {
	for _, pass := range []*analysis.Pass{nil, &analysis.Pass{}} {
		if _, err := APIAnalyzer.Run(pass); err != nil {
			t.Fatalf("APIAnalyzer.Run(%#v) returned error: %v", pass, err)
		}
	}
}
