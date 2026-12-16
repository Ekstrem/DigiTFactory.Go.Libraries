package qg

// QG-617 (Go adaptation): the published library module must not embed analyzer
// tooling. Go analyzers are built on go/analysis and live in the separate
// nested tools/qg module, so production library packages must not import
// analyzer packages and the root module must not require golang.org/x/tools
// (directly or indirectly) or its nested tools/qg module.

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const (
	qg617XToolsModule       = "golang.org/x/tools"
	qg617AnalysisImportPath = "golang.org/x/tools/go/analysis"
	qg617GoAnalysisImport   = "go/analysis"
	qg617ToolsDir           = "tools"
	qg617NestedModuleRel    = "tools/qg"
)

func TestQG617PackagingBoundary(t *testing.T) {
	root := qg617RepositoryRoot(t)

	rootGoModPath := filepath.Join(root, "go.mod")
	rootMod, err := qg617ReadGoMod(rootGoModPath)
	if err != nil {
		t.Fatalf("QG-617 (Go adaptation): repository root go.mod must exist and be readable at %s: %v", rootGoModPath, err)
	}
	if rootMod.module == "" {
		t.Fatalf("QG-617 (Go adaptation): repository root go.mod at %s has no module directive", rootGoModPath)
	}

	t.Run("root module does not require analyzer tooling", func(t *testing.T) {
		for _, req := range rootMod.requires {
			if qg617IsXToolsModule(req.path) {
				t.Errorf("QG-617 (Go adaptation): root go.mod:%d requires %q %q; the published library module must not require analyzer tooling (%s, direct or indirect). Go analyzers belong to the separate nested tools/qg module.",
					req.line, req.path, req.version, qg617XToolsModule)
			}
		}
	})

	t.Run("tools/qg is a separate nested module", func(t *testing.T) {
		nestedGoModPath := filepath.Join(root, filepath.FromSlash(qg617NestedModuleRel), "go.mod")
		if _, err := os.Stat(nestedGoModPath); err != nil {
			t.Fatalf("QG-617 (Go adaptation): analyzers must live in the separate nested module %s; missing %s: %v", qg617NestedModuleRel, nestedGoModPath, err)
		}
		nestedMod, err := qg617ReadGoMod(nestedGoModPath)
		if err != nil {
			t.Fatalf("QG-617 (Go adaptation): cannot read %s/go.mod: %v", qg617NestedModuleRel, err)
		}
		if nestedMod.module == "" {
			t.Fatalf("QG-617 (Go adaptation): %s/go.mod has no module directive", qg617NestedModuleRel)
		}
		if nestedMod.module == rootMod.module || !strings.HasPrefix(nestedMod.module, rootMod.module+"/") {
			t.Fatalf("QG-617 (Go adaptation): %s/go.mod declares module %q; want a distinct nested module under root module %q", qg617NestedModuleRel, nestedMod.module, rootMod.module)
		}

		expectedNestedModule := rootMod.module + "/" + qg617NestedModuleRel
		for _, req := range rootMod.requires {
			if req.path == nestedMod.module || req.path == expectedNestedModule {
				t.Errorf("QG-617 (Go adaptation): root go.mod:%d requires nested tooling module %q; the published library module must not embed its separate nested %s module.",
					req.line, req.path, qg617NestedModuleRel)
			}
		}

		requiresXTools := false
		for _, req := range nestedMod.requires {
			if req.path == qg617XToolsModule {
				requiresXTools = true
				break
			}
		}
		if !requiresXTools {
			t.Errorf("QG-617 (Go adaptation): %s/go.mod must require %s for the go/analysis-based analyzers kept outside the published library module", qg617NestedModuleRel, qg617XToolsModule)
		}
	})

	t.Run("production library packages do not import analyzer packages", func(t *testing.T) {
		violations, err := qg617ScanProductionImports(root)
		if err != nil {
			t.Fatalf("QG-617 (Go adaptation): cannot scan production library imports under %s: %v", root, err)
		}
		if len(violations) != 0 {
			t.Fatalf("QG-617 (Go adaptation): production library packages must not import %q or any package under %q; Go analyzers belong to the separate nested tools/qg module, not the published library module. Violating imports:\n  %s",
				qg617GoAnalysisImport, qg617AnalysisImportPath, strings.Join(violations, "\n  "))
		}
	})
}

func qg617RepositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("QG-617: runtime.Caller could not locate packaging_test.go")
	}
	if !filepath.IsAbs(file) {
		abs, err := filepath.Abs(file)
		if err != nil {
			t.Fatalf("QG-617: cannot resolve packaging_test.go path %q: %v", file, err)
		}
		file = abs
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	info, err := os.Stat(root)
	if err != nil {
		t.Fatalf("QG-617: cannot locate repository root from packaging_test.go at %s: %v", file, err)
	}
	if !info.IsDir() {
		t.Fatalf("QG-617: repository root %s is not a directory", root)
	}
	return root
}

