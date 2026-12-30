package hooks

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

// What a rule can read. Each target gives the rule one thing at a time, and
// the expression of the rule sees that thing as item, with more under the
// names listed here.
const (
	TargetSubject        = "subject"
	TargetBody           = "body"
	TargetMessage        = "message"
	TargetAuthorEmail    = "author-email"
	TargetCommitterEmail = "committer-email"
	TargetCommits        = "commits"
	TargetBranch         = "branch"
	TargetRemoteBranch   = "remote-branch"
	TargetUserEmail      = "user-email"
	TargetAddedLines     = "added-lines"
	TargetHistoryLines   = "history-lines"
	TargetPaths          = "paths"
	TargetHistoryPaths   = "history-paths"
	TargetPeople         = "people"
)

// TargetDoc says what a target reads, for the prompt and the editor.
type TargetDoc struct {
	Name, Doc, Vars string
}

// TargetDocs are every target.
var TargetDocs = []TargetDoc{
	{TargetSubject, "the first line of each commit's message (merge commits are skipped)", "item, commit"},
	{TargetBody, "the message of each commit after its first line (merge commits are skipped)", "item, commit"},
	{TargetMessage, "the whole message of each commit (merge commits are skipped)", "item, commit"},
	{TargetAuthorEmail, "the author's email of each commit", "item, commit"},
	{TargetCommitterEmail, "the committer's email of each commit", "item, commit"},
	{TargetCommits, "each commit, with no text of its own: use expr", "commit"},
	{TargetBranch, "the local branch: the one pushed, committed on, or deleted", "item"},
	{TargetRemoteBranch, "the branch a push goes to on the remote", "item"},
	{TargetUserEmail, "the email Git would commit as", "item"},
	{TargetAddedLines, "each line the push or the staged changes add, without its +", "item, line, path"},
	{TargetHistoryLines, "each line any pushed commit adds, even when a later commit removes it; for a commit, the staged lines", "item, line, path"},
	{TargetPaths, "each file the push or the commit changes, deletions included; a glob is tried on the path and on the file name", "item, path"},
	{TargetHistoryPaths, "each file any pushed commit adds or changes, even when a later commit deletes it; a deletion alone is not read", "item, path"},
	{TargetPeople, "each author and co-author of the commits, once; matches everyone when it has no matcher", "item, person"},
}

// EnvDoc names something an expression can use.
type EnvDoc struct {
	Name, Doc string
}

// EnvDocs are the names every expression sees.
var EnvDocs = []EnvDoc{
	{"event", `"pre-push", "pre-commit" or "pre-delete-branch"`},
	{"branch", "the local branch (empty on a detached HEAD)"},
	{"remoteBranch", "the branch a push goes to on the remote"},
	{"remote", "the remote a push goes to"},
	{"force", "true for a force push"},
	{"followTags", "true when a push sends tags too"},
	{"newBranch", "true when the remote has no such branch yet"},
	{"behind", "how many commits the remote branch has that this one lacks"},
	{"total", "how many commits are pushed (1 for a commit)"},
	{"unpublished", "commits of a branch about to be deleted that no remote has"},
	{"user", "{name, email} Git would commit as"},
	{"commits", "list of commits, each {hash, subject, body, message, author{name,email}, committer{name,email}, coAuthors[{name,email}], parents}"},
	{"paths", "list of changed file paths"},
	{"fileCount", "how many files changed"},
	{"addedLineCount", "how many lines are added"},
	{"anyOtherAuthor", "true when a commit is by someone other than user"},
	{"anyCoAuthor", "true when a commit has a Co-authored-by"},
	{"authorCount", "how many distinct authors wrote the commits"},
	{"item, commit, line, path, size, person", "the thing the rule is looking at (see targets); size is a file's bytes, 0 when unknown"},
	{"KB, MB, GB", "1024, 1024*1024 and 1024*1024*1024, for sizes: size > 5 * MB"},
	{"glob(pattern, text)", "true when text matches the glob (* crosses folders, ? is one character)"},
	{"anyGlob(list, text)", "glob against a list; anyGlobFold ignores case"},
	{"anyWord(list, text)", "true when text holds one of the words, ignoring case"},
}

// unit is one thing a rule reads.
type unit struct {
	text, primary, extra string
	vars                 map[string]any
	authored, coAuthored int
}

type engine struct {
	f        Facts
	env      map[string]any
	commits  []map[string]any
	paths    []string
	lines    []addedLine
	linesSet bool
	history  []addedLine
	histSet  bool
	people   []*tally
	// partial is set when a rule read something the facts hold only part of.
	partial bool
}

