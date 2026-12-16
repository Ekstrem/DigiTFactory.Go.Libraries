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

func TestProviderContractAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "providercontract", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		ProviderContractAnalyzer,
		"example.com/providercontract/provideraccepted",
		"example.com/providercontract/provider101",
		"example.com/providercontract/provider102",
		"example.com/providercontract/provider109missing",
		"example.com/providercontract/provider109dbcontext",
		"example.com/providercontract/provider109commandrepo",
		"example.com/providercontract/provider109readrepo",
		"example.com/providercontract/provider109lookalike",
		"example.com/providercontract/notifieraccepted",
		"example.com/providercontract/notifier103noaggregate",
		"example.com/providercontract/notifier103nopublish",
		"example.com/providercontract/notifier103param",
		"example.com/providercontract/busadapteraccepted",
		"example.com/providercontract/busadapterpublishasync",
		"example.com/providercontract/busadapterpersist",
		"example.com/providercontract/busadapterpersistasync",
		"example.com/providercontract/busadapternopublish",
		"example.com/providercontract/application",
		"example.com/providercontract/application/skipped",
		"example.com/providercontract/applicationlookalike",
		"example.com/providercontract/commands",
		"example.com/providercontract/handlers",
		"example.com/providercontract/api",
		"example.com/providercontract/api/lookalike",
		"example.com/providercontract/localhandler",
		"example.com/providercontract/other",
		"example.com/providercontract/providernontarget",
		"example.com/providercontract/providerwrongkind",
		"example.com/providercontract/frameworklookalike",
		"example.com/providercontract/skippedgenerated",
		"example.com/providercontract/skippedtest",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture",
	)
}

func TestProviderContractAnalyzerMetadata(t *testing.T) {
	if ProviderContractAnalyzer.Name != "providercontract" {
		t.Fatalf("ProviderContractAnalyzer.Name = %q, want providercontract", ProviderContractAnalyzer.Name)
	}
	if ProviderContractAnalyzer.URL != qualityGateURL {
		t.Fatalf("ProviderContractAnalyzer.URL = %q, want %q", ProviderContractAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-101",
		"QG-102",
		"QG-103",
		"QG-104",
		"QG-109",
		"QG-110",
		"AggregateProvider",
		"Notifier",
		"BusAdapter",
		"AggregateExecutor",
		"IObservable",
		"DurableEventBus",
		"legacy",
		"subset",
		"generated",
		"_test.go",
		"framework",
	} {
		if !strings.Contains(ProviderContractAnalyzer.Doc, fragment) {
			t.Fatalf("ProviderContractAnalyzer.Doc = %q, want fragment %q", ProviderContractAnalyzer.Doc, fragment)
		}
	}
}

func TestProviderContractRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("ProviderContractAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := ProviderContractAnalyzer.Run(pass); err != nil {
			t.Fatalf("ProviderContractAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}
	pass := &analysis.Pass{
		Fset: token.NewFileSet(),
		Pkg:  types.NewPackage("example.com/providercontract/application", "application"),
		Files: []*ast.File{
			nil,
			{Name: ast.NewIdent("application")},
		},
		TypesInfo: &types.Info{},
	}
	if _, err := ProviderContractAnalyzer.Run(pass); err != nil {
		t.Fatalf("ProviderContractAnalyzer.Run(AST-only pass) error = %v", err)
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "handler.go", `package application

type Handler struct{}

func (h *Handler) Handle(provider interface{ GetAggregate() error }) error {
	return provider.GetAggregate()
}
`, 0)
	if err != nil {
		t.Fatalf("parse AST-only fixture: %v", err)
	}
	pass = &analysis.Pass{
		Fset: fset,
		Pkg:  types.NewPackage("example.com/providercontract/application", "application"),
		Files: []*ast.File{
			file,
		},
		TypesInfo: &types.Info{},
	}
	if _, err := ProviderContractAnalyzer.Run(pass); err != nil {
		t.Fatalf("ProviderContractAnalyzer.Run(AST-only call pass) error = %v", err)
	}
}
