package main

import (
	"bytes"
	"io"
	"testing"

	"github.com/ulikunitz/xz"
)

// The app opens the helper with the Go package, whichever way it was packed.
func TestPackOpensWithTheGoReader(t *testing.T) {
	data := bytes.Repeat([]byte("the container helper \x00\x01"), 5000)
	for _, tt := range []struct{ name, path string }{{"the xz program", ""}, {"the Go package", t.TempDir()}} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.path != "" {
				t.Setenv("PATH", tt.path)
			}
			packed, err := pack(data)
			if err != nil {
				t.Fatal(err)
			}
			reader, err := xz.NewReader(bytes.NewReader(packed))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(reader)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("read back %d bytes of %d: %v", len(got), len(data), err)
			}
		})
	}
}
