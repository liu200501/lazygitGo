package container

import (
	"bytes"
	"errors"
	"testing"
)

func TestEmbeddedHelpersUnpack(t *testing.T) {
	for _, architecture := range []string{"amd64", "arm64"} {
		program, err := helper(architecture)
		if errors.Is(err, ErrNoHelper) {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(program.data, []byte("\x7fELF")) {
			t.Errorf("%s: the helper is not a Linux program", architecture)
		}
	}
	if _, err := helper("mips"); !errors.Is(err, ErrNoHelper) {
		t.Errorf("an architecture with no helper gave %v", err)
	}
}
