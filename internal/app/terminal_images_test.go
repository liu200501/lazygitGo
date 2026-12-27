package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
)

func TestPastedImageIsKeptAsAFile(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "pasted")
	original := pastedImagesFolder
	pastedImagesFolder = func() (string, error) { return folder, nil }
	t.Cleanup(func() { pastedImagesFolder = original })
	image := transfer.Bytes(transfer.PNG, []byte("a picture"))
	files, err := pastedFiles(transfer.New(transfer.NewItem(image)))
	if err != nil || len(files) != 1 || filepath.Dir(files[0]) != folder || filepath.Ext(files[0]) != ".png" {
		t.Fatalf("%q, %v", files, err)
	}
	if data, err := os.ReadFile(files[0]); err != nil || string(data) != "a picture" {
		t.Fatalf("%q, %v", data, err)
	}
	// Another one clears what is old, and nothing that is not its own.
	old, other := time.Now().Add(-pastedImagesFor-time.Hour), filepath.Join(folder, "mine.png")
	if err := errors.Join(os.WriteFile(other, nil, 0o600), os.Chtimes(other, old, old), os.Chtimes(files[0], old, old)); err != nil {
		t.Fatal(err)
	}
	if _, err := pastedFiles(transfer.New(transfer.NewItem(image))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(files[0]); !os.IsNotExist(err) {
		t.Errorf("the old image is still there: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}
	// Text goes as it is, also with a picture of it, as spreadsheets copy.
	if files, err := pastedFiles(transfer.New(transfer.NewItem(image, transfer.Bytes(transfer.Text, []byte("1"))))); len(files) != 0 || err != nil {
		t.Errorf("%q, %v", files, err)
	}
	copied, err := transfer.FileData(other)
	if err != nil {
		t.Fatal(err)
	}
	if files, err := pastedFiles(copied); len(files) != 1 || err != nil {
		t.Errorf("copied files: %q, %v", files, err)
	}
}

func TestTerminalPaths(t *testing.T) {
	for _, test := range []struct {
		file           string
		windows, agent bool
		want           string
	}{
		{`C:\a\b.png`, true, false, `C:\a\b.png`},
		{`C:\a\it's $x.png`, true, false, `'C:\a\it''s $x.png'`},
		{`C:\a\it's $x.png`, true, true, `"C:\a\it's $x.png"`},
		{`/a/b.png`, false, true, `/a/b.png`},
		{`/a/it's $x.png`, false, false, `/a/it\'s\ \$x.png`},
	} {
		if got := quotedTerminalPath(test.file, test.windows, test.agent); got != test.want {
			t.Errorf("%s: %s, not %s", test.file, got, test.want)
		}
	}
	if got := terminalPath(`C:\repo`, `D:\x\y.png`); got != `D:\x\y.png` {
		t.Error(got)
	}
	if got := terminalPath(`\\wsl.localhost\Ubuntu\home\me`, `D:\x\y.png`); runtime.GOOS == "windows" && got != "/mnt/d/x/y.png" {
		t.Error(got)
	}
}
