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

func TestHandlerScopeAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "handlerscope", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		HandlerScopeAnalyzer,
		"example.com/orders/httpapi",
		"example.com/orders/handlers",
		"example.com/orders/api",
		"example.com/orders/commands",
		"example.com/orders/application",
		"example.com/orders/application/handler",
		"example.com/orders/domain",
		"example.com/orders/httpapi/skipped",
		"example.com/orders/other",
	)
}

func TestHandlerScopeAnalyzerMetadata(t *testing.T) {
	if HandlerScopeAnalyzer.Name != "handlerscope" {
		t.Fatalf("HandlerScopeAnalyzer.Name = %q, want handlerscope", HandlerScopeAnalyzer.Name)
	}
	if HandlerScopeAnalyzer.URL != qualityGateURL {
		t.Fatalf("HandlerScopeAnalyzer.URL = %q, want %q", HandlerScopeAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{"QG-203", "QG-213", "subset", "/httpapi", "/api", "/handlers", "/commands", "/application", "domain", "AnemicModel", "not full"} {
		if !strings.Contains(HandlerScopeAnalyzer.Doc, fragment) {
			t.Fatalf("HandlerScopeAnalyzer.Doc = %q, want fragment %q", HandlerScopeAnalyzer.Doc, fragment)
		}
	}
}

func TestHandlerScopeRunHandlesASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("handlerScopeRun panicked: %v", recovered)
		}
	}()
	if _, err := handlerScopeRun(&analysis.Pass{}); err != nil {
		t.Fatalf("handlerScopeRun() error = %v", err)
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/orders/handlers", "handlers"),
		Files: []*ast.File{
			{Name: ast.NewIdent("handlers")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := handlerScopeRun(pass); err != nil {
		t.Fatalf("handlerScopeRun() error = %v", err)
	}
}
