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

func TestContractsDepsAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "contractsdeps", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		ContractsDepsAnalyzer,
		"example.com/svc/internal/readmodel",
		"example.com/svc/internal/readmodel/generatedskip",
		"example.com/svc/internal/readmodel/testskip",
		"example.com/svc/internal/storage/readmodel",
		"example.com/svc/internal/contracts",
		"example.com/svc/internal/internalcontracts",
		"example.com/svc/internal/models",
		"example.com/svc/internal/readmodels",
		"example.com/svc/internal/persistence/contracts",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/storage/readmodel",
	)
}

func TestContractsDepsMetadata(t *testing.T) {
	if ContractsDepsAnalyzer.Name != "contractsdeps" {
		t.Fatalf("ContractsDepsAnalyzer.Name = %q, want contractsdeps", ContractsDepsAnalyzer.Name)
	}
	if ContractsDepsAnalyzer.URL != qualityGateURL {
		t.Fatalf("ContractsDepsAnalyzer.URL = %q, want %q", ContractsDepsAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-501",
		"QG-502",
		"InternalContracts",
		"readmodel",
		"contracts",
		"internalcontracts",
		"Version",
		"storage",
		"persistence",
		"direct import",
		"seedworks",
		"google uuid",
		"location",
		"subset",
		"not full",
	} {
		if !strings.Contains(ContractsDepsAnalyzer.Doc, fragment) {
			t.Fatalf("ContractsDepsAnalyzer.Doc = %q, want fragment %q", ContractsDepsAnalyzer.Doc, fragment)
		}
	}
}

func TestContractsDepsRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ContractsDepsAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := ContractsDepsAnalyzer.Run(pass); err != nil {
			t.Fatalf("ContractsDepsAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	passes := []*analysis.Pass{
		{
			Fset: token.NewFileSet(),
			Pkg:  types.NewPackage("example.com/svc/internal/models", "models"),
			Files: []*ast.File{
				nil,
				{Name: ast.NewIdent("models")},
			},
			TypesInfo: &types.Info{},
		},
		{
			Fset: token.NewFileSet(),
			Pkg:  types.NewPackage("example.com/svc/internal/contracts", "contracts"),
			Files: []*ast.File{
				nil,
				{Name: ast.NewIdent("contracts")},
			},
			TypesInfo: &types.Info{},
		},
	}
	for _, pass := range passes {
		if _, err := ContractsDepsAnalyzer.Run(pass); err != nil {
			t.Fatalf("ContractsDepsAnalyzer.Run(AST-only pass) error = %v", err)
		}
	}
}
