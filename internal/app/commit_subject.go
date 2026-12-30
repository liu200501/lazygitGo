package app

import (
	"regexp"
	"strings"
)

// commitSubjectParts is a subject that names its type, taken apart. People
// write the convention in many ways; what counts is that a known type stands
// first and a mark sets it off, so an ordinary sentence such as "Fix the
// build" is never taken for one.
type commitSubjectParts struct {
	lead     string // what stands before the type: an emoji, a ticket, "fixup!"
	kind     string // the type it is, as commitTypes names it, or "merge"
	word     string // the type as written
	scope    string
	breaking bool
	text     string // the description, as written
	// sentence is set where the type is the verb of a sentence that Git or a
	// site wrote, which nothing should take away.
	sentence bool
}

// subjectSpace is the room before a subject and around its marks.
const subjectSpace = " \t\u00a0\u3000\ufeff"

const commitTypeWordPattern = `((?i:ci/cd|bug fix|hot fix)|[\p{L}\p{M}\w]+(?:-[\p{L}\p{M}\w]+)*)`

var (
	// commitLeadPattern is what may stand before a type: Git's fixup marks,
	// a gitmoji or its code, a ticket, and a note in brackets.
	commitLeadPattern = regexp.MustCompile(`^(?:(?:(?:fixup|squash|amend)!|:[a-z0-9_+-]+:|[\p{So}\p{Sk}\x{200D}\x{FE0F}]+|\[[^\[\]]*\]|【[^【】]*】|#\d+:?|[A-Z][A-Z0-9]*-\d+:?)\s*)+`)
	// commitColonPattern is "type(scope)!: text", with room around any mark
	// and the marks in either width.
	commitColonPattern = regexp.MustCompile(`^` + commitTypeWordPattern + `\s*([!！]?)\s*(?:[(（\[]([^()（）\[\]]*)[)）\]])?\s*([!！]?)\s*[:：](.*)$`)
	// commitDashPattern is "type - text".
	commitDashPattern = regexp.MustCompile(`^` + commitTypeWordPattern + `(?:[(（]([^()（）]*)[)）])?([!！]?)\s+[-–—]+\s+(.*)$`)
	// commitBracketPattern is "[type] text", with a scope or colon after.
	commitBracketPattern = regexp.MustCompile(`^[\[【]\s*` + commitTypeWordPattern + `\s*(?:[(（]([^()（）]*)[)）])?\s*([!！]?)\s*[\]】](?:[(（]([^()（）]*)[)）])?\s*([!！]?)\s*[:：]?(.*)$`)
	// commitMergePattern is a merge as Git and the hosting sites write it.
	commitMergePattern = regexp.MustCompile(`^((?i:merged?))\s+((?i:(?:remote(?:-tracking)? )?branch|tag|commit|changes from|pull request|merge request|bookmark|pr|mr|remote|upstream|origin)[\s/#!].*|(?i:(?:remote-tracking )?branches|tags|commits|pull requests|merge requests)\s+['"#!].*|'.*|"[^"]*"\s+into\s.*|\S+\s+into\s.*|[#!]\d.*)$`)
	// commitMergeChinesePattern is the same from tools in Chinese, which put no
	// space after the word.
	commitMergeChinesePattern = regexp.MustCompile(`^(合并|合併)\s*((?:远程|遠端|远端)?(?:分支|标签|標籤|提交|拉取请求|拉取請求|合并请求|合併請求|请求|請求|PR|MR|'|“|#|!).*)$`)
	// commitMergedInPattern is Bitbucket's "Merged in branch (pull request #1)".
	commitMergedInPattern = regexp.MustCompile(`^((?i:merged))\s+((?i:in)\s.*)$`)
	// commitRevertPattern is what git revert writes.
	commitRevertPattern = regexp.MustCompile(`^((?i:revert))\s+(".*)$`)
)

