package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMakeTargets(t *testing.T) {
	source, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("Makefile", source)
	write("mygo.json", nil)
	var output bytes.Buffer
	var calls []string
	var unformatted bool
	r := runner{out: &output, run: func(w io.Writer, env []string, cmd string, args ...string) error {
		calls = append(calls, fmt.Sprint(env, " ", cmd, " ", args))
		switch cmd {
		case "git":
			if args[0] == "diff" {
				fmt.Fprint(w, "a/b.go\x00a/c.go\x00deleted/d.go\x00")
			} else {
				fmt.Fprint(w, "new pkg/x.go\x00a/y.go\x00readme.md\x00")
			}
		case "gofmt":
			if unformatted {
				fmt.Fprintln(w, "bad.go")
			}
		case "go":
			if args[0] == "env" {
				fmt.Fprintln(w, "cache")
			}
		}
		return nil
	}}
	run := func(args []string, want ...string) {
		t.Helper()
		calls = nil
		if err := r.dispatch(args); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(calls, want) {
			t.Fatalf("%v ran %q, want %q", args, calls, want)
		}
	}
	run(nil, "[] go [run ./scripts/containerhelper]", "[] go [tool mygo dev]")
	run([]string{"help"})
	for line := range strings.SplitSeq(string(source), "\n") {
		if strings.HasPrefix(line, ".PHONY:") {
			for _, name := range strings.Fields(strings.TrimPrefix(line, ".PHONY:")) {
				if !strings.Contains(output.String(), ".\\make.cmd "+name+" ") {
					t.Errorf("missing %s in help", name)
				}
			}
		}
	}
	run([]string{"dev", "build", "GO=custom"}, "[] custom [run ./scripts/containerhelper]", "[] custom [tool mygo dev]",
		"[] custom [run ./scripts/containerhelper]", "[] custom [tool mygo build]")
	run([]string{"fmt", "vet"}, "[] gofmt [-w cmd internal]", "[] go [tool mygo vet .]")
	run([]string{"check", "full-test"}, "[] gofmt [-l cmd internal]", "[] go [tool mygo vet .]", "[CGO_ENABLED=0 GOWORK=off] go [test -count=1 -timeout=60m ./...]")
	run([]string{"test", "PKG=./internal/app", "RUN=Theme|Flit"}, "[CGO_ENABLED=0] go [test -count=1 -timeout=10m -run Theme|Flit ./internal/app]")
	git := []string{"[] git [diff --name-only -z HEAD --]", "[] git [ls-files --others --exclude-standard -z]"}
	run([]string{"test"}, git...)
	repo, err := filepath.Abs("kernel")
	if err != nil {
		t.Fatal(err)
	}
	write("kernel/Makefile", nil)
	run([]string{"search-test", "REPO=kernel"}, "[LAZYGITGO_SEARCH_REPO="+repo+" CGO_ENABLED=0 GOWORK=off] go [test -v -count=1 -timeout=4h -run ^TestHistoryChangeSearchOnALargeRepository$ ./internal/repository]")
	for _, args := range [][]string{{"search-test", "REPO="}, {"search-test", "REPO=missing"}} {
		calls = nil
		if err := r.dispatch(args); err == nil || len(calls) != 0 {
			t.Fatal(args, "ran", calls)
		}
	}
	write("a/b.go", nil)
	write("new pkg/x.go", nil)
	run([]string{"test"}, append(git, "[CGO_ENABLED=0] go [test -count=1 -timeout=10m ./a ./new pkg]")...)
	write("build/output", nil)
	write(".mygo/dev", nil)
	write("mygo_windows_amd64.syso", nil)
	write("cache/data", make([]byte, 1<<20))
	run([]string{"size"}, "[] go [env GOCACHE]")
	if !strings.Contains(output.String(), "1.00 MiB  cache") {
		t.Fatal(output.String())
	}
	run([]string{"clean"}, "[] go [clean -testcache]")
	for _, file := range []string{"build", ".mygo", "mygo_windows_amd64.syso"} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal(file)
		}
	}
	run([]string{"clean-cache"}, "[] go [clean -testcache]", "[] go [clean -cache]")
	unformatted = true
	calls = nil
	if err := r.dispatch([]string{"check", "full-test"}); err == nil || len(calls) != 1 {
		t.Fatal("check did not stop", calls)
	}
	if err := r.dispatch([]string{"unknown"}); err == nil {
		t.Fatal("unknown target accepted")
	}
}
