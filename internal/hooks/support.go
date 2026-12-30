package hooks

import (
	"strconv"
	"strings"
)

// List splits a setting typed as a list: commas, semicolons and line breaks
// separate, blanks are dropped.
func List(text string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// Int reads a number setting, fallback when it is not one.
func Int(text string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

// Glob matches name against a pattern in which * stands for any run of
// characters, slashes included, and ? for one character.
func Glob(pattern, name string) bool {
	px, nx := 0, 0
	star, mark := -1, 0
	for nx < len(name) {
		switch {
		case px < len(pattern) && (pattern[px] == '?' || pattern[px] == name[nx]):
			px++
			nx++
		case px < len(pattern) && pattern[px] == '*':
			star, mark = px, nx
			px++
		case star >= 0:
			px = star + 1
			mark++
			nx = mark
		default:
			return false
		}
	}
	for px < len(pattern) && pattern[px] == '*' {
		px++
	}
	return px == len(pattern)
}

// MatchAny reports whether name matches one of the patterns.
func MatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if Glob(p, name) {
			return true
		}
	}
	return false
}

// MatchAnyFold is MatchAny that ignores case, for addresses.
func MatchAnyFold(patterns []string, name string) bool {
	lower := strings.ToLower(name)
	for _, p := range patterns {
		if Glob(strings.ToLower(p), lower) {
			return true
		}
	}
	return false
}

// CoAuthorsOf reads the Co-authored-by trailers of a commit message.
func CoAuthorsOf(body string) []Person {
	const key = "co-authored-by:"
	var out []Person
	for _, text := range strings.Split(body, "\n") {
		text = strings.TrimSpace(text)
		if len(text) <= len(key) || !strings.EqualFold(text[:len(key)], key) {
			continue
		}
		text = strings.TrimSpace(text[len(key):])
		open, closing := strings.LastIndex(text, "<"), strings.LastIndex(text, ">")
		switch {
		case open >= 0 && closing > open:
			out = append(out, Person{Name: strings.TrimSpace(text[:open]), Email: strings.TrimSpace(text[open+1 : closing])})
		case text != "":
			out = append(out, Person{Name: text})
		}
	}
	return out
}
