package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAuthorInitial(t *testing.T) {
	cases := []struct {
		name, email, want string
	}{
		{"Ada Lovelace", "ada@example.com", "A"},
		{"alan turing", "alan@example.com", "A"},
		{"  Grace Hopper  ", "grace@example.com", "G"},
		{"张三", "zhang@example.com", "张"},
		{"", "linus@example.com", "L"},
		{"", "", "?"},
		{"   ", "   ", "?"},
		{"1Password", "one@example.com", "1"},
	}
	for _, tt := range cases {
		if got := authorInitial(tt.name, tt.email); got != tt.want {
			t.Errorf("authorInitial(%q, %q) = %q, want %q", tt.name, tt.email, got, tt.want)
		}
	}
}

func TestAuthorColorFollowsTheAuthor(t *testing.T) {
	// One author keeps one color: across commits, runs, and the case and
	// spacing a name or email was typed in.
	base := avatarColor("Ada Lovelace", "ada@example.com")
	if got := avatarColor("Ada Lovelace", "ada@example.com"); got != base {
		t.Fatalf("the same author got %v then %v", base, got)
	}
	if got := avatarColor("Ada Lovelace", "  ADA@Example.COM "); got != base {
		t.Fatalf("the email's case and spacing changed the color: %v, want %v", got, base)
	}

	// Different people spread over the palette rather than sharing one
	// color.
	distinct := map[s.Color]bool{}
	for _, email := range []string{
		"ada@example.com", "alan@example.com", "grace@example.com",
		"linus@example.com", "octocat@github.com", "torvalds@linux-foundation.org",
	} {
		distinct[avatarColor("", email)] = true
	}
	if len(distinct) < 3 {
		t.Fatalf("six authors share only %d colors", len(distinct))
	}
}

func TestAuthorColorWithoutAnAuthor(t *testing.T) {
	// An author with neither a name nor an email still gets a legible
	// avatar, from the first palette color.
	if got := avatarColor("", ""); got != avatarPalette[0] {
		t.Fatalf("no author got %v, want the first palette color %v", got, avatarPalette[0])
	}
	if got := avatarColor("  ", "  "); got != avatarPalette[0] {
		t.Fatalf("blank author got %v, want the first palette color %v", got, avatarPalette[0])
	}
}

func TestAuthorAvatarUsesNativeControl(t *testing.T) {
	tester := ui.NewTester(func() {
		drawAuthorAvatar("Ada Lovelace", "ada@example.com", 24, nil)
	}, 120, 80)
	t.Cleanup(tester.Close)
	tester.Frame()
	if _, found := tester.AccessByRole(ui.RoleImage, "Ada Lovelace"); !found {
		t.Fatalf("author is not rendered by the native Avatar image role: %q", tester.Texts())
	}
	if !containsText(tester.Texts(), "A") {
		t.Fatalf("native Avatar does not preserve the author initial: %q", tester.Texts())
	}
	if !rectHasColor(tester, "Ada Lovelace", avatarColor("Ada Lovelace", "ada@example.com")) {
		t.Fatal("native Avatar lost the author's stable palette color")
	}
}

func TestAuthorAvatarKeepsUnknownAuthorFallback(t *testing.T) {
	tester := ui.NewTester(func() {
		drawAuthorAvatar("", "", 24, nil)
	}, 120, 80)
	t.Cleanup(tester.Close)
	tester.Frame()
	if !containsText(tester.Texts(), "?") {
		t.Fatalf("unknown author has no visible fallback: %q", tester.Texts())
	}
}
