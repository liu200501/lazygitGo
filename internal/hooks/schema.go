package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Prompt is the text a person gives an AI so that it writes hooks this app
// takes as they are: every field, target, name and helper, with examples. It
// is built from the same tables the engine uses, so it cannot fall behind.
func Prompt() string {
	var b strings.Builder
	b.WriteString("You write JSON for the hooks of a Git client. Reply with ONE JSON array of hook objects and nothing else: no prose, no code fences.\n\n")
	b.WriteString("A hook is a list of rules that run at some stages. When a rule finds something, the hook's severity decides what happens.\n\n")
	b.WriteString("Hook object:\n")
	b.WriteString(`{"name": "unique name", "enabled": true, "severity": "info|warn|block", "events": ["pre-push"], "branches": [], "remotes": [], "rules": [ ... ]}` + "\n")
	b.WriteString("- severity: info = show a notice and go on; warn = ask before going on; block = stop.\n")
	b.WriteString("- events: where it runs. \"pre-push\" (before a push), \"pre-commit\" (before a commit: the facts are the staged changes and the message being committed), \"pre-delete-branch\" (before a local branch is deleted). One or more.\n")
	b.WriteString("- branches / remotes: optional globs narrowing where the hook runs; empty means everywhere.\n\n")
	b.WriteString("Rule object (every field but the matcher is optional):\n")
	b.WriteString(`{"name": "", "message": "text shown; {count} is how many matched", "targets": ["..."], "if": "expression", "not": false, "hint": [], "regex": "", "glob": [], "words": [], "expr": "", "command": "", "timeout": 30, "severity": ""}` + "\n")
	b.WriteString("- targets: what the rule reads; for each thing it reads, the matcher is asked. With no targets the rule runs once over the whole facts (use expr).\n")
	b.WriteString("- matcher, use at most one: regex (Go syntax, matches anywhere in the text), glob (* crosses folders, ? is one character; on paths it is tried on the path and the file name), words (case-insensitive substrings), expr (an expression that is true when the thing is a problem), command (a shell command run in the repository root; exit 0 passes, any other code or running out of time uses the severity; the facts are in LAZYGITGO_* variables and as JSON on stdin, with the keys Event, Branch, Remote, Target, Head, RemoteHead, NewBranch, Force, FollowTags, User, Total, Behind, Unpublished, Commits (each hash, subject, body, author, committer, coAuthors), Paths, Sizes, Added and AddedTruncated; Added holds a \"+++ b/path\" line for each file and its added lines with a + in front). With no matcher, everything the rule reads is reported.\n")
	b.WriteString("- not: report what does NOT match (\"every subject must match\" = regex + not).\n")
	b.WriteString("- if: an expression; the rule runs only when it is true (e.g. \"force\", `event == \"pre-commit\"`).\n")
	b.WriteString("- hint: for added-lines and history-lines, texts of which a line must hold one before the matcher runs; makes big pushes fast.\n")
	b.WriteString("- severity on a rule overrides the hook's.\n\n")
	b.WriteString("Targets:\n")
	for _, t := range TargetDocs {
		fmt.Fprintf(&b, "- %q: %s. Expression names: %s\n", t.Name, t.Doc, t.Vars)
	}
	b.WriteString("\nExpressions (expr-lang syntax: && || !, ==, in, matches, len(), any(), all(), filter(), lower(), upper(), startsWith, endsWith, contains) see these names:\n")
	for _, e := range EnvDocs {
		fmt.Fprintf(&b, "- %s: %s\n", e.Name, e.Doc)
	}
	b.WriteString("\nExamples:\n")
	examples := []Hook{
		{Name: "No env or key files", Enabled: true, Severity: Block, Events: []Event{EventPreCommit, EventPrePush},
			Rules: []Rule{{Name: "Secret files", Message: "Files that must not be committed: {count}", Targets: []string{TargetHistoryPaths}, Glob: []string{".env", "*.pem", "secrets/*"}}}},
		{Name: "Ticket in the subject", Enabled: true, Severity: Warn, Events: []Event{EventPreCommit},
			Rules: []Rule{{Name: "Ticket number", Message: "Subjects without a ticket number: {count}", Targets: []string{TargetSubject}, Not: true, Regex: `\b[A-Z]+-\d+\b`}}},
		{Name: "Keep release branches", Enabled: true, Severity: Block, Events: []Event{EventPreDeleteBranch},
			Rules: []Rule{{Name: "Protected", Message: "This branch is protected", Targets: []string{TargetBranch}, Glob: []string{"release/*", "main"}}}},
		{Name: "No pushing on Fridays", Enabled: true, Severity: Warn, Events: []Event{EventPrePush},
			Rules: []Rule{{Name: "Friday", Message: "It is Friday", Command: `[ "$(date +%u)" != 5 ]`}}},
		{Name: "Big push to main", Enabled: true, Severity: Warn, Events: []Event{EventPrePush}, Branches: []string{"main"},
			Rules: []Rule{{Name: "Size", Message: "More than 20 commits straight to main", Expr: "total > 20 && !newBranch"}}},
	}
	data, _ := json.MarshalIndent(examples, "", "  ")
	b.Write(data)
	b.WriteString("\n\nWhat I want the hooks to do:\n")
	return b.String()
}
