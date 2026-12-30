package repository

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

// The diff of two texts is a patch of the repository's own file.
func TestTextDiffIsAPatchOfTheFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, _ := recoveryRepository(t)
	for _, c := range []struct{ name, now, then, want string }{
		{"a.txt", "base\n", "taken back\n", "+taken back"},
		{"sub dir/new.txt", "", "new\n", "+new"},
	} {
		diff, err := TextDiff(ctx, c.name, c.now, c.then, DiffOptions{ContextLines: 3})
		if err != nil || !strings.Contains(diff.Patch, c.want) || !strings.Contains(diff.Patch, "+++ b/"+c.name) {
			t.Fatalf("%s = %q, %v", c.name, diff.Patch, err)
		}
		apply := exec.Command("git", "apply", "--check", "-")
		apply.Dir, apply.Stdin = dir, strings.NewReader(diff.Patch)
		if output, err := apply.CombinedOutput(); err != nil {
			t.Errorf("the patch of %s does not apply: %v\n%s", c.name, err, output)
		}
	}
	diff, err := TextDiff(ctx, "a.txt", "a  b\r\nc\n", "a b\r\nd\n", DiffOptions{IgnoreWhitespace: true})
	if err != nil || strings.Contains(diff.Patch, "-a  b") || !strings.Contains(diff.Patch, "+d") {
		t.Fatalf("without whitespace = %q, %v", diff.Patch, err)
	}
	if _, err := TextDiff(ctx, "../a.txt", "a", "b", DiffOptions{}); err == nil {
		t.Fatal("a path outside the repository was written")
	}
}
