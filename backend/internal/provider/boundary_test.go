package provider_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCorePackagesDoNotImportProviders enforces Appendix B:
// domain, service, and ledger packages must remain vendor-independent and never import provider-specific code.
func TestCorePackagesDoNotImportProviders(t *testing.T) {
	coreDirs := []string{
		filepath.Join("..", "domain"),
		filepath.Join("..", "service"),
	}

	forbiddenSubstrings := []string{
		"internal/provider",
		"dojah",
		"hepaid",
		"monnify",
		"paystack",
		"flutterwave",
		"stripe",
		"smileid",
		"prembly",
		"zeptomail",
	}

	fset := token.NewFileSet()
	for _, dir := range coreDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir %s: %v", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			fullPath := filepath.Join(dir, entry.Name())
			fileAST, err := parser.ParseFile(fset, fullPath, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", fullPath, err)
			}
			for _, imp := range fileAST.Imports {
				impPath := strings.ToLower(strings.Trim(imp.Path.Value, `"`))
				for _, forbidden := range forbiddenSubstrings {
					if strings.Contains(impPath, forbidden) {
						t.Errorf("core file %s imports forbidden provider package %q", fullPath, impPath)
					}
				}
			}
		}
	}
}
