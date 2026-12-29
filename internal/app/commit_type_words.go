package app

import (
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
)

// commitTypeWords are the types as each language writes them, for teams whose
// commits are not in English. They go into the commit, so they are not part of
// the interface's translations and do not follow its language.
var commitTypeWords = map[string]map[string]string{
	"zh-Hans": {"feat": "功能", "fix": "修复", "refactor": "重构", "perf": "性能", "style": "格式", "test": "测试",
		"build": "构建", "ci": "CI", "docs": "文档", "chore": "杂项", "revert": "回退"},
	"zh-Hant": {"feat": "功能", "fix": "修復", "refactor": "重構", "perf": "效能", "style": "格式", "test": "測試",
		"build": "建置", "ci": "CI", "docs": "文件", "chore": "雜項", "revert": "還原"},
	"ja": {"feat": "機能", "fix": "修正", "refactor": "リファクタリング", "perf": "性能", "style": "書式", "test": "テスト",
		"build": "ビルド", "ci": "CI", "docs": "ドキュメント", "chore": "雑務", "revert": "取り消し"},
	"ko": {"feat": "기능", "fix": "수정", "refactor": "리팩터링", "perf": "성능", "style": "서식", "test": "테스트",
		"build": "빌드", "ci": "CI", "docs": "문서", "chore": "기타", "revert": "되돌리기"},
	"es": {"feat": "función", "fix": "corrección", "refactor": "refactorización", "perf": "rendimiento", "style": "estilo", "test": "prueba",
		"build": "compilación", "ci": "ci", "docs": "documentación", "chore": "mantenimiento", "revert": "reversión"},
	"fr": {"feat": "fonctionnalité", "fix": "correctif", "refactor": "refactorisation", "perf": "performance", "style": "style", "test": "test",
		"build": "compilation", "ci": "ci", "docs": "documentation", "chore": "maintenance", "revert": "annulation"},
}

// commitTypeAliases are other spellings people write for the types.
var commitTypeAliases = map[string][]string{
	"feat":     {"feature", "features", "feats", "new", "新增", "新功能", "特性", "新特性"},
	"fix":      {"fixes", "fixed", "fixing", "bug", "bugs", "bugfix", "bugfixes", "bug-fix", "hotfix", "hotfixes", "hot-fix", "security", "修正", "修复bug", "热修复", "熱修復", "バグ修正", "버그수정", "bug fix", "hot fix"},
	"refactor": {"refactors", "refactored", "refactoring", "refact", "refac", "リファクタ", "리팩토링"},
	"perf":     {"performance", "perfs", "optimize", "optimise", "optimization", "optimisation", "优化", "優化", "最適化", "최적화"},
	"style":    {"styles", "styling", "样式", "樣式", "スタイル", "스타일"},
	"test":     {"tests", "testing"},
	"build":    {"builds", "deps", "dep", "dependencies", "依赖", "依賴", "相依"},
	"ci":       {"ci/cd", "cicd"},
	"docs":     {"doc", "documentation", "document", "문서화", "文書"},
	"chore":    {"chores", "release", "发布", "發布", "發佈", "其他", "雑用"},
	"revert":   {"reverts", "reverted", "reverting", "回滚", "回滾", "撤销", "撤銷"},
	"merge":    {"merges", "merged", "合并", "合併", "マージ", "병합"},
}

// commitTypeNames finds the type a word stands for, in any of the languages:
// a list shows commits of people who chose another one.
var commitTypeNames = func() map[string]string {
	names := map[string]string{"merge": "merge"}
	for _, kind := range commitTypes {
		names[kind.Name] = kind.Name
	}
	for _, words := range commitTypeWords {
		for name, word := range words {
			names[strings.ToLower(word)] = name
		}
	}
	for name, words := range commitTypeAliases {
		for _, word := range words {
			if names[word] == "" {
				names[word] = name
			}
		}
	}
	return names
}()

// commitTypeNamed is the type a word stands for, or "".
func commitTypeNamed(word string) string { return commitTypeNames[strings.ToLower(word)] }

// offeredCommitTypeWord says the form writes types with this word, in one of
// its languages.
func offeredCommitTypeWord(word string) bool {
	name := commitTypeNamed(word)
	if strings.EqualFold(word, name) {
		return name != "merge"
	}
	for _, words := range commitTypeWords {
		if strings.EqualFold(words[name], word) {
			return true
		}
	}
	return false
}

// commitTypeWord is how the commit form writes a type.
func (a *app) commitTypeWord(name string) string {
	if word := commitTypeWords[a.commitTypeLanguage()][name]; word != "" {
		return word
	}
	return name
}

// commitTypeLanguage is the language the commit form writes types in: English,
// which every tool reads, until the user chooses another.
func (a *app) commitTypeLanguage() string { return i18n.Normalize(a.settings.CommitTypeLanguage) }
