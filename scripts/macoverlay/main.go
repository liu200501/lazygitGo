// Command macoverlay writes the -overlay flag macOS builds are made with and
// prints it, for GOFLAGS:
//
//	GOFLAGS="$(go run ./scripts/macoverlay)" go tool mygo build
//
// The overlay replaces one function of the Go runtime. On current macOS the
// MADV_FREE_REUSABLE the runtime releases memory with succeeds and yet leaves
// freed blocks in the process's footprint; a fresh mapping over the range takes
// them out. The patched file is made from the toolchain's own, and the command
// fails when a new Go no longer has the code it replaces.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const released = `	// MADV_FREE_REUSABLE is like MADV_FREE except it also propagates
	// accounting information about the process to task_info.
	madvise(v, n, _MADV_FREE_REUSABLE)
`

const remapped = `	// lazygitGo: map fresh pages over the range, which leaves the footprint
	// at once. MADV_FREE_REUSABLE is what is left if that fails.
	p, err := mmap(v, n, _PROT_READ|_PROT_WRITE, _MAP_ANON|_MAP_FIXED|_MAP_PRIVATE, -1, 0)
	if err != 0 || p != v {
		madvise(v, n, _MADV_FREE_REUSABLE)
	}
`

// patch returns the runtime's mem_darwin.go with the release replaced.
func patch(source string) (string, error) {
	if strings.Count(source, released) != 1 {
		return "", errors.New("this Go's runtime/mem_darwin.go is not the one the overlay was written for; check sysUnusedOS")
	}
	return strings.Replace(source, released, remapped, 1), nil
}

// write puts the patched file and the overlay naming it in directory, and
// returns the overlay's path.
func write(goroot, directory string) (string, error) {
	original := filepath.Join(goroot, "src", "runtime", "mem_darwin.go")
	source, err := os.ReadFile(original)
	if err != nil {
		return "", err
	}
	changed, err := patch(string(source))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", err
	}
	replacement := filepath.Join(directory, "mem_darwin.go")
	overlay := filepath.Join(directory, "overlay.json")
	listing, err := json.Marshal(map[string]any{"Replace": map[string]string{original: replacement}})
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(replacement, []byte(changed), 0o644); err != nil {
		return "", err
	}
	return overlay, os.WriteFile(overlay, listing, 0o644)
}

func run() error {
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return fmt.Errorf("go env GOROOT: %w", err)
	}
	// .mygo is the build's scratch directory, which git ignores.
	directory, err := filepath.Abs(filepath.Join(".mygo", "overlay"))
	if err != nil {
		return err
	}
	overlay, err := write(strings.TrimSpace(string(goroot)), directory)
	if err != nil {
		return err
	}
	// GOFLAGS is split at spaces.
	if strings.ContainsAny(overlay, " \t") {
		return fmt.Errorf("the overlay's path has a space, which GOFLAGS cannot carry: %s", overlay)
	}
	fmt.Println("-overlay=" + overlay)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "macoverlay:", err)
		os.Exit(1)
	}
}
