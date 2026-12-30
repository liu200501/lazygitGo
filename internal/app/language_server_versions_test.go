package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLanguageServerVersionsAreListedNewestFirst(t *testing.T) {
	answers := map[string]string{
		"https://registry.npmjs.org/typescript":                                     `{"dist-tags":{"latest":"7.1.2"},"versions":{"6.0.3":{},"7.0.1":{},"7.1.2":{},"7.0.9":{"deprecated":"broken"},"7.2.0-dev.1":{},"7.0.10":{}}}`,
		"https://api.github.com/repos/rust-lang/rust-analyzer/releases?per_page=40": `[{"tag_name":"nightly","prerelease":true},{"tag_name":"2026-12-21"},{"tag_name":"2026-12-14"}]`,
		"https://proxy.golang.org/golang.org/x/tools/gopls/@v/list":                 "v0.9.0\nv0.21.0\nv0.22.0-pre.1\nv0.20.0\n",
		"https://pypi.org/pypi/ruff/json":                                           `{"releases":{"0.9.1":[{}],"0.10.0":[{}],"0.11.0":[{"yanked":true}],"0.12.0":[]}}`,
	}
	previous := languageServerReleaseHTTPClient
	languageServerReleaseHTTPClient = &http.Client{Transport: versionsTransport(answers)}
	t.Cleanup(func() { languageServerReleaseHTTPClient = previous })
	for id, want := range map[string][]string{
		"typescript": {"7.1.2", "7.0.10", "7.0.1"},
		"rust":       {"2026-12-21", "2026-12-14"},
		"go":         {"v0.21.0", "v0.20.0", "v0.9.0"},
		"ruff":       {"0.10.0", "0.9.1"},
	} {
		latest, versions, err := listLanguageServerVersions(context.Background(), id)
		if err != nil || latest != want[0] || !reflect.DeepEqual(versions, want) {
			t.Errorf("%s: latest %q of %q, %v; want %q", id, latest, versions, err, want)
		}
	}
}

func TestNodeLanguageServerPackagesTakeTheChosenVersion(t *testing.T) {
	for _, test := range []struct {
		id, version string
		want        []string
	}{
		{"typescript", "", []string{"typescript@7"}},
		{"typescript", "7.0.1", []string{"typescript@7.0.1"}},
		{"yaml", "", []string{"yaml-language-server@latest"}},
		{"vue", "", []string{"@vue/language-server@2.2.12", "typescript@6"}},
		{"vue", "3.4.4", []string{"@vue/language-server@3.4.4", "typescript@6"}},
		{"astro", "2.0.0", []string{"@astrojs/language-server@2.0.0", "typescript@6"}},
	} {
		profile := languageServerProfile{ID: test.id, Version: test.version}
		if got := nodeLanguageServerPackageSpecs(profile, nodeLanguageServerPackages[test.id]); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s %q: %q, want %q", test.id, test.version, got, test.want)
		}
	}
}

func TestChoosingALanguageServerVersion(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.LanguageServers = nil
	off := mustLanguageServerProfile(t, "vue")
	off.EnabledByDefault = false
	h.app.chooseLanguageServerVersion(off, "3.4.4")
	if server := h.app.settings.LanguageServers["vue"]; server.Version != "3.4.4" || !server.Disabled {
		t.Fatalf("settings %+v", server)
	}
	h.app.chooseLanguageServerVersion(off, "3 --registry=x")
	if got := h.app.settings.LanguageServers["vue"].Version; got != "3.4.4" {
		t.Fatalf("kept %q", got)
	}
	kept := normalizeLanguageServerSettings(map[string]languageServerSettings{"go": {Version: " v0.20.0 "}, "yaml": {Path: "x", Version: "-g"}})
	if kept["go"].Version != "v0.20.0" || kept["yaml"].Version != "" {
		t.Fatalf("normalized %+v", kept)
	}
}

func TestLanguageServerSettingsPrismaAndESLintAnswer(t *testing.T) {
	for _, id := range []string{"prisma", "eslint"} {
		if languageServerConfiguration(id) == nil {
			t.Errorf("%s gets no settings, which it does not take", id)
		}
	}
	if !mustLanguageServerProfile(t, "eslint").PullDiagnostics {
		t.Error("ESLint is not asked for its problems")
	}
}

