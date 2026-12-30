package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestJavaLibraryClassHasAPathAndAnAddress(t *testing.T) {
	for uri, want := range map[string]string{
		`jdt://contents/spring-boot-4.2.0.jar/org.springframework.boot/SpringApplication.class?=app/%5C/m2%5C/a.jar%3Corg(SpringApplication.class`: "/spring-boot-4.2.0.jar/org/springframework/boot/SpringApplication.java",
		`jdt://contents/java.base/java.lang/String.java?=app/%5C/jdk%60java.base=/%3Cjava.lang%28String.class`:                                     "/java.base/java/lang/String.java",
	} {
		name, ok := languageServerFilePath(uri)
		if !ok || !strings.HasSuffix(filepath.ToSlash(name), want) || !filepath.IsAbs(name) {
			t.Errorf("%s is at %q, %v", uri, name, ok)
		}
		if got := languageServerFileURI(name); got != uri {
			t.Errorf("%s has the address %q", name, got)
		}
	}
	for _, uri := range []string{
		"jdt://contents/a.jar/p/../B.class", "jdt://contents/a.jar/..%2F..%2Fetc/B.class", "jdt://contents/a.jar/p/notes.txt",
		"jdt://contents/B.class", "https://example.com/a/b/C.class",
	} {
		if name, ok := languageServerFilePath(uri); ok {
			t.Errorf("%s is at %q", uri, name)
		}
	}
}

func TestJavaPrefersMavenToGradle(t *testing.T) {
	for _, test := range []struct {
		files []string
		off   bool
	}{
		{[]string{"pom.xml", "build.gradle"}, true},
		{[]string{"pom.xml", "build.gradle.kts"}, true},
		{[]string{"pom.xml"}, false},
		{[]string{"build.gradle"}, false},
	} {
		options := javaLanguageServerOptions(func(name string) bool { return slices.Contains(test.files, name) })
		if _, off := options["settings"]; off != test.off {
			t.Errorf("%v: %v", test.files, options)
		}
	}
}

func TestJavaProjectErrorIsToldAndTakenBack(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	root := t.TempDir()
	a.snapshot = repository.Snapshot{Root: root}
	server := &managedLanguageServer{sequence: 3}
	server.profile, _ = languageServerProfileByID("java")
	a.lsp.additional = map[string]*managedLanguageServer{"java": server}
	publish := func(uri, problems string) {
		a.handleManagedLanguageServerNotification(server, 3, "textDocument/publishDiagnostics",
			json.RawMessage(`{"uri":"`+uri+`","diagnostics":[`+problems+`]}`))
		h.settle(t)
	}
	folder := languageServerFileURI(root)
	publish(folder+"/src/App.java", `{"severity":1,"message":"typo"}`)
	publish(folder+"/pom.xml", `{"severity":2,"message":"a hint"}`)
	if server.error != "" {
		t.Fatalf("error = %q", server.error)
	}
	publish(folder, `{"severity":1,"message":"The action failed.\nCannot find Java 17"}`)
	if server.error != "Cannot find Java 17" {
		t.Fatalf("error = %q", server.error)
	}
	publish(folder, "")
	if server.error != "" {
		t.Fatalf("error stayed: %q", server.error)
	}
}
