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

func TestProjectionContractAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "projectioncontract", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		ProjectionContractAnalyzer,
		"example.com/projectioncontract/accepted",
		"example.com/projectioncontract/rejected",
		"example.com/projectioncontract/lookalikehandler",
		"example.com/projectioncontract/aliasaccepted",
		"example.com/projectioncontract/generatedskip",
		"example.com/projectioncontract/testskip",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/orders/projection",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository",
	)
}

func TestProjectionContractMetadata(t *testing.T) {
	if ProjectionContractAnalyzer.Name != "projectioncontract" {
		t.Fatalf("ProjectionContractAnalyzer.Name = %q, want projectioncontract", ProjectionContractAnalyzer.Name)
	}
	if ProjectionContractAnalyzer.URL != qualityGateURL {
		t.Fatalf("ProjectionContractAnalyzer.URL = %q, want %q", ProjectionContractAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-304",
		"QG-305",
		"QG-306",
		"DomainEventHandler",
		"seedworks/events",
		"Version",
		">=",
		">",
		"<=",
		"<",
		"Upsert",
		"UpsertAsync",
		"presence-only",
		"not idempotency correctness",
		"generated",
		"_test.go",
		"framework",
		"alias",
		"interface",
		"independently",
	} {
		if !strings.Contains(ProjectionContractAnalyzer.Doc, fragment) {
			t.Fatalf("ProjectionContractAnalyzer.Doc = %q, want fragment %q", ProjectionContractAnalyzer.Doc, fragment)
		}
	}
}

func TestProjectionContractMalformedPassDoesNotPanic(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ProjectionContractAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := ProjectionContractAnalyzer.Run(pass); err != nil {
			t.Fatalf("ProjectionContractAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/projectioncontract/astonly", "astonly"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := ProjectionContractAnalyzer.Run(pass); err != nil {
		t.Fatalf("ProjectionContractAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
