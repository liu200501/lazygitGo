package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
)

// What the hosting layer says in the app's own words reaches tr as a value, and
// so do the notices of what was done to a request: the check of the calls of tr
// sees neither.
func TestHostingWordsAreTranslated(t *testing.T) {
	missing := func(where token.Position, text string) {
		var languages []string
		for _, choice := range i18n.Choices[1:] {
			if _, ok := i18n.Catalog(choice.Code)[text]; !ok {
				languages = append(languages, choice.Code)
			}
		}
		if len(languages) > 0 {
			t.Errorf("%s:%d: %q is not translated for %s", filepath.Base(where.Filename), where.Line, text, strings.Join(languages, ", "))
		}
	}
	each := func(pattern string, look func(*token.FileSet, ast.Node)) {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no files at %s: %v", pattern, err)
		}
		for _, name := range files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			set := token.NewFileSet()
			file, err := parser.ParseFile(set, name, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(node ast.Node) bool { look(set, node); return true })
		}
	}
	literal := func(set *token.FileSet, node ast.Expr) (token.Position, string, bool) {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return token.Position{}, "", false
		}
		text, err := strconv.Unquote(lit.Value)
		return set.Position(lit.Pos()), text, err == nil && text != ""
	}
	found := 0
	check := func(set *token.FileSet, node ast.Expr) {
		if where, text, ok := literal(set, node); ok {
			found++
			missing(where, text)
		}
	}
	named := regexp.MustCompile(`^(Hint|Blocked|ReadOnly|Upload)[A-Z]`)
	own := func(set *token.FileSet, node ast.Node) {
		switch node := node.(type) {
		case *ast.ValueSpec:
			for i, name := range node.Names {
				if named.MatchString(name.Name) && i < len(node.Values) {
					check(set, node.Values[i])
				}
			}
		case *ast.CallExpr:
			if name, ok := node.Fun.(*ast.Ident); ok && name.Name == "Notice" && len(node.Args) == 1 {
				check(set, node.Args[0])
			}
		}
	}
	each("../forge/*.go", own)
	each("../repository/uploads.go", own)
	each("*.go", func(set *token.FileSet, node ast.Node) {
		write, ok := node.(*ast.CompositeLit)
		if !ok {
			return
		}
		if name, ok := write.Type.(*ast.Ident); !ok || name.Name != "requestWrite" && name.Name != "pickerRequest" {
			return
		}
		for _, element := range write.Elts {
			if pair, ok := element.(*ast.KeyValueExpr); ok {
				check(set, pair.Value)
			}
		}
	})
	// What is returned or passed on in the pages of requests: a sentence.
	sentence := regexp.MustCompile(`^[A-Z][^%{}=]* [^%{}=]*$|^[A-Z][a-z' ]+…$`)
	for _, pattern := range []string{"request_*.go", "view_request_*.go", "command_catalog_requests.go"} {
		each(pattern, func(set *token.FileSet, node ast.Node) {
			if node, ok := node.(ast.Expr); ok {
				if where, text, ok := literal(set, node); ok && sentence.MatchString(text) {
					found++
					missing(where, text)
				}
			}
		})
	}
	if found < 150 {
		t.Errorf("found only %d", found)
	}
}
