package repository

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// Lines that look like their neighbors are where Git's line log and blame
// differ over who wrote them: the line history names the writers blame does.
func TestLineHistoryNamesTheWritersBlameFinds(t *testing.T) {
	dir, git, write := lineHistoryRepo(t)
	write("g.txt", "start", "", "#", "# the next", "tail")
	git("add", ".")
	git("commit", "-m", "add g")
	write("g.txt", "start", "", "#", "# the new", "# more", "#", "export it", "", "#", "# the next", "tail")
	git("add", ".")
	git("commit", "-m", "add a block")
	out := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		b, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for first := 1; first <= 11; first++ {
		for last := first; last <= 11; last++ {
			subjects, err := lineSubjects(t, dir, "g.txt", first, last, "")
			if err != nil {
				t.Fatalf("g.txt:%d-%d: %v", first, last, err)
			}
			for _, line := range strings.Split(out("blame", "--porcelain", fmt.Sprintf("-L%d,%d", first, last), "HEAD", "--", "g.txt"), "\n") {
				if len(line) < 41 || line[40] != ' ' || strings.ContainsAny(line[:40], " /.") {
					continue
				}
				subject := strings.TrimSpace(out("show", "-s", "--format=%s", line[:40]))
				if !slices.Contains(subjects, subject) {
					t.Errorf("g.txt:%d-%d: blame has %q as a writer, the history %q lacks it", first, last, subject, subjects)
				}
			}
		}
	}
}
