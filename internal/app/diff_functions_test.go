package app

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func functionNames(language, text string) []string {
	var out []string
	for _, f := range textFunctions(language, text) {
		out = append(out, fmt.Sprintf("%s %d-%d", f.Name, f.Start+1, f.End+1))
	}
	return out
}

func TestTextFunctions(t *testing.T) {
	for _, test := range []struct {
		language, text string
		want           []string
	}{
		{"Go", `package p

// Doc.
func (a *app[T]) run(
	n int,
) error {
	const raw = ` + "`" + `
text at the left
}
` + "`" + `
	return nil
}

func one() int { return 1 }

type box struct {
	n int
}

type id string
`, []string{"app.run 3-12", "one 14-14", "box 16-18"}},
		{"Python", `import os

@cache
def outer(a,
          b):
    def inner():
        pass

    return inner

class Box:
    size = 1

    async def open(self) -> None:
        pass

print(1)
`, []string{"outer 3-9", "open 14-15"}},
		{"TypeScript", `import x from "x"

export default async function load<T>(id: string) {
  if (id) {
    return 1
  }
}

const Button = ({ label }: Props) => {
  return <b>{label}</b>
}

class Store {
  private items: Item[] = []

  constructor(private api: Api) {
    super()
  }

  async get(id: string): Promise<Item> {
    for (const i of this.items) {
      return i
    }
  }
}

describe("store", () => {
  it("loads items", async () => {
    expect(1).toBe(1)
  })
})
`, []string{"load 3-7", "Button 9-11", "constructor 16-18", "get 20-24", "loads items 28-30"}},
		{"Java", `public class A {
    @Override
    public List<String> names(int a, int b) throws X {
        return foo(a);
    }

    private A(int x) {
        this.x = x;
    }

    void later();
}
`, []string{"names 2-5", "A 7-9"}},
		{"C#", `namespace N
{
    class A
    {
        [Test]
        public async Task<int> Run(int a)
        {
            await Go(a);
            return 1;
        }
    }
}
`, []string{"Run 5-10"}},
		{"C", `#include <a.h>

static int
helper(int a);

int main(int argc, char **argv)
{
	int n = f(1);
#ifdef X
	n++;
#endif
	return n;
}

struct point {
	int x;
};
`, []string{"main 6-13", "point 15-17"}},
		{"C++", `void Box::open(const std::string& name) {
  if (name.empty()) {
    return;
  }
}
`, []string{"Box::open 1-5"}},
		{"Rust", `impl Box {
    /// Doc.
    pub(crate) async fn open<T>(&self, x: T) -> Result<()>
    where
        T: Copy,
    {
        Ok(())
    }
}
`, []string{"open 2-8"}},
		{"Ruby", "class A\n  def open?(x)\n    if x\n      1\n    end\n  end\nend\n", []string{"open? 2-6"}},
		{"Shell", "# Doc.\nbuild() {\n  if x; then\n    y\n  fi\n}\n", []string{"build 1-6"}},
		{"Kotlin", "class A {\n    override suspend fun load(id: Int): Item {\n        return x\n    }\n}\n", []string{"load 2-4"}},
		{"PHP", "<?php\nclass A {\n    public static function make(int $a): self\n    {\n        return 1;\n    }\n}\n", []string{"make 3-6"}},
		{"Markdown", "func a() {\n}\n", nil},
	} {
		if got := functionNames(test.language, test.text); !slices.Equal(got, test.want) {
			t.Errorf("%s: %q, want %q", test.language, got, test.want)
		}
	}
}

// On this package's own files, the functions found are those the Go parser
// finds.
func TestTextFunctionsMatchTheGoParser(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	total, wrong := 0, 0
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, data, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, f := range textFunctions("Go", string(data)) {
			found[fmt.Sprintf("%s:%d", f.Name[strings.LastIndex(f.Name, ".")+1:], f.End+1)] = true
		}
		for _, decl := range file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || f.Body == nil {
				continue
			}
			total++
			if key := fmt.Sprintf("%s:%d", f.Name.Name, set.Position(f.End()).Line); !found[key] {
				if wrong++; wrong < 5 {
					t.Logf("%s: %s was not found", name, key)
				}
			}
		}
	}
	if total < 1000 || wrong > 0 {
		t.Fatalf("%d of %d functions differ", wrong, total)
	}
}

func TestLongLinesAreNotSearched(t *testing.T) {
	if got := textFunctions("JavaScript", "function a() {"+strings.Repeat("x(1);", 4000)+"}"); got != nil {
		t.Fatalf("functions in a minified line: %v", got)
	}
}

func TestDiffFoldsByFunction(t *testing.T) {
	was := diffFoldFunctions.Load()
	t.Cleanup(func() { diffFoldFunctions.Store(was) })
	diffFoldFunctions.Store(true)
	body := func(name, last string) string {
		return "func " + name + "() {\n\tone()\n\ttwo()\n\t" + last + "()\n}\n\n"
	}
	state := &editor.DiffState{
		Old: editor.NewBuffer("package p\n\n" + body("a", "x") + body("b", "x")),
		New: editor.NewBuffer("package p\n\n" + body("a", "y") + body("b", "y")),
	}
	language := editor.LanguageFor("a.go")
	state.Old.SetLanguage(language)
	state.New.SetLanguage(language)
	foldDiffFunctions(state)
	tester := ui.NewTester(func() { editor.DiffView(state).Style(s.Width(700), s.Height(400)) }, 700, 400)
	defer tester.Close()
	tester.Frame()
	tester.Frame()
	for _, name := range []string{"a", "b"} {
		if _, ok := tester.Find(name); !ok {
			t.Fatalf("no line for %s in %q", name, tester.Texts())
		}
	}
	diffFoldFunctions.Store(false)
	foldDiffFunctions(state)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("a"); ok {
		t.Fatal("the function is still folded")
	}
}