// addedLine is one added line: its file and, when it was read commit by
// commit, the commit that added it.
type addedLine struct{ path, commit, text string }

// where names the line in a finding.
func (l addedLine) where() string {
	if l.commit == "" {
		return l.path
	}
	return l.path + " @ " + short(l.commit)
}

type tally struct {
	who                  Person
	authored, coAuthored int
}

func personMap(p Person) map[string]any { return map[string]any{"name": p.Name, "email": p.Email} }

func newEngine(f Facts) *engine {
	e := &engine{f: f}
	e.paths = f.Paths
	if len(e.paths) == 0 {
		e.paths = addedPaths(f)
	}
	user := strings.ToLower(f.User.Email)
	other, co := false, false
	authors := map[string]bool{}
	for _, c := range f.Commits {
		cm := map[string]any{
			"hash": c.Hash, "subject": c.Subject, "body": c.Body, "message": strings.TrimSpace(c.Subject + "\n" + c.Body),
			"author": personMap(c.Author), "committer": personMap(c.Committer), "parents": c.Parents,
		}
		var cos []any
		for _, p := range c.CoAuthors {
			cos = append(cos, personMap(p))
		}
		cm["coAuthors"] = cos
		e.commits = append(e.commits, cm)
		if user != "" && !strings.EqualFold(c.Author.Email, user) {
			other = true
		}
		co = co || len(c.CoAuthors) > 0
		key := strings.ToLower(c.Author.Email)
		if key == "" {
			key = "name:" + strings.ToLower(c.Author.Name)
		}
		authors[key] = true
	}
	added := len(e.addedLines())
	list := make([]any, 0, len(e.commits))
	for _, c := range e.commits {
		list = append(list, c)
	}
	ev := f.Event
	if ev == "" {
		ev = EventPrePush
	}
	pathList := make([]any, 0, len(e.paths))
	for _, p := range e.paths {
		pathList = append(pathList, p)
	}
	e.env = map[string]any{
		"event": string(ev), "branch": f.Branch, "remoteBranch": f.Target, "remote": f.Remote,
		"force": f.Force, "followTags": f.FollowTags, "newBranch": f.NewBranch, "behind": f.Behind,
		"total": f.Total, "unpublished": f.Unpublished, "user": personMap(f.User), "commits": list,
		"paths": pathList, "fileCount": len(e.paths), "addedLineCount": added,
		"anyOtherAuthor": other, "anyCoAuthor": co, "authorCount": len(authors), "size": 0, "KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30,
	}
	return e
}

