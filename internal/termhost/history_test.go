package termhost

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

// What a shell showed is there for the one in its place, and gone once its own
// is closed or the user wants none of it kept.
func TestAShellBeginsWithWhatAnotherShowed(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	first := open(t, store)
	set, print := setAndPrint("remembered")
	first.Send([]byte(set + print))
	first.waitFor(t, "[remembered]")
	file := historyFile(store.Dir, first.conn.ID)
	if _, err := os.Stat(file); err == nil {
		t.Fatal("it was written down unasked")
	}
	if err := store.KeepHistory(true); err != nil {
		t.Fatal(err)
	}
	until(t, "the file", func() bool {
		text, _ := os.ReadFile(file)
		return bytes.Contains(text, []byte("[remembered]"))
	})
	conn, err := store.After(first.conn.ID).Open(ctx, "root", store.dirForShell(), plainShell())
	second := show(t, conn, err)
	second.waitFor(t, "[remembered]")
	set, print = setAndPrint("new")
	second.Send([]byte(set + print))
	second.waitFor(t, "[new]")
	if text := second.Text(); strings.Index(text, "[remembered]") < 0 || strings.Index(text, "[remembered]") > strings.Index(text, "[new]") {
		t.Fatalf("shows %q", text)
	}
	if err := store.Kill(ctx, first.conn.Ref); err != nil {
		t.Fatal(err)
	}
	until(t, "the file to go", func() bool { _, err := os.Stat(file); return os.IsNotExist(err) })
	if err := store.KeepHistory(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(historyFolder(store.Dir)); !os.IsNotExist(err) {
		t.Fatalf("the texts stay: %v", err)
	}
}

func TestPastIsBounded(t *testing.T) {
	long := strings.Repeat(strings.Repeat("x", 999)+"\n", 3000) + "end\r\n\r\n"
	past := pastOf([]byte(long))
	if len(past) > historyBytes || !bytes.HasSuffix(past, []byte("x\nend")) || bytes.IndexByte(past, '\n') != 999 {
		t.Fatalf("%d bytes, begins with a line of %d", len(past), bytes.IndexByte(past, '\n'))
	}
	for _, id := range []string{"", "../a", "ab/cd"} {
		if historyFile("d", id) != "" {
			t.Fatalf("a file for %q", id)
		}
	}
}
