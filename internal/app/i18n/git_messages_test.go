package i18n

import (
	"strings"
	"testing"
)

// Both arguments are strings. A format-type check alone cannot tell whether
// the confirmation names the right file, stash, branch or commit.
func TestGitConfirmationArguments(t *testing.T) {
	for _, tt := range []struct {
		lang, key, first, second, want string
	}{
		{"zh-Hans", "Create branch %s at %s and check it out?", "topic", "abc123", "在 abc123 处创建分支 topic"},
		{"zh-Hant", "Create tag %s at %s?", "v1", "abc123", "在 abc123 處建立標籤 v1"},
		{"zh-Hans", "Discard %s from %s?", "file.go", "stash@{2}", "从储藏 stash@{2} 中丢弃文件 file.go"},
		{"zh-Hant", "Discard %s from %s?", "file.go", "stash@{2}", "從儲藏 stash@{2} 中捨棄檔案 file.go"},
		{"ja", "Discard %s from %s?", "file.go", "stash@{2}", "スタッシュ stash@{2} からファイル file.go"},
	} {
		got := Trf(tt.lang, tt.key, tt.first, tt.second)
		if !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q should contain %q", tt.lang, got, tt.want)
		}
	}
}

func TestWorktreePruneConfirmation(t *testing.T) {
	const key = "Git will remove %d administrative record%s using expiration %q. This does not delete valid worktrees or their files."
	for lang := range buildCatalogs() {
		got := Trf(lang, key, 17, "", "now")
		if strings.Contains(got, "%!") || !strings.Contains(got, "17") || !strings.Contains(got, "now") {
			t.Errorf("%s: invalid worktree count or expiration in %q", lang, got)
		}
	}
}
