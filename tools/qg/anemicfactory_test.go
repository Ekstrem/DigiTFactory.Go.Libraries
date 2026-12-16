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

func TestAnemicFactoryAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "anemicfactory", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		AnemicFactoryAnalyzer,
		"example.com/anemicfactory/accepted",
		"example.com/anemicfactory/accepteddefault",
		"example.com/anemicfactory/acceptedvalue",
		"example.com/anemicfactory/rejected",
		"example.com/anemicfactory/rejectedvar",
		"example.com/anemicfactory/rejecteddefault",
		"example.com/anemicfactory/rejectedresults",
		"example.com/anemicfactory/cross",
		"example.com/anemicfactory/aliases",
		"example.com/anemicfactory/clean",
		"example.com/anemicfactory/skipped",
		"example.com/anemicfactory/skippedtest",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/frameworkanemic",
	)
}

func TestAnemicFactoryAnalyzerMetadata(t *testing.T) {
	if AnemicFactoryAnalyzer.Name != "anemicfactory" {
		t.Fatalf("AnemicFactoryAnalyzer.Name = %q, want anemicfactory", AnemicFactoryAnalyzer.Name)
	}
	if AnemicFactoryAnalyzer.URL != qualityGateURL {
		t.Fatalf("AnemicFactoryAnalyzer.URL = %q, want %q", AnemicFactoryAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-012",
		"AnemicModel",
		"DefaultAnemicModel",
		"NewAnemicModel",
		"NewDefaultAnemicModel",
		"NewEmptyAnemicModel",
		"uuid.UUID",
		"optionally followed by error",
		"no static Create method",
		"not full parity",
		"generated",
		"_test.go",
	} {
		if !strings.Contains(AnemicFactoryAnalyzer.Doc, fragment) {
			t.Fatalf("AnemicFactoryAnalyzer.Doc = %q, want fragment %q", AnemicFactoryAnalyzer.Doc, fragment)
		}
	}
}

func TestAnemicFactoryRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("AnemicFactoryAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := AnemicFactoryAnalyzer.Run(pass); err != nil {
			t.Fatalf("AnemicFactoryAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/anemicfactory/astonly", "astonly"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := AnemicFactoryAnalyzer.Run(pass); err != nil {
		t.Fatalf("AnemicFactoryAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
