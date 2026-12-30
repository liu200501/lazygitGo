package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Only the languages asked for stay in memory.
func TestCatalogsLoadOnDemand(t *testing.T) {
	previous := loaded.Swap(nil)
	t.Cleanup(func() { loaded.Store(previous) })
	for _, lang := range []string{"", "en", "unknown"} {
		if got := Tr("Checkout", lang); got != "Checkout" {
			t.Errorf("%q translates Checkout to %q", lang, got)
		}
	}
	if loaded.Load() != nil {
		t.Fatal("English loaded a catalog")
	}
	var readers sync.WaitGroup
	for range 8 {
		readers.Go(func() {
			if got := Tr("Checkout", "ja"); got != "チェックアウト" {
				t.Errorf("ja translates Checkout to %q", got)
			}
		})
	}
	readers.Wait()
	if set := *loaded.Load(); len(set) != 1 || set["ja"] == nil {
		t.Fatalf("%d catalogs are loaded, want ja alone", len(set))
	}
}

func TestStubCatalogIsUndone(t *testing.T) {
	restore := StubCatalog("stub", map[string]string{"Checkout": "stubbed"})
	if got := Tr("Checkout", "stub"); got != "stubbed" {
		t.Errorf("the stub gives %q", got)
	}
	restore()
	if got := Tr("Checkout", "stub"); got != "Checkout" {
		t.Errorf("after restore the stub gives %q", got)
	}
}

// A map in a package variable is filled at start and never freed, in every
// language: words belong in a function that register is given.
func TestNoCatalogIsBuiltAtStart(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "date.go" {
			continue
		}
		file, err := parser.ParseFile(set, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.VAR {
				continue
			}
			for _, spec := range group.Specs {
				for _, value := range spec.(*ast.ValueSpec).Values {
					ast.Inspect(value, func(node ast.Node) bool {
						if _, ok := node.(*ast.MapType); ok {
							t.Errorf("%s: a map is built at start; return it from a function instead", set.Position(node.Pos()))
							return false
						}
						return true
					})
				}
			}
		}
	}
}
