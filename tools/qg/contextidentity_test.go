package qg

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func contextIdentityGOPATH() string {
	return filepath.Join(analysistest.TestData(), "contextidentity", "GOPATH")
}

func TestContextIdentityAnalyzer(t *testing.T) {
	analysistest.Run(t, contextIdentityGOPATH(), ContextIdentityAnalyzer,
		"github.com/fake/Chat.Go/internal/messages",
		"github.com/fake/Chat.Messages/internal/messages",
		"github.com/fake/Chat.Go/internal/lookalike",
		"github.com/fake/Chat.Go/internal/skipped",
		"example.com/Chat.Go/messages",
		"github.com/Ekstrem/DigiTFactory.Go.Libraries/Chat.Go/internal/messages",
	)
}

func TestContextIdentityAnalyzerMetadata(t *testing.T) {
	if ContextIdentityAnalyzer.Name != "contextidentity" {
		t.Fatalf("ContextIdentityAnalyzer.Name = %q, want contextidentity", ContextIdentityAnalyzer.Name)
	}
	for _, fragment := range []string{"QG-619", "BoundedContextDescription", "marker interface", "not full", "module path", "GOPATH"} {
		if !strings.Contains(ContextIdentityAnalyzer.Doc, fragment) {
			t.Fatalf("ContextIdentityAnalyzer.Doc = %q, want fragment %q", ContextIdentityAnalyzer.Doc, fragment)
		}
	}
	if ContextIdentityAnalyzer.URL != qualityGateURL {
		t.Fatalf("ContextIdentityAnalyzer.URL = %q, want %q", ContextIdentityAnalyzer.URL, qualityGateURL)
	}
	for _, fragment := range []string{"QG-619", qualityGateURL, "BoundedContextDescription"} {
		if !strings.Contains(contextIdentityMismatchFormat, fragment) {
			t.Fatalf("contextIdentityMismatchFormat = %q, want fragment %q", contextIdentityMismatchFormat, fragment)
		}
	}
}

func TestContextIdentityDiagnosticRuleAndURL(t *testing.T) {
	results := analysistest.Run(t, contextIdentityGOPATH(), ContextIdentityAnalyzer, "github.com/fake/Chat.Messages/internal/messages")
	count := 0
	for _, result := range results {
		for _, diagnostic := range result.Diagnostics {
			count++
			for _, fragment := range []string{"QG-619", qualityGateURL, "Messages", "Chat"} {
				if !strings.Contains(diagnostic.Message, fragment) {
					t.Fatalf("diagnostic message = %q, want fragment %q", diagnostic.Message, fragment)
				}
			}
			if diagnostic.URL != qualityGateURL {
				t.Fatalf("diagnostic URL = %q, want %q", diagnostic.URL, qualityGateURL)
			}
		}
	}
	if count == 0 {
		t.Fatal("expected at least one context identity diagnostic")
	}
}

func TestContextIdentityExpectedContext(t *testing.T) {
	tests := []struct {
		name           string
		modulePath     string
		packagePath    string
		want           string
		wantFromModule bool
		wantOK         bool
	}{
		{
			name:           "module base with dot",
			modulePath:     "github.com/Ekstrem/Chat.Go",
			packagePath:    "github.com/Ekstrem/Chat.Go/internal/messages",
			want:           "Chat",
			wantFromModule: true,
			wantOK:         true,
		},
		{
			name:           "module path is the base",
			modulePath:     "Chat.Messages",
			packagePath:    "Chat.Messages/application",
			want:           "Chat",
			wantFromModule: true,
			wantOK:         true,
		},
		{
			name:           "module base without dot",
			modulePath:     "github.com/Ekstrem/Chat",
			packagePath:    "github.com/Ekstrem/Chat/internal/messages",
			want:           "Chat",
			wantFromModule: true,
			wantOK:         true,
		},
		{
			name:           "module preferred over package fallback",
			modulePath:     "github.com/Ekstrem/Chat.Go",
			packagePath:    "example.com/Other/internal/messages",
			want:           "Chat",
			wantFromModule: true,
			wantOK:         true,
		},
		{
			name:        "GOPATH fallback dot segment",
			packagePath: "example.com/Chat.Other/internal/messages",
			want:        "Chat",
			wantOK:      true,
		},
		{
			name:        "GOPATH fallback Chat.Messages",
			packagePath: "github.com/fake/Chat.Messages/internal/messages",
			want:        "Chat",
			wantOK:      true,
		},
		{
			name:        "GOPATH fallback with internal suffix",
			packagePath: "example.com/Chat.Go/internal",
			want:        "Chat",
			wantOK:      true,
		},
		{
			name:        "GOPATH without internal is skipped",
			packagePath: "example.com/Chat.Go/messages",
			wantOK:      false,
		},
		{
			name:   "empty paths skipped",
			wantOK: false,
		},
		{
			name:        "internal at root is skipped",
			packagePath: "internal/messages",
			wantOK:      false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, fromModule, ok := contextIdentityExpectedContext(tt.modulePath, tt.packagePath)
			if got != tt.want || fromModule != tt.wantFromModule || ok != tt.wantOK {
				t.Fatalf("contextIdentityExpectedContext(%q, %q) = (%q, %t, %t), want (%q, %t, %t)",
					tt.modulePath, tt.packagePath, got, fromModule, ok, tt.want, tt.wantFromModule, tt.wantOK)
			}
		})
	}
}
