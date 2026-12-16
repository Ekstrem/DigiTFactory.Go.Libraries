package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestOperationResultAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "GOPATH")
	analysistest.Run(t, gopath, OperationResultAnalyzer, "operations", "operationskip")
}

func TestOperationResultAnalyzerMetadata(t *testing.T) {
	if OperationResultAnalyzer.Name != "operationresult" {
		t.Fatalf("OperationResultAnalyzer.Name = %q, want operationresult", OperationResultAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-017", "QG-023", "QG-025", "direct", "not full"} {
		if !strings.Contains(OperationResultAnalyzer.Doc, fragment) {
			t.Fatalf("OperationResultAnalyzer.Doc = %q, want fragment %q", OperationResultAnalyzer.Doc, fragment)
		}
	}
}
