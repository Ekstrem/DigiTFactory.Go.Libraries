package qg

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestQueryReadAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "queryread", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		QueryReadAnalyzer,
		"example.com/orders/queries/accepted",
		"example.com/orders/queries/rejected",
		"example.com/orders/query/read",
		"example.com/casecheck/Queries/ignored",
		"example.com/orders/queries/skipped",
		"example.com/orders/support",
	)
}

func TestQueryReadAnalyzerMetadata(t *testing.T) {
	if QueryReadAnalyzer.Name != "queryread" {
		t.Fatalf("QueryReadAnalyzer.Name = %q, want queryread", QueryReadAnalyzer.Name)
	}
	if QueryReadAnalyzer.URL != qualityGateURL {
		t.Fatalf("QueryReadAnalyzer.URL = %q, want %q", QueryReadAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{"QG-204", "QG-212", "subset", "package-path scope", "case-sensitive", "/queries", "/query", "seedworks/repository", "not full"} {
		if !strings.Contains(QueryReadAnalyzer.Doc, fragment) {
			t.Fatalf("QueryReadAnalyzer.Doc = %q, want fragment %q", QueryReadAnalyzer.Doc, fragment)
		}
	}
}

func TestQueryReadRunHandlesASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("queryReadRun panicked: %v", recovered)
		}
	}()
	if _, err := queryReadRun(&analysis.Pass{}); err != nil {
		t.Fatalf("queryReadRun() error = %v", err)
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/orders/queries", "queries"),
		Files: []*ast.File{
			{Name: ast.NewIdent("queries")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := queryReadRun(pass); err != nil {
		t.Fatalf("queryReadRun() error = %v", err)
	}
}
