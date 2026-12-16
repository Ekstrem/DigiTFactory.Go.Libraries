package qg

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestProviderScopeAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "providerscope", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		ProviderScopeAnalyzer,
		"example.com/providerscope/application",
		"example.com/providerscope/application/commands",
		"example.com/providerscope/application/queries",
		"example.com/providerscope/httpapi",
		"example.com/providerscope/handlers",
		"example.com/providerscope/other",
		"example.com/providerscope/commands/skippedgenerated",
		"example.com/providerscope/commands/skippedtest",
		"example.com/providerscope/librarylookalike/commands",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providerscopefixture/commands",
	)
}

func TestProviderScopeAnalyzerMetadata(t *testing.T) {
	if ProviderScopeAnalyzer.Name != "providerscope" {
		t.Fatalf("ProviderScopeAnalyzer.Name = %q, want providerscope", ProviderScopeAnalyzer.Name)
	}
	if ProviderScopeAnalyzer.URL != qualityGateURL {
		t.Fatalf("ProviderScopeAnalyzer.URL = %q, want %q", ProviderScopeAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-210",
		"QG-211",
		"legacy",
		"subset",
		"Handler",
		"Provider",
		"AggregateProvider",
		"CommandHandlerNoAggregate",
		"application",
		"commands",
		"queries",
		"handlers",
		"generated",
		"_test.go",
		"framework",
		"not full",
	} {
		if !strings.Contains(ProviderScopeAnalyzer.Doc, fragment) {
			t.Fatalf("ProviderScopeAnalyzer.Doc = %q, want fragment %q", ProviderScopeAnalyzer.Doc, fragment)
		}
	}
}

func TestProviderScopeRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ProviderScopeAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := ProviderScopeAnalyzer.Run(pass); err != nil {
			t.Fatalf("ProviderScopeAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "handler.go", `package commands

type Handler struct {
	store interface{}
}
`, 0)
	if err != nil {
		t.Fatalf("parse AST-only fixture: %v", err)
	}
	pass := &analysis.Pass{
		Fset: fset,
		Pkg:  types.NewPackage("example.com/providerscope/commands", "commands"),
		Files: []*ast.File{
			nil,
			file,
		},
		TypesInfo: &types.Info{},
	}
	if _, err := ProviderScopeAnalyzer.Run(pass); err != nil {
		t.Fatalf("ProviderScopeAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
