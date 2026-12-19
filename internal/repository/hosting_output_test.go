package repository

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A warning a hosting CLI prints beside its answer stays out of what is parsed,
// and is kept when the command fails.
func TestHostingWarningsStayOutOfTheAnswer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\necho '[{\"iid\": 1}]'\necho 'A new version of glab is available' >&2\n[ \"$1\" = fail ] && exit 1\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "glab"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, err := runLocalHostingCommand(context.Background(), bin, filepath.Join(bin, "glab"), []string{"mr", "list"})
	var answer []map[string]int
	if err != nil || json.Unmarshal([]byte(output), &answer) != nil {
		t.Fatalf("err %v, output %q", err, output)
	}
	output, err = runLocalHostingCommand(context.Background(), bin, filepath.Join(bin, "glab"), []string{"fail"})
	if err == nil || !strings.Contains(output, "new version") {
		t.Fatalf("err %v, output %q", err, output)
	}
}
