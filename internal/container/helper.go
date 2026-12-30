package container

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/ulikunitz/xz"
)

// The helper for each architecture is built by scripts/containerhelper before
// the app is. The folder holds only its note otherwise, so the app still
// compiles.
//
//go:embed all:embedded
var embedded embed.FS

// ErrNoHelper means the app was built without the container helper.
var ErrNoHelper = errors.New("this build has no container helper: run go run ./scripts/containerhelper, then build again")

type helperProgram struct {
	data []byte
	// name carries the content's hash, so a new version is copied anew.
	name string
}

var helpers sync.Map

func helper(architecture string) (helperProgram, error) {
	if found, ok := helpers.Load(architecture); ok {
		return found.(helperProgram), nil
	}
	packed, err := embedded.ReadFile("embedded/helper-linux-" + architecture + ".xz")
	if err != nil {
		return helperProgram{}, ErrNoHelper
	}
	reader, err := xz.NewReader(bytes.NewReader(packed))
	if err != nil {
		return helperProgram{}, fmt.Errorf("unpack the container helper: %w", err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return helperProgram{}, fmt.Errorf("unpack the container helper: %w", err)
	}
	sum := sha256.Sum256(data)
	program := helperProgram{data: data, name: "lazygitgo-helper-" + hex.EncodeToString(sum[:6])}
	helpers.Store(architecture, program)
	return program, nil
}
