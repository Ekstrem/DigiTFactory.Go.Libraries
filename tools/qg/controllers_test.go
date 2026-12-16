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

func TestControllersAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "controllers", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		ControllersAnalyzer,
		"example.com/orders/httpapi",
		"example.com/orders/httpapi/skipped",
		"example.com/orders/api",
		"example.com/orders/controllers",
		"example.com/orders/apiv2",
		"example.com/orders/web",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/controllers",
	)
}

func TestControllersAnalyzerMetadata(t *testing.T) {
	if ControllersAnalyzer.Name != "controllers" {
		t.Fatalf("ControllersAnalyzer.Name = %q, want controllers", ControllersAnalyzer.Name)
	}
	if ControllersAnalyzer.URL != qualityGateURL {
		t.Fatalf("ControllersAnalyzer.URL = %q, want %q", ControllersAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-410",
		"naming-zone adapter",
		"not full QG-410 semantics",
		"api",
		"httpapi",
		"controllers",
		"CommandController",
		"QueryController",
		"Internal",
		"Handler",
		"route prefixes",
		"HTTP verbs",
		"aliases",
		"interfaces",
		"generated",
		"_test.go",
	} {
		if !strings.Contains(ControllersAnalyzer.Doc, fragment) {
			t.Fatalf("ControllersAnalyzer.Doc = %q, want fragment %q", ControllersAnalyzer.Doc, fragment)
		}
	}
}

func TestControllersRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ControllersAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := ControllersAnalyzer.Run(pass); err != nil {
			t.Fatalf("ControllersAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/orders/httpapi", "httpapi"),
		Files: []*ast.File{
			{Name: ast.NewIdent("httpapi")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := ControllersAnalyzer.Run(pass); err != nil {
		t.Fatalf("ControllersAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
