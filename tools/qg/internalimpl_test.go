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

func TestInternalImplAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "internalimpl", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		InternalImplAnalyzer,
		"example.com/internalimpl/implementation",
		"example.com/internalimpl/Cased/Implementation",
		"example.com/internalimpl/UPPER/IMPLEMENTATION",
		"example.com/internalimpl/implementations",
		"example.com/internalimpl/myimplementation",
		"example.com/internalimpl/normal",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/implementation",
	)
}

func TestInternalImplAnalyzerMetadata(t *testing.T) {
	if InternalImplAnalyzer.Name != "internalimpl" {
		t.Fatalf("InternalImplAnalyzer.Name = %q, want internalimpl", InternalImplAnalyzer.Name)
	}
	if InternalImplAnalyzer.URL != qualityGateURL {
		t.Fatalf("InternalImplAnalyzer.URL = %q, want %q", InternalImplAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-020",
		"case-insensitive",
		"implementation",
		"exported concrete struct",
		"naming/export analogue",
		"/internal",
		"not full QG-020 parity",
		"generated",
		"_test.go",
	} {
		if !strings.Contains(InternalImplAnalyzer.Doc, fragment) {
			t.Fatalf("InternalImplAnalyzer.Doc = %q, want fragment %q", InternalImplAnalyzer.Doc, fragment)
		}
	}
}

func TestInternalImplRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("InternalImplAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := InternalImplAnalyzer.Run(pass); err != nil {
			t.Fatalf("InternalImplAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/internalimpl/astonly", "astonly"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := InternalImplAnalyzer.Run(pass); err != nil {
		t.Fatalf("InternalImplAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