// parseCommitSubject takes a subject apart, or reports that it names no type.
func parseCommitSubject(subject string) (commitSubjectParts, bool) {
	subject = strings.TrimLeft(subject, subjectSpace)
	// A type in brackets would pass for a lead, so the whole is tried first.
	if parts, ok := parseTypedSubject(subject); ok {
		return parts, true
	}
	lead := commitLeadPattern.FindString(subject)
	for lead != "" {
		if parts, ok := parseTypedSubject(subject[len(lead):]); ok {
			parts.lead = lead
			return parts, true
		}
		// The last of several brackets may be the type itself.
		at := strings.LastIndexAny(lead, "[【")
		if at <= 0 {
			break
		}
		lead = lead[:at]
	}
	return commitSubjectParts{}, false
}

func parseTypedSubject(subject string) (commitSubjectParts, bool) {
	found := func(word, scope string, breaking bool, text string) (commitSubjectParts, bool) {
		kind := commitTypeNamed(word)
		return commitSubjectParts{kind: kind, word: word, scope: strings.TrimSpace(scope), breaking: breaking,
			text: strings.TrimLeft(text, " \t\u00a0\u3000")}, kind != ""
	}
	if m := commitColonPattern.FindStringSubmatch(subject); m != nil {
		// A second colon or two slashes make it code or an address, as in
		// test::run.
		if strings.HasPrefix(m[5], ":") || strings.HasPrefix(m[5], "//") {
			return commitSubjectParts{}, false
		}
		if parts, ok := found(m[1], m[3], m[2]+m[4] != "", m[5]); ok {
			return parts, true
		}
	}
	if m := commitBracketPattern.FindStringSubmatch(subject); m != nil {
		if parts, ok := found(m[1], m[2]+m[4], m[3]+m[5] != "", m[6]); ok {
			return parts, true
		}
	}
	if m := commitDashPattern.FindStringSubmatch(subject); m != nil {
		if parts, ok := found(m[1], m[2], m[3] != "", m[4]); ok {
			return parts, true
		}
	}
	for _, pattern := range []*regexp.Regexp{commitMergePattern, commitMergedInPattern, commitMergeChinesePattern} {
		if m := pattern.FindStringSubmatch(subject); m != nil {
			return commitSubjectParts{kind: "merge", word: m[1], text: m[2], sentence: true}, true
		}
	}
	if m := commitRevertPattern.FindStringSubmatch(subject); m != nil {
		return commitSubjectParts{kind: "revert", word: m[1], text: m[2], sentence: true}, true
	}
	return commitSubjectParts{}, false
}

// with is the subject with its type written as word, in the usual form.
func (c commitSubjectParts) with(word string) string {
	if c.scope != "" {
		word += "(" + c.scope + ")"
	}
	if c.breaking {
		word += "!"
	}
	return c.lead + word + ": " + c.text
}

// summaryCommitType names the known type a summary starts with, or "". The
// type may be written in any of the languages the form offers.
func summaryCommitType(summary string) string {
	parts, ok := parseCommitSubject(summary)
	if !ok || parts.sentence || parts.kind == "merge" {
		return "" // the form has no such type
	}
	return parts.kind
}

// splitTaggedSubject takes the type off a subject. rest keeps what stood
// before the type and the scope, so the tag stands for the type alone.
func splitTaggedSubject(subject string) (tag commitTypeTag, breaking bool, rest string, ok bool) {
	parts, ok := parseCommitSubject(subject)
	if !ok {
		return tag, false, subject, false
	}
	tag = commitTypeTags[parts.kind]
	tag.word = parts.word
	return tag, parts.breaking, taggedSubjectRest(parts.lead, parts.scope, parts.text), true
}

// taggedSubjectRest is what stands beside a tag.
func taggedSubjectRest(lead, scope, text string) string {
	var words []string
	if lead = strings.TrimSpace(lead); lead != "" {
		words = append(words, lead)
	}
	if scope != "" {
		words = append(words, scope+":")
	}
	if text != "" {
		words = append(words, text)
	}
	return strings.Join(words, " ")
}
