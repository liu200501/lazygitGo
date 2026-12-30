package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// realServerCase starts the real language server of a profile on a small
// project and checks that it answers what the editor asks of it. A machine
// without the server skips it; set LAZYGITGO_REAL_LSP_PATH to a folder with the
// server's tools to run it where they are not on PATH.
type realServerCase struct {
	id, file string
	project  map[string]string
	// needle is a word in file whose definition is in the same file, and
	// declaration is the line it is declared on (from 0).
	needle      string
	declaration int
	timeout     time.Duration
}

func runRealLanguageServer(t *testing.T, test realServerCase) {
	if extra := os.Getenv("LAZYGITGO_REAL_LSP_PATH"); extra != "" {
		t.Setenv("PATH", extra+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	profile, ok := languageServerProfileByID(test.id)
	if !ok {
		t.Fatalf("no profile %q", test.id)
	}
	program, err := exec.LookPath(profile.Program)
	if err != nil {
		t.Skipf("%s is not installed", profile.Program)
	}
	useInstalledLanguageServers(t)
	root := t.TempDir()
	for name, content := range test.project {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	diagnostics := make(chan struct{}, 8)
	launch := languageServerLaunch{
		Program: program, Arguments: profile.Arguments, Root: root, InitializeTimeout: profile.InitializeTimeout,
		Notify: func(method string, params json.RawMessage) {
			if method == "textDocument/publishDiagnostics" {
				select {
				case diagnostics <- struct{}{}:
				default:
				}
			}
		},
	}
	started := time.Now()
	connection, err := connectLanguageServerCandidates(launch, []string{program})
	if err != nil {
		t.Fatalf("%s did not start: %v", profile.Name, err)
	}
	t.Logf("%s answered initialize in %s", profile.Name, time.Since(started).Round(time.Millisecond))
	defer func() {
		connection.Close()
		waitForLanguageServerClose(connection)
	}()

	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(test.file)))
	if err != nil {
		t.Fatal(err)
	}
	uri := languageServerFileURI(filepath.Join(root, filepath.FromSlash(test.file)))
	languageID := profile.Extensions[strings.ToLower(filepath.Ext(test.file))]
	connection.DidOpen(uri, languageID, string(text), 1)

	// Find the last use of needle, which is not its declaration.
	lines := strings.Split(string(text), "\n")
	line, column := -1, -1
	for i := len(lines) - 1; i >= 0 && line < 0; i-- {
		if at := strings.LastIndex(lines[i], test.needle); at >= 0 && i != test.declaration {
			line, column = i, at
		}
	}
	if line < 0 {
		t.Fatalf("%q is not used in %s", test.needle, test.file)
	}
	position := map[string]any{"line": line, "character": column + 1}
	deadline := time.Now().Add(test.timeout)
	var definition json.RawMessage
	for time.Now().Before(deadline) {
		answer := make(chan json.RawMessage, 1)
		failure := make(chan error, 1)
		connection.Request("textDocument/definition", map[string]any{
			"textDocument": map[string]string{"uri": uri}, "position": position,
		}, func(raw json.RawMessage, err error) {
			if err != nil {
				failure <- err
				return
			}
			answer <- raw
		})
		select {
		case raw := <-answer:
			if len(raw) > 4 && string(raw) != "null" && string(raw) != "[]" {
				definition = raw
			}
		case err := <-failure:
			t.Logf("definition not ready: %v", err)
		case <-time.After(15 * time.Second):
		}
		if definition != nil {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if definition == nil {
		t.Fatalf("%s gave no definition of %q within %s", profile.Name, test.needle, test.timeout)
	}
	var locations []struct {
		URI, TargetURI string
		Range          struct{ Start struct{ Line int } }
		TargetRange    struct{ Start struct{ Line int } }
	}
	if json.Unmarshal(definition, &locations) != nil || len(locations) == 0 {
		var single struct {
			URI   string
			Range struct{ Start struct{ Line int } }
		}
		if err := json.Unmarshal(definition, &single); err != nil {
			t.Fatalf("unreadable definition %s", definition)
		}
		locations = append(locations, struct {
			URI, TargetURI string
			Range          struct{ Start struct{ Line int } }
			TargetRange    struct{ Start struct{ Line int } }
		}{URI: single.URI, Range: single.Range})
	}
	t.Logf("definition: %s", definition)
	found := locations[0].URI + locations[0].TargetURI
	if !strings.HasSuffix(found, filepath.ToSlash(test.file)) {
		t.Fatalf("definition is in %s, want %s", found, test.file)
	}
	got := locations[0].Range.Start.Line
	if got == 0 && locations[0].TargetRange.Start.Line != 0 {
		got = locations[0].TargetRange.Start.Line
	}
	if got != test.declaration {
		t.Fatalf("definition is on line %d, want %d", got, test.declaration)
	}

	hover := make(chan json.RawMessage, 1)
	connection.Request("textDocument/hover", map[string]any{"textDocument": map[string]string{"uri": uri}, "position": position},
		func(raw json.RawMessage, err error) {
			if err == nil {
				hover <- raw
			} else {
				hover <- nil
			}
		})
	select {
	case raw := <-hover:
		if !strings.Contains(string(raw), test.needle) {
			t.Errorf("hover does not mention %q: %s", test.needle, raw)
		}
	case <-time.After(30 * time.Second):
		t.Error("hover timed out")
	}

	// A syntax error is reported as a diagnostic.
	broken := string(text) + "\n}}}} )))\n"
	connection.DidChange(uri, broken, 2)
	select {
	case <-diagnostics:
	case <-time.After(test.timeout):
		t.Errorf("%s published no diagnostics", profile.Name)
	}
}

func TestSwiftLanguageServerWorks(t *testing.T) {
	runRealLanguageServer(t, realServerCase{
		id: "swift", file: "Sources/App/main.swift", needle: "greet", declaration: 0, timeout: 90 * time.Second,
		project: map[string]string{
			"Package.swift":          "// swift-tools-version:5.5\nimport PackageDescription\nlet package = Package(name: \"App\", targets: [.executableTarget(name: \"App\")])\n",
			"Sources/App/main.swift": "func greet(_ name: String) -> String { \"hi \" + name }\nlet message = greet(\"there\")\nprint(message)\n",
		},
	})
}

func TestJavaLanguageServerWorks(t *testing.T) {
	runRealLanguageServer(t, realServerCase{
		id: "java", file: "src/main/java/App.java", needle: "greet", declaration: 1, timeout: 180 * time.Second,
		project: map[string]string{
			"src/main/java/App.java": "public class App {\n    static String greet(String n) { return \"hi \" + n; }\n    public static void main(String[] a) {\n        String m = greet(\"x\");\n        System.out.println(m);\n    }\n}\n",
		},
	})
}

func TestKotlinLanguageServerWorks(t *testing.T) {
	runRealLanguageServer(t, realServerCase{
		id: "kotlin", file: "src/main/kotlin/App.kt", needle: "greet", declaration: 0, timeout: 180 * time.Second,
		project: map[string]string{
			"src/main/kotlin/App.kt": "fun greet(n: String): String = \"hi \" + n\nfun main() {\n    val m = greet(\"x\")\n    println(m)\n}\n",
		},
	})
}

func TestDartLanguageServerWorks(t *testing.T) {
	runRealLanguageServer(t, realServerCase{
		id: "dart", file: "lib/app.dart", needle: "greet", declaration: 0, timeout: 120 * time.Second,
		project: map[string]string{
			"pubspec.yaml": "name: app\nenvironment:\n  sdk: ^3.0.0\n",
			"lib/app.dart": "String greet(String n) => 'hi ' + n;\nvoid main() {\n  var m = greet('x');\n  print(m);\n}\n",
		},
	})
}