func qg617IsXToolsModule(modulePath string) bool {
	return modulePath == qg617XToolsModule || strings.HasPrefix(modulePath, qg617XToolsModule+"/")
}

func qg617IsForbiddenAnalysisImport(importPath string) bool {
	return importPath == qg617GoAnalysisImport || strings.HasPrefix(importPath, qg617AnalysisImportPath)
}

func qg617ScanProductionImports(root string) ([]string, error) {
	var violations []string
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			if name == "vendor" || name == "testdata" || relSlash == qg617ToolsDir {
				return filepath.SkipDir
			}
			// A nested go.mod starts a different Go module, so its files do
			// not belong to the published root module.
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			} else if !os.IsNotExist(err) {
				return fmt.Errorf("stat %s/go.mod: %w", relSlash, err)
			}
			return nil
		}

		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		// Go ignores files whose names begin with "." or "_".
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return nil
		}

		src, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", relSlash, err)
		}
		// _test.go files are intentionally excluded: QG-617 constrains the
		// published library package graph, not test-only dependencies.
		file, err := parser.ParseFile(fset, path, src, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parse %s: %w", relSlash, err)
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return fmt.Errorf("parse import path in %s: %w", relSlash, err)
			}
			if qg617IsForbiddenAnalysisImport(importPath) {
				pos := fset.Position(spec.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d imports %q", relSlash, pos.Line, importPath))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return violations, nil
}

type qg617ModRequirement struct {
	path    string
	version string
	line    int
}

type qg617GoMod struct {
	module   string
	requires []qg617ModRequirement
}

func qg617ReadGoMod(path string) (qg617GoMod, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return qg617GoMod{}, err
	}
	parsed, err := qg617ParseGoMod(data)
	if err != nil {
		return qg617GoMod{}, fmt.Errorf("%s: %w", path, err)
	}
	return parsed, nil
}

type qg617ModTokenKind int

const (
	qg617ModWord qg617ModTokenKind = iota
	qg617ModString
	qg617ModLParen
	qg617ModRParen
	qg617ModNewline
)

type qg617ModToken struct {
	kind qg617ModTokenKind
	text string
	line int
}

func qg617TokenizeGoMod(data []byte) ([]qg617ModToken, error) {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}

	var tokens []qg617ModToken
	line := 1
	for i := 0; i < len(data); {
		c := data[i]
		switch {
		case c == '\r':
			i++
		case c == '\n':
			tokens = append(tokens, qg617ModToken{kind: qg617ModNewline, text: "\n", line: line})
			line++
			i++
		case c == ' ' || c == '\t' || c == '\v' || c == '\f':
			i++
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			i += 2
			for i < len(data) && data[i] != '\n' {
				i++
			}
		case c == '(':
			tokens = append(tokens, qg617ModToken{kind: qg617ModLParen, text: "(", line: line})
			i++
		case c == ')':
			tokens = append(tokens, qg617ModToken{kind: qg617ModRParen, text: ")", line: line})
			i++
		case c == '"' || c == '`':
			start := i
			startLine := line
			quote := c
			i++
			closed := false
			for i < len(data) {
				if quote == '"' && data[i] == '\\' {
					i += 2
					continue
				}
				if data[i] == quote {
					i++
					closed = true
					break
				}
				if data[i] == '\n' {
					line++
				}
				i++
			}
			if !closed {
				return nil, fmt.Errorf("line %d: unterminated quoted string", startLine)
			}
			value, err := strconv.Unquote(string(data[start:i]))
			if err != nil {
				return nil, fmt.Errorf("line %d: invalid quoted string %q: %w", startLine, string(data[start:i]), err)
			}
			tokens = append(tokens, qg617ModToken{kind: qg617ModString, text: value, line: startLine})
		default:
			start := i
			for i < len(data) {
				b := data[i]
				if b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '(' || b == ')' {
					break
				}
				if b == '/' && i+1 < len(data) && data[i+1] == '/' {
					break
				}
				i++
			}
			tokens = append(tokens, qg617ModToken{kind: qg617ModWord, text: string(data[start:i]), line: line})
		}
	}
	return tokens, nil
}