// addedPaths are the files whose added lines the facts hold, once each.
func addedPaths(f Facts) []string {
	var paths []string
	seen := map[string]bool{}
	for _, text := range strings.Split(f.Added, "\n") {
		if p, ok := strings.CutPrefix(text, "+++ b/"); ok && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

func (e *engine) addedLines() []addedLine {
	if !e.linesSet {
		e.linesSet, e.lines = true, parseAdded(e.f.Added)
	}
	return e.lines
}

func (e *engine) historyLines() []addedLine {
	if !e.histSet {
		e.histSet, e.history = true, parseAdded(e.f.History)
	}
	return e.history
}

// parseAdded reads the form of Facts.Added and Facts.History. No line is left
// out for its length: minified code and one-line JSON hold keys too.
func parseAdded(added string) []addedLine {
	var out []addedLine
	file, commit := "", ""
	for text := range strings.SplitSeq(added, "\n") {
		switch {
		case strings.HasPrefix(text, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(text, "+++ "), "b/")
		case strings.HasPrefix(text, "+"):
			out = append(out, addedLine{file, commit, text[1:]})
		case strings.HasPrefix(text, "commit "):
			commit = strings.TrimPrefix(text, "commit ")
		}
	}
	return out
}

// clipAt is clip around the match at from: on a long line the start says
// nothing of what was found.
func clipAt(text string, from int) string {
	if from <= 40 || len(text) <= 80 {
		return clip(text)
	}
	return "…" + clip(strings.ToValidUTF8(text[from-20:min(len(text), from+400)], ""))
}

func clip(text string) string {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return text
}

// units are the things a target gives.
func (e *engine) units(target string) []unit {
	var out []unit
	commit := func(i int, text string) unit {
		c := e.f.Commits[i]
		return unit{text: text, primary: line(c), vars: map[string]any{"commit": e.commits[i]}}
	}
	switch target {
	case TargetSubject, TargetBody, TargetMessage:
		for i, c := range e.f.Commits {
			if c.Parents > 1 {
				continue
			}
			text := c.Subject
			switch target {
			case TargetBody:
				text = c.Body
			case TargetMessage:
				text = strings.TrimSpace(c.Subject + "\n" + c.Body)
			}
			out = append(out, commit(i, text))
		}
	case TargetAuthorEmail, TargetCommitterEmail:
		for i, c := range e.f.Commits {
			email := c.Author.Email
			who := c.Author.String()
			if target == TargetCommitterEmail {
				email, who = c.Committer.Email, c.Committer.String()
			}
			u := commit(i, email)
			u.extra = who
			out = append(out, u)
		}
	case TargetCommits:
		for i := range e.f.Commits {
			out = append(out, commit(i, ""))
		}
	case TargetBranch:
		if e.f.Branch != "" {
			out = append(out, unit{text: e.f.Branch, primary: e.f.Branch})
		}
	case TargetRemoteBranch:
		if e.f.Target != "" {
			out = append(out, unit{text: e.f.Target, primary: e.f.Target})
		}
	case TargetUserEmail:
		if e.f.User.Email != "" {
			out = append(out, unit{text: e.f.User.Email, primary: e.f.User.String()})
		}
	case TargetHistoryPaths:
		for _, p := range e.f.HistoryPaths {
			out = append(out, unit{text: p, primary: p, vars: map[string]any{"path": p}})
		}
	case TargetPaths:
		for _, p := range e.paths {
			u := unit{text: p, primary: p, vars: map[string]any{"path": p, "size": 0}}
			if n, ok := e.f.Sizes[p]; ok {
				u.vars["size"], u.extra = int(n), byteSize(n)
			}
			out = append(out, u)
		}
	case TargetPeople:
		for _, t := range e.peopleTally() {
			out = append(out, unit{text: t.who.String(), primary: t.who.String(), authored: t.authored, coAuthored: t.coAuthored,
				vars: map[string]any{"person": map[string]any{"name": t.who.Name, "email": t.who.Email, "authored": t.authored, "coAuthored": t.coAuthored}}})
		}
	}
	return out
}

func (e *engine) peopleTally() []*tally {
	if e.people != nil {
		return e.people
	}
	index := map[string]*tally{}
	var order []string
	add := func(p Person, co bool) {
		key := strings.ToLower(p.Email)
		if key == "" {
			key = "name:" + strings.ToLower(p.Name)
		}
		t := index[key]
		if t == nil {
			t = &tally{who: p}
			index[key] = t
			order = append(order, key)
		}
		if co {
			t.coAuthored++
		} else {
			t.authored++
		}
	}
	for _, c := range e.f.Commits {
		add(c.Author, false)
		for _, co := range c.CoAuthors {
			add(co, true)
		}
	}
	// The most prolific first; ties keep the order they were met in.
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && index[order[j]].authored+index[order[j]].coAuthored > index[order[j-1]].authored+index[order[j-1]].coAuthored; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	e.people = make([]*tally, 0, len(order))
	for _, key := range order {
		e.people = append(e.people, index[key])
	}
	return e.people
}

// Evaluate runs the hooks over the facts. It stops early only when ctx ends.
// A rule that cannot be judged makes a Failure, not a finding.
func Evaluate(ctx context.Context, list []Hook, facts Facts, run Runner) Result {
	var result Result
	var eng *engine
	for _, h := range list {
		if ctx.Err() != nil {
			break
		}
		if !h.appliesTo(facts.Event, facts.Branch, facts.Target, facts.Remote) {
			continue
		}
		result.Ran++
		if eng == nil {
			eng = newEngine(facts)
		}
		eng.partial = false
		for _, r := range h.Rules {
			if ctx.Err() != nil {
				break
			}
			finding, err := eng.rule(ctx, h, r, run)
			if err != nil {
				result.Failures = append(result.Failures, Failure{HookID: h.ID, HookName: h.Name, Reason: ruleLabel(h, r) + ": " + err.Error()})
				continue
			}
			if finding != nil {
				finding.HookID, finding.HookName = h.ID, h.Name
				result.Findings = append(result.Findings, *finding)
			}
		}
		if eng.partial {
			// What was not read cannot be called clean. It asks at most: nothing
			// was found in it either.
			severity := h.Severity
			if severity.rank() > Warn.rank() {
				severity = Warn
			}
			result.Findings = append(result.Findings, Finding{HookID: h.ID, HookName: h.Name, Rule: PartialRule,
				Title: PartialMessage, Template: PartialMessage, Severity: severity, Count: 1})
		}
	}
	return result
}

// PartialRule and PartialMessage are the finding of a hook that could read only
// part of the changes.
const (
	PartialRule    = "Not everything was checked"
	PartialMessage = "Not everything was checked: the changes are too large to read in full"
)

// readsPart reports whether rule r reads something the facts hold only part of.
func (e *engine) readsPart(r Rule) bool {
	text := r.Expr + " " + r.If
	if e.f.AddedTruncated && (slices.Contains(r.Targets, TargetAddedLines) || strings.Contains(text, "addedLineCount")) {
		return true
	}
	if e.f.HistoryTruncated && slices.Contains(r.Targets, TargetHistoryLines) {
		return true
	}
	if len(e.f.Commits) == 0 || e.f.Total <= len(e.f.Commits) {
		return false
	}
	for _, t := range r.Targets {
		switch t {
		case TargetSubject, TargetBody, TargetMessage, TargetAuthorEmail, TargetCommitterEmail, TargetCommits, TargetPeople:
			return true
		}
	}
	for _, name := range []string{"commits", "anyOtherAuthor", "anyCoAuthor", "authorCount"} {
		if hasWord(text, name) {
			return true
		}
	}
	return false
}

func ruleLabel(h Hook, r Rule) string {
	if r.Name != "" {
		return r.Name
	}
	return h.Name
}

func (e *engine) rule(ctx context.Context, h Hook, r Rule, run Runner) (*Finding, error) {
	if r.If != "" {
		ok, err := e.eval(r.If, nil, "")
		if err != nil || !ok {
			return nil, err
		}
	}
	severity := h.Severity
	if r.Severity.Valid() {
		severity = r.Severity
	}
	if r.Command != "" {
		return e.command(ctx, h, r, severity, run)
	}
	e.partial = e.partial || e.readsPart(r)
	match, err := e.matcher(r)
	if err != nil {
		return nil, err
	}
	targets := r.Targets
	var items []Item
	count := 0
	seen := map[string]bool{}
	add := func(u unit) {
		key := u.primary + "\x00" + u.extra
		if seen[key] {
			return
		}
		seen[key] = true
		count++
		if len(items) < ItemLimit {
			items = append(items, Item{Primary: u.primary, Extra: u.extra, Authored: u.authored, CoAuthored: u.coAuthored})
		}
	}
	visit := func(u unit, target string) error {
		hit, err := match(u, target)
		if err == nil && hit != r.Not {
			add(u)
		}
		return err
	}
	if len(targets) == 0 {
		if err := visit(unit{}, ""); err != nil {
			return nil, err
		}
		items = nil
	}
	for _, target := range targets {
		var lines []addedLine
		switch target {
		case TargetAddedLines:
			lines = e.addedLines()
		case TargetHistoryLines:
			lines = e.historyLines()
		}
		// Lines come by the hundred thousand: they are tested as they are, and
		// only what an expression or a finding needs is made of them.
		for _, l := range lines {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if len(r.Hint) > 0 && !containsAny(l.text, r.Hint) {
				continue
			}
			u := unit{text: l.text}
			if r.Expr != "" {
				u.vars = map[string]any{"line": l.text, "path": l.path}
			}
			hit, err := match(u, target)
			if err != nil {
				return nil, err
			}
			if hit == r.Not {
				continue
			}
			from := 0
			if r.Regex != "" && !r.Not {
				if re, err := compileRegex(r.Regex); err == nil {
					if at := re.FindStringIndex(l.text); at != nil {
						from = at[0]
					}
				}
			}
			add(unit{primary: l.where(), extra: clipAt(l.text, from)})
		}
		for _, u := range e.units(target) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err := visit(u, target); err != nil {
				return nil, err
			}
		}
	}
	if count == 0 {
		return nil, nil
	}
	// A rule with no targets lists nothing, so there is nothing left over.
	more := 0
	if len(targets) > 0 {
		more = max(0, count-len(items))
	}
	return &Finding{Rule: r.Name, Title: title(h, r, count), Template: template(h, r), Severity: severity, Target: strings.Join(targets, ","),
		Count: count, Items: items, More: more}, nil
}

func containsAny(text string, list []string) bool {
	for _, s := range list {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}

// template is what a finding says, with {count} where the number goes.
func template(h Hook, r Rule) string {
	msg := r.Message
	if msg == "" {
		msg = ruleLabel(h, r)
		if len(r.Targets) > 0 {
			msg += ": {count}"
		}
	}
	return msg
}

func title(h Hook, r Rule, count int) string {
	return strings.ReplaceAll(template(h, r), "{count}", strconv.Itoa(count))
}

func (e *engine) command(ctx context.Context, h Hook, r Rule, severity Severity, run Runner) (*Finding, error) {
	if run == nil {
		return nil, nil
	}
	h.Command, h.Timeout = r.Command, r.Timeout
	if h.Timeout <= 0 {
		h.Timeout = DefaultCommandTime
	}
	output, code, err := run(ctx, h, e.f)
	// A command that ran out of time did not pass; one that never ran says
	// nothing either way, and stays a failure.
	var late *TimeoutError
	if err != nil && !errors.As(err, &late) {
		return nil, err
	}
	if code == 0 && late == nil {
		return nil, nil
	}
	var items []Item
	if late != nil {
		items = append(items, Item{Primary: late.Message})
	}
	for _, text := range strings.Split(strings.TrimSpace(output), "\n") {
		if text = strings.TrimRight(text, "\r \t"); text != "" {
			items = append(items, Item{Primary: text})
		}
	}
	more := 0
	if len(items) > ItemLimit {
		more, items = len(items)-ItemLimit, items[:ItemLimit]
	}
	name := ruleLabel(h, r)
	msg := r.Message
	if msg == "" {
		msg = fmt.Sprintf("%s reported a problem (exit %d)", name, code)
		if late != nil {
			msg = name
		}
	}
	return &Finding{Rule: r.Name, Title: strings.ReplaceAll(msg, "{count}", strconv.Itoa(code)), Template: msg, Severity: severity, Count: code, Items: items, More: more}, nil
}

// matcher builds the test of a rule over one unit of one target.
func (e *engine) matcher(r Rule) (func(u unit, target string) (bool, error), error) {
	switch {
	case r.Regex != "":
		re, err := compileRegex(r.Regex)
		if err != nil {
			return nil, err
		}
		return func(u unit, _ string) (bool, error) { return re.MatchString(u.text), nil }, nil
	case len(r.Glob) > 0:
		return func(u unit, target string) (bool, error) {
			switch target {
			case TargetPaths, TargetHistoryPaths:
				return MatchAny(r.Glob, u.text) || MatchAny(r.Glob, path.Base(u.text)), nil
			case TargetAuthorEmail, TargetCommitterEmail, TargetUserEmail:
				return MatchAnyFold(r.Glob, u.text), nil
			}
			return MatchAny(r.Glob, u.text), nil
		}, nil
	case len(r.Words) > 0:
		words := make([]string, 0, len(r.Words))
		for _, w := range r.Words {
			if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
				words = append(words, w)
			}
		}
		return func(u unit, _ string) (bool, error) { return containsAny(strings.ToLower(u.text), words), nil }, nil
	case r.Expr != "":
		if _, err := compileExpr(r.Expr); err != nil {
			return nil, err
		}
		return func(u unit, _ string) (bool, error) { return e.eval(r.Expr, u.vars, u.text) }, nil
	}
	return func(unit, string) (bool, error) { return true, nil }, nil
}

var (
	regexCache sync.Map
	exprCache  sync.Map
)

func compileRegex(src string) (*regexp.Regexp, error) {
	if re, ok := regexCache.Load(src); ok {
		return re.(*regexp.Regexp), nil
	}
	re, err := regexp.Compile(src)
	if err != nil {
		return nil, fmt.Errorf("regex: %w", err)
	}
	regexCache.Store(src, re)
	return re, nil
}

// exprFunctions are the helpers every expression has.
func exprFunctions() []expr.Option {
	list := func(v any) []string {
		var out []string
		switch items := v.(type) {
		case []string:
			return items
		case []any:
			for _, it := range items {
				if s, ok := it.(string); ok {
					out = append(out, s)
				}
			}
		}
		return out
	}
	str := func(v any) string { s, _ := v.(string); return s }
	return []expr.Option{
		expr.Function("glob", func(p ...any) (any, error) { return Glob(str(p[0]), str(p[1])), nil }, new(func(string, string) bool)),
		expr.Function("anyGlob", func(p ...any) (any, error) { return MatchAny(list(p[0]), str(p[1])), nil }, new(func([]string, string) bool), new(func([]any, string) bool)),
		expr.Function("anyGlobFold", func(p ...any) (any, error) { return MatchAnyFold(list(p[0]), str(p[1])), nil }, new(func([]string, string) bool), new(func([]any, string) bool)),
		expr.Function("anyWord", func(p ...any) (any, error) {
			text := strings.ToLower(str(p[1]))
			for _, w := range list(p[0]) {
				if w != "" && strings.Contains(text, strings.ToLower(w)) {
					return true, nil
				}
			}
			return false, nil
		}, new(func([]string, string) bool), new(func([]any, string) bool)),
	}
}

// sampleEnv has every name an expression may use, so that a misspelt one is
// found when the expression is compiled, not when a push is made.
func sampleEnv() map[string]any {
	person := map[string]any{"name": "", "email": ""}
	commit := map[string]any{"hash": "", "subject": "", "body": "", "message": "", "author": person, "committer": person,
		"coAuthors": []any{person}, "parents": 0}
	return map[string]any{
		"event": "", "branch": "", "remoteBranch": "", "remote": "", "force": false, "followTags": false, "newBranch": false,
		"behind": 0, "total": 0, "unpublished": 0, "user": person, "commits": []any{commit}, "paths": []any{""},
		"fileCount": 0, "addedLineCount": 0, "anyOtherAuthor": false, "anyCoAuthor": false, "authorCount": 0,
		"item": "", "commit": commit, "line": "", "path": "", "size": 0, "KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30, "person": map[string]any{"name": "", "email": "", "authored": 0, "coAuthored": 0},
	}
}

func compileExpr(src string) (*vm.Program, error) {
	if p, ok := exprCache.Load(src); ok {
		return p.(*vm.Program), nil
	}
	options := append([]expr.Option{expr.Env(sampleEnv()), expr.AsBool()}, exprFunctions()...)
	program, err := expr.Compile(src, options...)
	if err != nil {
		return nil, errors.New("expression: " + strings.SplitN(err.Error(), "\n", 2)[0])
	}
	exprCache.Store(src, program)
	return program, nil
}

// eval runs an expression over the facts and, when a rule is reading
// something, that thing.
func (e *engine) eval(src string, vars map[string]any, item string) (bool, error) {
	program, err := compileExpr(src)
	if err != nil {
		return false, err
	}
	for k, v := range vars {
		e.env[k] = v
	}
	e.env["item"] = item
	out, err := expr.Run(program, e.env)
	for k := range vars {
		if k == "size" {
			e.env[k] = 0
			continue
		}
		delete(e.env, k)
	}
	if err != nil {
		return false, errors.New("expression: " + strings.SplitN(err.Error(), "\n", 2)[0])
	}
	ok, _ := out.(bool)
	return ok, nil
}

// Validate says why a hook's rules cannot run, or nil. Evaluate reports the
// same faults as failures; the editor asks first so that they are never saved.
func Validate(h Hook) error {
	if len(h.Rules) == 0 {
		return errors.New("a hook needs at least one rule")
	}
	for i, r := range h.Rules {
		label := fmt.Sprintf("rule %d", i+1)
		if r.Name != "" {
			label += " (" + r.Name + ")"
		}
		matchers := 0
		for _, set := range []bool{r.Regex != "", len(r.Glob) > 0, len(r.Words) > 0, r.Expr != "", r.Command != ""} {
			if set {
				matchers++
			}
		}
		if matchers > 1 {
			return fmt.Errorf("%s: use only one of regex, glob, words, expr and command", label)
		}
		for _, t := range r.Targets {
			if !slices.ContainsFunc(TargetDocs, func(d TargetDoc) bool { return d.Name == t }) {
				return fmt.Errorf("%s: unknown target %q", label, t)
			}
		}
		if r.Severity != "" && !r.Severity.Valid() {
			return fmt.Errorf("%s: severity must be info, warn or block", label)
		}
		if r.Command != "" && (r.Timeout < 0 || r.Timeout > MaxCommandTime) {
			return fmt.Errorf("%s: timeout must be from 1 to %d seconds", label, MaxCommandTime)
		}
		if r.Regex != "" {
			if _, err := compileRegex(r.Regex); err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
		}
		for _, src := range []string{r.Expr, r.If} {
			if src != "" {
				if _, err := compileExpr(src); err != nil {
					return fmt.Errorf("%s: %w", label, err)
				}
			}
		}
	}
	return nil
}

// byteSize writes a size the way a person reads it.
func byteSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
