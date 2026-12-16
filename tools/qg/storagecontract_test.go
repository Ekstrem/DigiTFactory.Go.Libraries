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

func TestStorageContractAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "storagecontract", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		StorageContractAnalyzer,
		"example.com/storagecontract/accepted",
		"example.com/storagecontract/rejected",
		"example.com/storagecontract/interfaceaccepted",
		"example.com/storagecontract/nonstructaccepted",
		"example.com/storagecontract/aliasaccepted",
		"example.com/storagecontract/generatedskip",
		"example.com/storagecontract/testskip",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/frameworkcontract",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/queryrepository/postgres",
	)
}

func TestStorageContractMetadata(t *testing.T) {
	if StorageContractAnalyzer.Name != "storagecontract" {
		t.Fatalf("StorageContractAnalyzer.Name = %q, want storagecontract", StorageContractAnalyzer.Name)
	}
	if StorageContractAnalyzer.URL != qualityGateURL {
		t.Fatalf("StorageContractAnalyzer.URL = %q, want %q", StorageContractAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-301",
		"QG-302",
		"CommandDbContext",
		"ReadRepository",
		"concrete struct",
		"alias",
		"interface",
		"generated",
		"_test.go",
		"framework",
		"naming substitute",
		"not runtime",
	} {
		if !strings.Contains(StorageContractAnalyzer.Doc, fragment) {
			t.Fatalf("StorageContractAnalyzer.Doc = %q, want fragment %q", StorageContractAnalyzer.Doc, fragment)
		}
	}
}

func TestStorageContractMalformedPassDoesNotPanic(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("StorageContractAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := StorageContractAnalyzer.Run(pass); err != nil {
			t.Fatalf("StorageContractAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/storagecontract/astonly", "astonly"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("astonly")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := StorageContractAnalyzer.Run(pass); err != nil {
		t.Fatalf("StorageContractAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
