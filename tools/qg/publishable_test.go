package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPublishableAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "GOPATH")
	analysistest.Run(t, gopath, PublishableAnalyzer, "publication", "publicationskip")
}

func TestPublishableAnalyzerMetadata(t *testing.T) {
	if PublishableAnalyzer.Name != "publishable" {
		t.Fatalf("PublishableAnalyzer.Name = %q, want publishable", PublishableAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-112", "direct/local", "runtime guard", "not full"} {
		if !strings.Contains(PublishableAnalyzer.Doc, fragment) {
			t.Fatalf("PublishableAnalyzer.Doc = %q, want fragment %q", PublishableAnalyzer.Doc, fragment)
		}
	}
}