func TestRustProjectOfAFile(t *testing.T) {
	manifests := []string{"Cargo.toml", "crates/deep/inner/Cargo.toml", "tools/rust-project.json"}
	for name, want := range map[string]string{
		"src/main.rs":                  "Cargo.toml",
		"crates/deep/inner/src/a/b.rs": "crates/deep/inner/Cargo.toml",
		"crates/deep/other.rs":         "Cargo.toml",
		"tools/x/y.rs":                 "tools/rust-project.json",
	} {
		if got := rustProjectOf(name, manifests); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := rustProjectOf("a/b.rs", nil); got != "a/b.rs" {
		t.Errorf("loose file: %q", got)
	}
}

func TestRustProjectsOfOneWorkspaceAreLinkedTogether(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("Cargo is not installed")
	}
	root := t.TempDir()
	writeRustCargoWorkspaceFixture(t, root)
	disk, linked := localRustWorkspaceDisk(), []string{filepath.Join(root, "one", "Cargo.toml")}
	if !rustProjectsLinked(disk, root, linked, []string{"two/Cargo.toml"}) {
		t.Error("a member of the same workspace starts rust-analyzer over")
	}
	if rustProjectsLinked(disk, root, linked, []string{"exercises/Cargo.toml"}) {
		t.Error("an independent workspace is taken for a known one")
	}
}

func TestJavaLauncherNamesTheJarsBesideIt(t *testing.T) {
	dir := t.TempDir()
	want := "Class-Path:"
	for _, name := range []string{"a-long-library-name-of-a-server-1.0.0.jar", "b-long-library-name-of-a-server-1.0.0.jar", "c d.jar"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		want += " " + strings.ReplaceAll(name, " ", "%20")
	}
	target := filepath.Join(dir, "launcher.jar")
	if err := writeJavaLauncher(target, "a.Main"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(target)
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := archive.Open("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	manifest, _ := io.ReadAll(file)
	for line := range strings.SplitSeq(string(manifest), "\r\n") {
		if len(line) > 70 {
			t.Errorf("line of %d bytes: %q", len(line), line)
		}
	}
	if text := strings.ReplaceAll(string(manifest), "\r\n ", ""); !strings.Contains(text, want+"\r\n") || !strings.Contains(text, "Main-Class: a.Main\r\n") {
		t.Errorf("manifest %q", manifest)
	}
}

func TestVueRequestsForATypeScriptServerAreDeclined(t *testing.T) {
	server := &stdioLanguageServer{outgoing: make(chan languageServerWrite, 1), closed: make(chan struct{})}
	server.declineTypeScriptRequest(json.RawMessage(`[[7,"_vue:projectInfo",{"file":"a.vue"}]]`))
	var sent struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal((<-server.outgoing).data, &sent); err != nil || sent.Method != "tsserver/response" || string(sent.Params) != "[[7,null]]" {
		t.Fatalf("answered %s %s, %v", sent.Method, sent.Params, err)
	}
}

type versionsTransport map[string]string

func (v versionsTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	body, ok := v[request.URL.String()]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestCatalogOffersTheVersionsOfALanguageServer(t *testing.T) {
	previous := fetchLanguageServerVersions
	fetchLanguageServerVersions = func(context.Context, string) (string, []string, error) {
		return "2.0.0", []string{"2.0.0", "1.25.0", "1.24.0"}, nil
	}
	t.Cleanup(func() { fetchLanguageServerVersions = previous })
	h := menuTestApp(t)
	profile := mustLanguageServerProfile(t, "yaml")
	h.app.settings.LanguageServers = map[string]languageServerSettings{"yaml": {Version: "1.25.0"}}
	h.app.lsp.catalogQuery = "yaml"
	h.app.settingsUI.page = settingsPageLSP
	h.app.openSettings()
	h.app.settingsUI.page = settingsPageLSP
	h.settle(t)
	if err := h.tester.Click("Configure " + profile.Name); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the versions", func() bool { list := h.app.lsp.versions["yaml"]; return list != nil && !list.loading })
	h.settle(t)
	if _, ok := h.tester.Find("Install this version"); !ok {
		t.Fatal("the version cannot be installed from the catalog")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "lsp-version", h.tester)
	}
}
