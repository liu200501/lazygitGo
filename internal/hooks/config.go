package hooks

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Parameter names of the kinds of the first versions. Kinds are now presets:
// a preset expands into rules, and these name the values it is built from.
const (
	ParamAllow       = "allow"
	ParamForeignOnly = "foreignOnly"
	ParamPatterns    = "patterns"
	ParamForceOnly   = "forceOnly"
	ParamWords       = "words"
	ParamRegex       = "regex"
	ParamMaxSubject  = "maxSubject"
	ParamMax         = "max"
	ParamTerms       = "terms"
	ParamMode        = "mode"
	ParamField       = "field"
	ParamMaxLines    = "maxLines"
	ParamMaxFiles    = "maxFiles"
	ParamMaxFileMB   = "maxFileMB"
)

// What a pattern or words preset looks at, and how it reads.
const (
	FieldSubject = "subject"
	FieldBody    = "body"
	FieldMessage = "message"
	FieldBranch  = "branch"
	FieldChanges = "changes"

	ModeForbid  = "forbid"
	ModeRequire = "require"
	ModeMatch   = "must-match"
	ModeNoMatch = "must-not-match"
)

// Default values of the presets.
const (
	DefaultProtected   = "main, master, release/*"
	DefaultWords       = "wip, fixup!, squash!, amend!, nopush, do not push"
	DefaultRegex       = `^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([^)]+\))?!?: .+`
	DefaultMaxCommits  = 50
	DefaultFiles       = ".env, *.pem, *.key, id_rsa*, *.p12, *.keystore"
	DefaultMaxLines    = 1000
	DefaultMaxFiles    = 50
	DefaultMaxFileMB   = 5
	DefaultTerms       = "debugger, console.log(, console.debug(, pdb.set_trace(, breakpoint(), binding.pry, dbg!("
	DefaultTicketRegex = `\b[A-Z][A-Z0-9]+-\d+\b`
)