func qg617ParseGoMod(data []byte) (qg617GoMod, error) {
	tokens, err := qg617TokenizeGoMod(data)
	if err != nil {
		return qg617GoMod{}, err
	}

	var parsed qg617GoMod
	i := 0
	skipNewlines := func() {
		for i < len(tokens) && tokens[i].kind == qg617ModNewline {
			i++
		}
	}
	skipLine := func() {
		for i < len(tokens) && tokens[i].kind != qg617ModNewline {
			i++
		}
	}
	readValue := func(what string) (qg617ModToken, error) {
		if i >= len(tokens) {
			return qg617ModToken{}, fmt.Errorf("missing %s: unexpected end of file", what)
		}
		if tokens[i].kind != qg617ModWord && tokens[i].kind != qg617ModString {
			return qg617ModToken{}, fmt.Errorf("line %d: missing %s: unexpected %q", tokens[i].line, what, tokens[i].text)
		}
		tok := tokens[i]
		i++
		return tok, nil
	}
	skipDirectiveBody := func(directive string) error {
		if i < len(tokens) && tokens[i].kind == qg617ModLParen {
			startLine := tokens[i].line
			i++
			for i < len(tokens) && tokens[i].kind != qg617ModRParen {
				i++
			}
			if i >= len(tokens) {
				return fmt.Errorf("line %d: unterminated %s block", startLine, directive)
			}
			i++
			skipLine()
			return nil
		}
		skipLine()
		return nil
	}

	for {
		skipNewlines()
		if i >= len(tokens) {
			break
		}
		directive := tokens[i]
		if directive.kind != qg617ModWord {
			skipLine()
			continue
		}
		i++

		switch directive.text {
		case "module":
			if i >= len(tokens) || tokens[i].kind == qg617ModNewline {
				return qg617GoMod{}, fmt.Errorf("line %d: module directive is missing a module path", directive.line)
			}
			if tokens[i].kind == qg617ModLParen {
				i++
				skipNewlines()
				pathTok, err := readValue("module path")
				if err != nil {
					return qg617GoMod{}, err
				}
				parsed.module = pathTok.text
				skipNewlines()
				if i >= len(tokens) || tokens[i].kind != qg617ModRParen {
					return qg617GoMod{}, fmt.Errorf("line %d: module directive is missing closing ')'", directive.line)
				}
				i++
				skipLine()
			} else {
				pathTok, err := readValue("module path")
				if err != nil {
					return qg617GoMod{}, err
				}
				parsed.module = pathTok.text
				skipLine()
			}

		case "require":
			if i >= len(tokens) || tokens[i].kind == qg617ModNewline {
				return qg617GoMod{}, fmt.Errorf("line %d: require directive is missing a module path", directive.line)
			}
			if tokens[i].kind == qg617ModLParen {
				startLine := tokens[i].line
				i++
				for {
					skipNewlines()
					if i >= len(tokens) {
						return qg617GoMod{}, fmt.Errorf("line %d: unterminated require block", startLine)
					}
					if tokens[i].kind == qg617ModRParen {
						i++
						break
					}
					pathTok, err := readValue("required module path")
					if err != nil {
						return qg617GoMod{}, err
					}
					skipNewlines()
					versionTok, err := readValue("required module version")
					if err != nil {
						return qg617GoMod{}, err
					}
					parsed.requires = append(parsed.requires, qg617ModRequirement{
						path:    pathTok.text,
						version: versionTok.text,
						line:    pathTok.line,
					})
				}
				skipLine()
			} else {
				pathTok, err := readValue("required module path")
				if err != nil {
					return qg617GoMod{}, err
				}
				if i >= len(tokens) || tokens[i].kind == qg617ModNewline {
					return qg617GoMod{}, fmt.Errorf("line %d: require %q is missing a version", pathTok.line, pathTok.text)
				}
				versionTok, err := readValue("required module version")
				if err != nil {
					return qg617GoMod{}, err
				}
				parsed.requires = append(parsed.requires, qg617ModRequirement{
					path:    pathTok.text,
					version: versionTok.text,
					line:    pathTok.line,
				})
				skipLine()
			}

		case "exclude", "replace", "retract", "tool", "godebug", "toolchain", "go", "ignore", "use":
			if err := skipDirectiveBody(directive.text); err != nil {
				return qg617GoMod{}, err
			}

		default:
			// Stay forward-compatible with directives added by newer Go
			// versions; they do not affect module requirements here.
			skipLine()
		}
	}
	return parsed, nil
}

func TestQG617GoModParser(t *testing.T) {
	const modFile = `// leading comment
module "example.com/library" // trailing comment

go 1.23.0

require example.com/single v1.0.0 // indirect

require (
	example.com/direct v0.1.0
	// a comment inside the block
	"example.com/quoted" v0.2.0 // indirect
)

replace (
	example.com/direct => ../local/direct
)

exclude example.com/direct v0.1.0
`
	parsed, err := qg617ParseGoMod([]byte(modFile))
	if err != nil {
		t.Fatalf("QG-617: parsing sample go.mod: %v", err)
	}
	if parsed.module != "example.com/library" {
		t.Fatalf("QG-617: parsed module = %q, want %q", parsed.module, "example.com/library")
	}
	want := []qg617ModRequirement{
		{path: "example.com/single", version: "v1.0.0"},
		{path: "example.com/direct", version: "v0.1.0"},
		{path: "example.com/quoted", version: "v0.2.0"},
	}
	if len(parsed.requires) != len(want) {
		t.Fatalf("QG-617: parsed %d requirements, want %d: %#v", len(parsed.requires), len(want), parsed.requires)
	}
	for idx, got := range parsed.requires {
		if got.path != want[idx].path || got.version != want[idx].version {
			t.Errorf("QG-617: requirement %d = %q %q, want %q %q", idx, got.path, got.version, want[idx].path, want[idx].version)
		}
	}
}
