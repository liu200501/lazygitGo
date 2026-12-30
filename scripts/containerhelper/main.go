// Command containerhelper builds the program the app copies into containers,
// for the architectures containers run on, into internal/container/embedded,
// from where the app embeds it. Run it from the repository's root before
// building the app.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "containerhelper:", err)
		os.Exit(1)
	}
}

func run() error {
	temporary, err := os.MkdirTemp("", "containerhelper")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	for _, architecture := range []string{"amd64", "arm64"} {
		program := filepath.Join(temporary, architecture)
		build := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", program, "./cmd/containerhelper")
		// The app's own flags, such as its runtime overlay, are not the
		// helper's.
		build.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+architecture, "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
		build.Stdout, build.Stderr = os.Stdout, os.Stderr
		if err := build.Run(); err != nil {
			return fmt.Errorf("build for %s: %w", architecture, err)
		}
		data, err := os.ReadFile(program)
		if err != nil {
			return err
		}
		packed, err := pack(data)
		if err != nil {
			return fmt.Errorf("compress for %s: %w", architecture, err)
		}
		name := filepath.Join("internal", "container", "embedded", "helper-linux-"+architecture+".xz")
		if err := os.WriteFile(name, packed, 0o644); err != nil {
			return err
		}
		// An older build left a gzip file, which the app would embed as well.
		if err := os.Remove(strings.TrimSuffix(name, ".xz") + ".gz"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		fmt.Printf("%s: %d KB\n", name, len(packed)/1024)
	}
	return nil
}

// pack compresses data as xz. The xz program makes a noticeably smaller file
// than the Go package, which stands in where the program is not installed.
// Either way the app needs at most dictionary bytes to open it.
func pack(data []byte) ([]byte, error) {
	const dictionary = 8 << 20
	var packed bytes.Buffer
	if program, err := exec.LookPath("xz"); err == nil {
		compress := exec.Command(program, "--format=xz", "--check=crc64", "--threads=1", fmt.Sprintf("--lzma2=preset=9e,dict=%d", dictionary), "--stdout")
		compress.Stdin, compress.Stdout, compress.Stderr = bytes.NewReader(data), &packed, os.Stderr
		if err := compress.Run(); err != nil {
			return nil, err
		}
		return packed.Bytes(), nil
	}
	writer, err := xz.WriterConfig{DictCap: dictionary}.NewWriter(&packed)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(data); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}