// secretRules are the shapes of text that are a credential, each with the texts
// a line holds when it may be one.
var secretRules = []struct {
	name, regex, expr string
	hint              []string
}{
	{name: "AWS access key", regex: `\b(AKIA|ASIA)[0-9A-Z]{16}\b`, hint: []string{"AKIA", "ASIA"}},
	{name: "Private key", regex: `-----BEGIN (RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY`, hint: []string{"PRIVATE KEY"}},
	{name: "GitHub token", regex: `\b(gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{36,})\b`, hint: []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"}},
	{name: "GitLab token", regex: `\bgl(pat|dt|rt|ptt|cbt|ft|soat|agent|oas)-[A-Za-z0-9_-]{20,}`, hint: []string{"gl"}},
	{name: "Slack token", regex: `\bxox[abeprs]-[A-Za-z0-9-]{10,}|\bxapp-[0-9]-[A-Za-z0-9-]{10,}`, hint: []string{"xox", "xapp-"}},
	{name: "Stripe live key", regex: `\b[sr]k_live_[0-9a-zA-Z]{20,}`, hint: []string{"_live_"}},
	{name: "Google API key", regex: `\bAIza[0-9A-Za-z_-]{35}\b`, hint: []string{"AIza"}},
	{name: "Anthropic API key", regex: `\bsk-ant-[A-Za-z0-9_-]{20,}`, hint: []string{"sk-ant-"}},
	{name: "OpenAI API key", regex: `\bsk-(proj|svcacct|admin)-[A-Za-z0-9_-]{20,}|\bsk-[A-Za-z0-9]{20}T3BlbkFJ[A-Za-z0-9]{20}`, hint: []string{"sk-"}},
	{name: "Package registry token", regex: `\bnpm_[A-Za-z0-9]{36}\b|\bpypi-[A-Za-z0-9_-]{50,}`, hint: []string{"npm_", "pypi-"}},
	// A value that starts like a variable or a placeholder is not the secret.
	{name: "Hard-coded secret", regex: `(?i)` + secretNames + `["']?\s*(:=|=>|[:=])\s*["'][^"'\s$<{%][^"'\s]{15,}["']`, hint: secretNameHints},
	// Without quotes, as in .env and YAML files, a value is only told from code
	// by holding nothing else on the line and more than one digit.
	{name: "Secret in a settings file", expr: `item matches "` + settingsSecret + `[A-Za-z0-9+/=~-]{20,}\\s*$" && item matches "` + settingsSecret + `[A-Za-z+/=~-]*[0-9][A-Za-z+/=~-]*[0-9]"`,
		hint: secretNameHints},
}

const (
	secretNames    = `(api[_-]?key|access[_-]?key|secret[_-]?key|private[_-]?key|auth[_-]?key|secret|passwd|password|token)`
	settingsSecret = `(?i)^\\s*(export\\s+|- )?[A-Z0-9_.-]*` + secretNames + `\\s*[:=]\\s*`
)

var secretNameHints = []string{"key", "Key", "KEY", "ecret", "ECRET", "asswd", "ASSWD", "assword", "ASSWORD", "oken", "OKEN"}

// conflictRegex matches the markers that carry a name. The ======= between them
// is left to them: on its own it is also how Markdown underlines a heading.
const conflictRegex = `^(<{7}|>{7}|\|{7})( |$)`

var conflictHints = []string{"<<<<<<<", ">>>>>>>", "|||||||"}

func quoteList(list []string) string {
	parts := make([]string, len(list))
	for i, s := range list {
		parts[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// wipRegex matches a subject that starts with, or holds, one of the words.
func wipRegex(words []string) string {
	var prefixes, inside []string
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		switch {
		case w == "":
		case strings.Contains(w, " "):
			inside = append(inside, regexp.QuoteMeta(w))
		default:
			prefixes = append(prefixes, regexp.QuoteMeta(w))
		}
	}
	var parts []string
	if len(prefixes) > 0 {
		parts = append(parts, `^[\[(]?(?:`+strings.Join(prefixes, "|")+`)(?:$|[^A-Za-z0-9])`)
	}
	parts = append(parts, inside...)
	if len(parts) == 0 {
		return ""
	}
	return "(?i)" + strings.Join(parts, "|")
}

func fieldTargets(field string) []string {
	switch field {
	case FieldBody:
		return []string{TargetBody}
	case FieldMessage:
		return []string{TargetMessage}
	case FieldBranch:
		return []string{TargetBranch}
	case FieldChanges:
		return []string{TargetAddedLines}
	}
	return []string{TargetSubject}
}

// rulesFor is the rules a preset of kind stands for, built from params.
func rulesFor(kind Kind, p map[string]string, command string, timeout int) []Rule {
	get := func(key, fallback string) string {
		if v := strings.TrimSpace(p[key]); v != "" {
			return v
		}
		return fallback
	}
	switch kind {
	case KindAuthors:
		r := Rule{Name: "Authors and co-authors", Message: "Authors and co-authors of the new commits ({count} people)", Targets: []string{TargetPeople}}
		if strings.EqualFold(p[ParamForeignOnly], "true") {
			r.If = "anyOtherAuthor || anyCoAuthor"
		} else {
			// Only when the push involves more than one person: a co-author,
			// or more than one distinct author. A solo push stays quiet.
			r.If = "anyCoAuthor || authorCount > 1"
		}
		return []Rule{r}
	case KindIdentity:
		allow := List(p[ParamAllow])
		return []Rule{{
			Name: "Commits under another email", Message: "Commits not under your email: {count}",
			Targets: []string{TargetAuthorEmail, TargetCommitterEmail},
			Expr:    `user.email != "" && item != "" && lower(item) != lower(user.email) && !anyGlobFold(` + quoteList(allow) + `, item)`,
		}}
	case KindProtected:
		r := Rule{Name: "Protected branch", Message: "Protected branch ({count})", Targets: []string{TargetBranch, TargetRemoteBranch}, Glob: List(get(ParamPatterns, DefaultProtected))}
		if strings.EqualFold(p[ParamForceOnly], "true") {
			r.If = "force"
			r.Message = "Force push to a protected branch ({count})"
		}
		return []Rule{r}
	case KindWIP:
		return []Rule{{Name: "Unfinished commit", Message: "Unfinished commits: {count}", Targets: []string{TargetSubject}, Regex: wipRegex(List(get(ParamWords, DefaultWords)))}}
	case KindMessage:
		var rules []Rule
		pattern := strings.TrimSpace(p[ParamRegex])
		if pattern == "" && strings.TrimSpace(p[ParamMaxSubject]) == "" {
			pattern = DefaultRegex
		}
		if pattern != "" {
			rules = append(rules, Rule{Name: "Subject format", Message: "Commit subjects that break the format: {count}", Targets: []string{TargetSubject}, Not: true,
				Regex: "(?:" + pattern + ")|^(?:fixup|squash)!"})
		}
		if n := Int(p[ParamMaxSubject], 0); n > 0 {
			rules = append(rules, Rule{Name: "Subject length", Message: "Subjects longer than " + strconv.Itoa(n) + ": {count}", Targets: []string{TargetSubject},
				Expr: "len(item) > " + strconv.Itoa(n)})
		}
		return rules
	case KindCount:
		n := Int(p[ParamMax], DefaultMaxCommits)
		return []Rule{{Name: "Large push", Message: "This push has more than " + strconv.Itoa(n) + " commits", Expr: "total > " + strconv.Itoa(n)}}
	case KindBehind:
		return []Rule{{Name: "Remote has newer commits", Message: "The remote branch has commits this branch does not", Expr: "behind > 0 && !force && !newBranch"}}
	case KindSecrets:
		var rules []Rule
		for _, s := range secretRules {
			rules = append(rules, Rule{Name: s.name, Message: s.name + ": {count}", Targets: []string{TargetHistoryLines}, Regex: s.regex, Expr: s.expr, Hint: s.hint})
		}
		return rules
	case KindConflict:
		return []Rule{{Name: "Conflict markers", Message: "Conflict markers left in the changes: {count}", Targets: []string{TargetAddedLines},
			Regex: conflictRegex, Hint: conflictHints}}
	case KindDebug:
		return []Rule{{Name: "Debug leftovers", Message: "Debug leftovers in the changes: {count}", Targets: []string{TargetAddedLines}, Words: List(get(ParamTerms, DefaultTerms))}}
	case KindCoAuthor:
		if p[ParamMode] == ModeRequire {
			return []Rule{{Name: "Co-author required", Message: "Commits without a co-author: {count}", Targets: []string{TargetCommits}, Expr: "commit.parents < 2 && len(commit.coAuthors) == 0"}}
		}
		return []Rule{{Name: "No co-authors", Message: "Commits with a co-author: {count}", Targets: []string{TargetCommits}, Expr: "len(commit.coAuthors) > 0"}}
	case KindPattern:
		return []Rule{{Name: "Pattern rule", Message: "Breaks the pattern rule: {count}", Targets: fieldTargets(p[ParamField]),
			Regex: get(ParamRegex, DefaultTicketRegex), Not: p[ParamMode] != ModeNoMatch && p[ParamField] != FieldChanges}}
	case KindWords:
		return []Rule{{Name: "Words not allowed", Message: "Words not allowed found: {count}", Targets: fieldTargets(get(ParamField, FieldMessage)), Words: List(p[ParamWords])}}
	case KindFiles:
		return []Rule{{Name: "Files not allowed", Message: "Changes to files that are not allowed: {count}", Targets: []string{TargetHistoryPaths}, Glob: List(get(ParamPatterns, DefaultFiles))}}
	case KindSize:
		return []Rule{
			{Name: "Too many lines", Message: "The changes add more than " + strconv.Itoa(Int(p[ParamMaxLines], DefaultMaxLines)) + " lines", Expr: "addedLineCount > " + strconv.Itoa(Int(p[ParamMaxLines], DefaultMaxLines))},
			{Name: "Too many files", Message: "The changes touch more than " + strconv.Itoa(Int(p[ParamMaxFiles], DefaultMaxFiles)) + " files", Expr: "fileCount > " + strconv.Itoa(Int(p[ParamMaxFiles], DefaultMaxFiles))},
		}
	case KindBigFiles:
		mb := strconv.Itoa(Int(p[ParamMaxFileMB], DefaultMaxFileMB))
		return []Rule{{Name: "Large files", Message: "Files that are too large: {count}", Targets: []string{TargetPaths}, Expr: "size > " + mb + " * MB"}}
	case KindDetached:
		return []Rule{{Name: "Detached HEAD", Message: "No branch is checked out", If: `event == "pre-commit"`, Expr: `branch == ""`}}
	case KindEmail:
		allow := quoteList(List(get(ParamAllow, "*@example.com")))
		return []Rule{
			{Name: "Commit email", Message: "Your email is not an allowed one", If: `event == "pre-commit"`, Expr: `user.email != "" && !anyGlobFold(` + allow + `, user.email)`},
			{Name: "Commits under other emails", Message: "Commits not under an allowed email: {count}", If: `event == "pre-push"`, Targets: []string{TargetAuthorEmail, TargetCommitterEmail},
				Expr: `item != "" && !anyGlobFold(` + allow + `, item)`},
		}
	case KindUnpublished:
		return []Rule{{Name: "Unpublished commits", Message: "The branch has commits that no remote has", Expr: "unpublished > 0"}}
	case KindCommand:
		return []Rule{{Name: "Command", Command: command, Timeout: timeout}}
	}
	return nil
}

// defaultParams are the values a new hook of a kind starts from.
func defaultParams(kind Kind) map[string]string {
	switch kind {
	case KindAuthors:
		return map[string]string{ParamForeignOnly: "false"}
	case KindProtected:
		return map[string]string{ParamPatterns: DefaultProtected}
	case KindWIP:
		return map[string]string{ParamWords: DefaultWords}
	case KindMessage:
		return map[string]string{ParamRegex: DefaultRegex, ParamMaxSubject: "0"}
	case KindCount:
		return map[string]string{ParamMax: strconv.Itoa(DefaultMaxCommits)}
	case KindDebug:
		return map[string]string{ParamTerms: DefaultTerms}
	case KindCoAuthor:
		return map[string]string{ParamMode: ModeForbid}
	case KindPattern:
		return map[string]string{ParamField: FieldSubject, ParamMode: ModeMatch, ParamRegex: DefaultTicketRegex}
	case KindWords:
		return map[string]string{ParamField: FieldChanges, ParamWords: "FIXME, XXX, DO NOT COMMIT"}
	case KindFiles:
		return map[string]string{ParamPatterns: DefaultFiles}
	case KindBigFiles:
		return map[string]string{ParamMaxFileMB: strconv.Itoa(DefaultMaxFileMB)}
	case KindSize:
		return map[string]string{ParamMaxLines: strconv.Itoa(DefaultMaxLines), ParamMaxFiles: strconv.Itoa(DefaultMaxFiles)}
	case KindEmail:
		return map[string]string{ParamAllow: "*@example.com"}
	}
	return nil
}

// presetNames are what a new hook of each kind is called.
var presetNames = map[Kind]string{
	KindAuthors: "Show authors and co-authors", KindIdentity: "Commits under another email", KindProtected: "Protected branches",
	KindWIP: "Unfinished commits", KindMessage: "Commit message format", KindCount: "Large pushes", KindBehind: "Remote has newer commits",
	KindSecrets: "Keys and tokens in the changes", KindConflict: "Conflict markers in the changes", KindDebug: "Debug leftovers in the changes",
	KindCoAuthor: "No co-authors", KindPattern: "Ticket number in the subject", KindWords: "Words not allowed in the changes",
	KindFiles: "Files that must not be committed", KindSize: "Large changes", KindBigFiles: "Large files", KindDetached: "Commit on a detached HEAD",
	KindEmail: "Only my work email", KindUnpublished: "Branch has unpublished commits", KindCommand: "My command",
}

// presetStages are where a new hook of a kind runs.
var presetStages = map[Kind][]Event{
	KindAuthors: {EventPrePush}, KindIdentity: {EventPrePush}, KindCount: {EventPrePush}, KindBehind: {EventPrePush},
	KindProtected: {EventPrePush, EventPreCommit, EventPreDeleteBranch},
	KindWIP:       {EventPrePush, EventPreCommit}, KindMessage: {EventPrePush, EventPreCommit}, KindSecrets: {EventPrePush, EventPreCommit},
	KindConflict: {EventPrePush, EventPreCommit}, KindDebug: {EventPrePush, EventPreCommit}, KindCoAuthor: {EventPrePush, EventPreCommit},
	KindPattern: {EventPrePush, EventPreCommit}, KindWords: {EventPrePush, EventPreCommit}, KindFiles: {EventPrePush, EventPreCommit},
	KindSize: {EventPrePush, EventPreCommit}, KindBigFiles: {EventPrePush, EventPreCommit}, KindEmail: {EventPrePush, EventPreCommit},
	KindDetached: {EventPreCommit}, KindUnpublished: {EventPreDeleteBranch},
	KindCommand: {EventPrePush},
}

// Template is a new hook of a kind, ready to save: its name, a severity that
// suits it, the stages it runs at and the rules it stands for, all written out.
func Template(kind Kind) Hook {
	h := Hook{Name: presetNames[kind], Enabled: true, Severity: Warn, Events: slices.Clone(presetStages[kind]),
		Branches: []string{}, Remotes: []string{}}
	switch kind {
	case KindProtected, KindSecrets, KindConflict, KindFiles, KindBigFiles:
		h.Severity = Block
	case KindCommand:
		h.Rules = rulesFor(kind, nil, "./scripts/check.sh", DefaultCommandTime)
		return h
	}
	h.Rules = rulesFor(kind, defaultParams(kind), "", 0)
	return h
}

// TemplateFor is Template for a hook that runs at event e alone.
func TemplateFor(e Event, kind Kind) Hook {
	h := Template(kind)
	if kind.Supports(e) {
		h.Events = []Event{e}
	}
	return h
}

// originalDefaults are the built-in hooks of the first version; a list kept
// from then is given the others once, and a hook it dropped stays dropped.
var originalDefaults = map[string]bool{
	"builtin-authors": true, "builtin-identity": true, "builtin-protected-branch": true, "builtin-wip": true,
	"builtin-message": true, "builtin-commit-count": true, "builtin-behind": true, "builtin-secrets": true,
}

// Defaults are the hooks a new installation has: the author check is on, and
// every other built-in is there to be turned on.
func Defaults() []Hook {
	var list []Hook
	for _, kind := range Kinds {
		if kind == KindCommand {
			continue
		}
		h := Template(kind)
		h.ID = "builtin-" + string(kind)
		h.Enabled = kind == KindAuthors
		list = append(list, h)
	}
	return list
}

// Normalize makes a stored list safe to run: a hook of an earlier version is
// turned into rules, unknown stages are dropped, every hook has a unique id, a
// severity and sane limits. A nil list stays nil, which is how the defaults
// are told from a list the user emptied.
func Normalize(list []Hook) []Hook {
	if list == nil {
		return nil
	}
	out := make([]Hook, 0, len(list))
	seen := map[string]bool{}
	for _, h := range list {
		if len(h.Rules) == 0 && h.Kind.Valid() {
			h.Rules = rulesFor(h.Kind, h.Params, h.Command, h.Timeout)
			if h.Kind == KindCommand && h.Timeout <= 0 {
				h.Rules[0].Timeout = DefaultCommandTime
			}
		}
		if len(h.Rules) == 0 {
			continue
		}
		events := h.Events
		if h.Event != "" {
			events = append([]Event{h.Event}, events...)
		}
		var stages []Event
		for _, e := range events {
			if e.Valid() && !slices.Contains(stages, e) {
				stages = append(stages, e)
			}
		}
		if len(stages) == 0 {
			if len(events) > 0 {
				continue // only stages this version does not know
			}
			stages = []Event{EventPrePush}
		}
		h.Events = stages
		h.Kind, h.Event, h.Params, h.Command, h.Timeout = "", "", nil, "", 0
		h.Name = strings.TrimSpace(h.Name)
		if h.Name == "" {
			h.Name = "Hook"
		}
		if !h.Severity.Valid() {
			h.Severity = Warn
		}
		h.Branches, h.Remotes = trimmed(h.Branches), trimmed(h.Remotes)
		if h.Branches == nil {
			h.Branches = []string{}
		}
		if h.Remotes == nil {
			h.Remotes = []string{}
		}
		rules := make([]Rule, len(h.Rules))
		copy(rules, h.Rules)
		for i := range rules {
			if rules[i].Command != "" {
				rules[i].Command = strings.TrimSpace(rules[i].Command)
				if rules[i].Timeout <= 0 {
					rules[i].Timeout = DefaultCommandTime
				}
				rules[i].Timeout = min(rules[i].Timeout, MaxCommandTime)
			}
		}
		h.Rules = rules
		if h.ID == "" || seen[h.ID] {
			h.ID = NewID(seen)
		}
		seen[h.ID] = true
		out = append(out, h)
	}
	return out
}

// AddNewDefaults adds the built-in hooks a list kept from an earlier version
// lacks. They arrive turned off, once; a hook removed afterwards stays removed.
func AddNewDefaults(list []Hook) []Hook {
	taken := map[string]bool{}
	for _, h := range list {
		taken[h.ID] = true
	}
	for _, h := range Defaults() {
		if taken[h.ID] || originalDefaults[h.ID] {
			continue
		}
		h.Name = UniqueName(list, h.Name, -1)
		list = append(list, h)
	}
	return list
}

func trimmed(list []string) []string {
	var out []string
	for _, item := range list {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// NewID is an id no hook in taken has.
func NewID(taken map[string]bool) string {
	for n := len(taken) + 1; ; n++ {
		id := "hook-" + strconv.Itoa(n)
		if !taken[id] {
			return id
		}
	}
}

// UniqueName is name, or name with a number after it when another hook has it.
func UniqueName(list []Hook, name string, skip int) string {
	taken := func(candidate string) bool {
		for i, h := range list {
			if i != skip && strings.EqualFold(h.Name, candidate) {
				return true
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	for n := 2; ; n++ {
		if candidate := name + " " + strconv.Itoa(n); !taken(candidate) {
			return candidate
		}
	}
}

// presetHints say what a preset checks, for the gallery.
var presetHints = map[Kind]string{
	KindAuthors:     "Lists who wrote and who co-wrote the commits about to be pushed.",
	KindIdentity:    "Flags commits written or committed under another email than yours.",
	KindProtected:   "Stops pushes, commits and deletions on branches such as main or release/*.",
	KindWIP:         "Catches WIP, fixup! and squash! commits before they go out.",
	KindMessage:     "Checks commit subjects against a format, such as Conventional Commits.",
	KindCount:       "Warns when a push carries many more commits than usual.",
	KindBehind:      "Warns when the remote branch has commits this branch does not.",
	KindSecrets:     "Looks for keys and tokens in the lines that are added.",
	KindConflict:    "Flags merge conflict markers left in the lines that are added.",
	KindDebug:       "Flags debugger calls and stray log lines in the lines that are added.",
	KindCoAuthor:    "Stops commits that name a co-author, or that lack one.",
	KindPattern:     "Tests a commit subject, message, branch name or the changes against a regex.",
	KindWords:       "Flags words you do not want in a message, a branch name or the changes.",
	KindFiles:       "Stops changes to files by name or folder, such as .env, *.pem or secrets/*.",
	KindBigFiles:    "Stops files larger than a size in megabytes.",
	KindSize:        "Warns when the changes add many lines or touch many files.",
	KindDetached:    "Warns when you commit with no branch checked out.",
	KindEmail:       "Flags an email that is not one you allow, such as your work address.",
	KindUnpublished: "Warns before you delete a branch whose commits no remote has.",
	KindCommand:     "Runs your own command. A failing exit warns or blocks.",
}

// PresetHint is what a preset checks, in a sentence.
func PresetHint(kind Kind) string { return presetHints[kind] }
