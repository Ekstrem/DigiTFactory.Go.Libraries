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

func TestDependencyRegistrationAnalyzer(t *testing.T) {
	gopath := filepath.Join(analysistest.TestData(), "dependencyregistration", "GOPATH")
	analysistest.Run(
		t,
		gopath,
		DependencyRegistrationAnalyzer,
		"example.com/dependencyregistration/accepted",
		"example.com/dependencyregistration/missingobserver",
		"example.com/dependencyregistration/missingprovider",
		"example.com/dependencyregistration/missingboth",
		"example.com/dependencyregistration/nonregistration",
		"example.com/dependencyregistration/typeaccepted",
		"example.com/dependencyregistration/typerejected",
		"example.com/dependencyregistration/typerejectedprovider",
		"example.com/dependencyregistration/commentonly",
		"example.com/dependencyregistration/unrelated",
		"example.com/dependencyregistration/signatureaccepted",
		"example.com/dependencyregistration/typefields",
		"example.com/dependencyregistration/generated",
		"example.com/dependencyregistration/skippedtest",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/dependencyregistrationfixture",
	)
}

func TestDependencyRegistrationAnalyzerMetadata(t *testing.T) {
	if DependencyRegistrationAnalyzer.Name != "dependencyregistration" {
		t.Fatalf("DependencyRegistrationAnalyzer.Name = %q, want dependencyregistration", DependencyRegistrationAnalyzer.Name)
	}
	if DependencyRegistrationAnalyzer.URL != qualityGateURL {
		t.Fatalf("DependencyRegistrationAnalyzer.URL = %q, want %q", DependencyRegistrationAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{
		"QG-105",
		"legacy",
		"subset",
		"RegisterDependencies",
		"Provider",
		"Observer",
		"Subscribe",
		"SubscribeDurable",
		"Notifier",
		"BusAdapter",
		"Autofac",
		"generated",
		"_test.go",
		"framework",
		"not full",
	} {
		if !strings.Contains(DependencyRegistrationAnalyzer.Doc, fragment) {
			t.Fatalf("DependencyRegistrationAnalyzer.Doc = %q, want fragment %q", DependencyRegistrationAnalyzer.Doc, fragment)
		}
	}
}

func TestDependencyRegistrationRunHandlesMalformedAndASTOnlyPass(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("DependencyRegistrationAnalyzer.Run panicked: %v", recovered)
		}
	}()
	for _, pass := range []*analysis.Pass{nil, {}} {
		if _, err := DependencyRegistrationAnalyzer.Run(pass); err != nil {
			t.Fatalf("DependencyRegistrationAnalyzer.Run(%#v) error = %v", pass, err)
		}
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "register.go", `package domain

func RegisterDependencies() {}
`, 0)
	if err != nil {
		t.Fatalf("parse AST-only fixture: %v", err)
	}
	pass := &analysis.Pass{
		Fset: fset,
		Pkg:  types.NewPackage("example.com/dependencyregistration/domain", "domain"),
		Files: []*ast.File{
			nil,
			file,
		},
		TypesInfo: &types.Info{},
	}
	if _, err := DependencyRegistrationAnalyzer.Run(pass); err != nil {
		t.Fatalf("DependencyRegistrationAnalyzer.Run(AST-only pass) error = %v", err)
	}
}
