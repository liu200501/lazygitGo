// Command winmake provides the Makefile shortcuts without a Unix shell.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type runner struct {
	goCmd, pkg, filter, repo string
	out                      io.Writer
	run                      func(io.Writer, []string, string, ...string) error
}

func main() {
	r := runner{goCmd: os.Getenv("GO"), pkg: os.Getenv("PKG"), filter: os.Getenv("RUN"), repo: os.Getenv("REPO"), out: os.Stdout, run: execute}
	if err := r.dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "make.cmd:", err)
		os.Exit(1)
	}
}

func execute(out io.Writer, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, os.Stderr
	cmd.Env = append(os.Environ(), env...)
	return cmd.Run()
}

func (r runner) dispatch(args []string) error {
	// Require the project root before resolving any cleanup paths.
	if _, err := os.Stat("mygo.json"); err != nil {
		return fmt.Errorf("run from the lazygitGo root: %w", err)
	}
	data, err := os.ReadFile("Makefile")
	if err != nil {
		return err
	}
	var targets []string
	for _, arg := range args {
		k, v, assignment := strings.Cut(arg, "=")
		if !assignment {
			targets = append(targets, arg)
			continue
		}
		switch k {
		case "GO":
			r.goCmd = v
		case "RUN":
			r.filter = v
		case "PKG":
			r.pkg = v
		case "REPO":
			r.repo = v
		default:
			return fmt.Errorf("unknown variable %q", k)
		}
	}
	if r.goCmd == "" {
		r.goCmd = "go"
	}
	if len(targets) == 0 {
		targets = []string{"dev"}
	}
	for _, target := range targets {
		if err := r.target(target, string(data)); err != nil {
			return fmt.Errorf("%s: %w", target, err)
		}
	}
	return nil
}

func (r runner) target(target, makefile string) error {
	switch target {
	case "helper":
		return r.run(r.out, nil, r.goCmd, "run", "./scripts/containerhelper")
	case "dev", "build":
		// The helper for containers is embedded in the app.
		if err := r.target("helper", makefile); err != nil {
			return err
		}
		return r.run(r.out, nil, r.goCmd, "tool", "mygo", target)
	case "test":
		pkgs := strings.Fields(r.pkg)
		if len(pkgs) == 0 {
			var err error
			pkgs, err = r.changedPackages()
			if err != nil {
				return err
			}
			if len(pkgs) == 0 {
				fmt.Fprintln(r.out, "No changed Go packages. Use make.cmd full-test, or set PKG.")
				return nil
			}
		}
		args := []string{"test", "-count=1", "-timeout=10m"}
		if r.filter != "" {
			args = append(args, "-run", r.filter)
		}
		return r.run(r.out, []string{"CGO_ENABLED=0"}, r.goCmd, append(args, pkgs...)...)
	case "full-test":
		return r.run(r.out, []string{"CGO_ENABLED=0", "GOWORK=off"}, r.goCmd, "test", "-count=1", "-timeout=60m", "./...")
	case "search-test":
		if r.repo == "" {
			return errors.New(`set REPO to a Linux kernel checkout: make.cmd search-test REPO=C:\path\to\linux`)
		}
		// The test runs in its package's folder, so the path must be absolute.
		repo, err := filepath.Abs(r.repo)
		if err != nil {
			return err
		}
		if info, err := os.Stat(repo); err != nil || !info.IsDir() {
			return fmt.Errorf("no repository folder at %s", repo)
		}
		return r.run(r.out, []string{"LAZYGITGO_SEARCH_REPO=" + repo, "CGO_ENABLED=0", "GOWORK=off"}, r.goCmd,
			"test", "-v", "-count=1", "-timeout=4h", "-run", "^TestHistoryChangeSearchOnALargeRepository$", "./internal/repository")
	case "fmt":
		return r.run(r.out, nil, "gofmt", "-w", "cmd", "internal")
	case "check":
		var files bytes.Buffer
		if err := r.run(&files, nil, "gofmt", "-l", "cmd", "internal"); err != nil {
			return err
		}
		if files.Len() != 0 {
			return fmt.Errorf("not formatted:\n%s", files.String())
		}
		fallthrough
	case "vet":
		return r.run(r.out, nil, r.goCmd, "tool", "mygo", "vet", ".")
	case "clean", "clean-cache":
		for _, dir := range []string{"build", ".mygo"} {
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
		}
		resources, err := filepath.Glob("mygo_windows_*.syso")
		if err != nil {
			return err
		}
		for _, file := range resources {
			if err := os.Remove(file); err != nil {
				return err
			}
		}
		if err := r.run(r.out, nil, r.goCmd, "clean", "-testcache"); err != nil {
			return err
		}
		if target == "clean-cache" {
			return r.run(r.out, nil, r.goCmd, "clean", "-cache")
		}
		return nil
	case "size":
		var cache bytes.Buffer
		if err := r.run(&cache, nil, r.goCmd, "env", "GOCACHE"); err != nil {
			return err
		}
		for _, dir := range []string{"build", ".mygo", strings.TrimSpace(cache.String())} {
			var size int64
			err := filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if e.Type().IsRegular() {
					info, err := e.Info()
					if err != nil {
						return err
					}
					size += info.Size()
				}
				return nil
			})
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(r.out, "%9.2f MiB  %s\n", float64(size)/(1<<20), dir)
		}
		return nil
	case "help":
		for line := range strings.SplitSeq(makefile, "\n") {
			rule, desc, ok := strings.Cut(line, "## ")
			name, _, hasColon := strings.Cut(rule, ":")
			if ok && hasColon && !strings.HasPrefix(line, "\t") {
				fmt.Fprintf(r.out, "  .\\make.cmd %-12s %s\n", name, strings.NewReplacer("make test", `.\make.cmd test`, "make search-test", `.\make.cmd search-test`).Replace(strings.TrimSpace(desc)))
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown target %q, run make.cmd help", target)
	}
}

func (r runner) changedPackages() ([]string, error) {
	seen := map[string]bool{}
	var pkgs []string
	for _, args := range [][]string{{"diff", "--name-only", "-z", "HEAD", "--"}, {"ls-files", "--others", "--exclude-standard", "-z"}} {
		var files bytes.Buffer
		if err := r.run(&files, nil, "git", args...); err != nil {
			return nil, err
		}
		for file := range strings.SplitSeq(files.String(), "\x00") {
			if !strings.HasSuffix(file, ".go") {
				continue
			}
			dir := path.Dir(file)
			if seen[dir] {
				continue
			}
			seen[dir] = true
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				pkgs = append(pkgs, "./"+dir)
			}
		}
	}
	slices.Sort(pkgs)
	return pkgs, nil
}
