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

func TestRequestDTOAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "requestdto", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		RequestDTOAnalyzer,
		"example.com/requestdto/accepted",
		"example.com/requestdto/rejected",
		"example.com/requestdto/skipped",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/requestdtofixture",
	)
}

func TestRequestDTOAnalyzerMetadata(t *testing.T) {
	if RequestDTOAnalyzer.Name != "requestdto" {
		t.Fatalf("RequestDTOAnalyzer.Name = %q, want requestdto", RequestDTOAnalyzer.Name)
	}
	if RequestDTOAnalyzer.URL != qualityGateURL {
		t.Fatalf("RequestDTOAnalyzer.URL = %q, want %q", RequestDTOAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-206",
		"partial Go adaptation",
		"structural flat-request subset only",
		"AnemicModel",
		"domain package",
		"case-sensitive domain segment",
		"ValueObject=any",
		"IValueObject",
		"marker",
		"Standard-library",
		"google/uuid",
		"Generated files",
		"_test.go",
		"not full QG-206",
	} {
		if !strings.Contains(RequestDTOAnalyzer.Doc, fragment) {
			t.Fatalf("RequestDTOAnalyzer.Doc = %q, want fragment %q", RequestDTOAnalyzer.Doc, fragment)
		}
	}
}

func TestRequestDTORunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("RequestDTOAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := RequestDTOAnalyzer.Run(pass); err != nil {
			t.Fatalf("RequestDTOAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/requestdto/astonly", "astonly"),
		Files: []*ast.File{
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := RequestDTOAnalyzer.Run(pass); err != nil {
		t.Fatalf("RequestDTOAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
