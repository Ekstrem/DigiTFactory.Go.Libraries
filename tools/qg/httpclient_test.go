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

func TestHTTPClientAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "httpclient", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		HTTPClientAnalyzer,
		"example.com/httpclient/service",
		"example.com/httpclient/lookalike",
		"example.com/httpclient/cmd/app",
		"example.com/httpclient/cmd/build",
		"example.com/httpclient/mainpkg",
		"example.com/httpclient/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/httpclientfixture",
	)
}

func TestHTTPClientAnalyzerMetadata(t *testing.T) {
	if HTTPClientAnalyzer.Name != "httpclient" {
		t.Fatalf("HTTPClientAnalyzer.Name = %q, want httpclient", HTTPClientAnalyzer.Name)
	}
	if HTTPClientAnalyzer.URL != qualityGateURL {
		t.Fatalf("HTTPClientAnalyzer.URL = %q, want %q", HTTPClientAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-609",
		"net/http.Client",
		"composite literals",
		"new(http.Client)",
		"aliases",
		"Fields, parameters, type references",
		"conversions",
		"composition root",
		"cmd",
		"named main",
		"injected or shared",
		"generated",
		"_test.go",
		"not full QG-609",
	} {
		if !strings.Contains(HTTPClientAnalyzer.Doc, fragment) {
			t.Fatalf("HTTPClientAnalyzer.Doc = %q, want fragment %q", HTTPClientAnalyzer.Doc, fragment)
		}
	}
}

func TestHTTPClientRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("HTTPClientAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := HTTPClientAnalyzer.Run(pass); err != nil {
			t.Fatalf("HTTPClientAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/httpclient/astonly", "astonly"),
		Files: []*ast.File{
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := HTTPClientAnalyzer.Run(pass); err != nil {
		t.Fatalf("HTTPClientAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
