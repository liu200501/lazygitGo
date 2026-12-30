// Package hooks is the app's own hooks: what a hook is, the facts a push, a
// commit or a branch deletion is judged by, and the rules that judge them. A
// hook is a list of rules, all written out in its JSON: a rule reads one part
// of the facts and tests it with a regular expression, globs, words, an
// expression or a command. The built-in checks are only presets that expand
// into such rules. The package reads no repository and draws nothing; the
// facts are read once, by the caller, and only as far as the enabled hooks ask
// (see Needs).
package hooks

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// Event is the moment a hook runs: before a push, or before a commit.
type Event string

const (
	EventPrePush   Event = "pre-push"
	EventPreCommit Event = "pre-commit"
	// EventPreDeleteBranch is before a local branch is deleted.
	EventPreDeleteBranch Event = "pre-delete-branch"
)

// Events are every event, in the order the gallery lists them.
var Events = []Event{EventPrePush, EventPreCommit, EventPreDeleteBranch}

// Valid reports whether e is an event the app knows.
func (e Event) Valid() bool { return slices.Contains(Events, e) }

// Supports reports whether a hook of kind k can run at event e. A commit has
// no remote, no outgoing commits to count and no authors to list, so only the
// checks that read the branch, the message, the staged changes or a command
// make sense before it.
func (k Kind) Supports(e Event) bool {
	return slices.Contains(kindEvents[k], e)
}

// kindEvents are the stages each kind makes sense at. A commit has no remote,
// no outgoing commits to count and no authors to list; a deleted branch has
// only a name and the work on it.
var kindEvents = map[Kind][]Event{
	KindAuthors:     {EventPrePush},
	KindIdentity:    {EventPrePush},
	KindProtected:   {EventPrePush, EventPreCommit, EventPreDeleteBranch},
	KindWIP:         {EventPrePush, EventPreCommit},
	KindMessage:     {EventPrePush, EventPreCommit},
	KindCount:       {EventPrePush},
	KindBehind:      {EventPrePush},
	KindSecrets:     {EventPrePush, EventPreCommit},
	KindConflict:    {EventPrePush, EventPreCommit},
	KindDebug:       {EventPrePush, EventPreCommit},
	KindCoAuthor:    {EventPrePush, EventPreCommit},
	KindPattern:     {EventPrePush, EventPreCommit, EventPreDeleteBranch},
	KindWords:       {EventPrePush, EventPreCommit, EventPreDeleteBranch},
	KindFiles:       {EventPrePush, EventPreCommit},
	KindSize:        {EventPrePush, EventPreCommit},
	KindBigFiles:    {EventPrePush, EventPreCommit},
	KindDetached:    {EventPreCommit},
	KindEmail:       {EventPrePush, EventPreCommit},
	KindUnpublished: {EventPreDeleteBranch},
	KindCommand:     {EventPrePush, EventPreCommit, EventPreDeleteBranch},
}

// EventsOf are the stages kind k supports, in stage order.
func EventsOf(k Kind) []Event { return kindEvents[k] }

// KindsFor are the kinds a hook of event e can be, in gallery order.
func KindsFor(e Event) []Kind {
	var out []Kind
	for _, k := range Kinds {
		if k.Supports(e) {
			out = append(out, k)
		}
	}
	return out
}

// Severity is what a finding does: tell, ask first, or stop.
type Severity string

const (
	// Info shows a notice and lets the push go.
	Info Severity = "info"
	// Warn holds the push for a confirmation.
	Warn Severity = "warn"
	// Block stops the push until the hook is turned off or the cause is gone.
	Block Severity = "block"
)

func (s Severity) rank() int {
	switch s {
	case Block:
		return 3
	case Warn:
		return 2
	case Info:
		return 1
	}
	return 0
}

// Valid reports whether s names a severity.
func (s Severity) Valid() bool { return s.rank() > 0 }

// Kind is what a hook checks.
type Kind string

const (
	// KindAuthors lists who wrote and who co-wrote the commits being pushed.
	KindAuthors Kind = "authors"
	// KindIdentity flags commits written or committed under another address.
	KindIdentity Kind = "identity"
	// KindProtected flags a push to a branch that should not be pushed to.
	KindProtected Kind = "protected-branch"
	// KindWIP flags commits left as work in progress, fixups and the like.
	KindWIP Kind = "wip"
	// KindMessage flags commit subjects that break a format.
	KindMessage Kind = "message"
	// KindCount flags a push of more commits than expected.
	KindCount Kind = "commit-count"
	// KindBehind flags a push to a branch the remote has moved on.
	KindBehind Kind = "behind"
	// KindSecrets flags lines that look like keys and tokens.
	KindSecrets Kind = "secrets"
	// KindConflict flags merge conflict markers left in the changes.
	KindConflict Kind = "conflict-markers"
	// KindDebug flags debugging leftovers in the changes: a debugger call, a
	// stray log line.
	KindDebug Kind = "debug-leftovers"
	// KindCoAuthor forbids, or requires, a Co-authored-by trailer.
	KindCoAuthor Kind = "co-author"
	// KindPattern tests a subject, a message, a branch name or the added lines
	// against a regular expression.
	KindPattern Kind = "pattern"
	// KindWords flags words in a message, the changes or a branch name.
	KindWords Kind = "banned-words"
	// KindFiles flags changes to files by their path.
	KindFiles Kind = "forbidden-files"
	// KindSize flags changes that add too many lines or touch too many files.
	KindSize Kind = "large-change"
	// KindBigFiles flags files larger than a size.
	KindBigFiles Kind = "large-files"
	// KindDetached flags a commit made with no branch checked out.
	KindDetached Kind = "detached-head"
	// KindEmail flags an email the changes are not allowed under.
	KindEmail Kind = "email-rule"
	// KindUnpublished flags a branch holding commits no remote has.
	KindUnpublished Kind = "unpublished-work"
	// KindCommand runs the user's own command.
	KindCommand Kind = "command"
)

// Kinds are every kind, in the order the gallery lists them.
var Kinds = []Kind{KindAuthors, KindIdentity, KindProtected, KindWIP, KindMessage, KindCount, KindBehind, KindSecrets, KindConflict, KindDebug, KindCoAuthor, KindPattern, KindWords, KindFiles, KindBigFiles, KindSize, KindDetached, KindEmail, KindUnpublished, KindCommand}

// Valid reports whether k is a kind the app knows.
func (k Kind) Valid() bool {
	for _, known := range Kinds {
		if k == known {
			return true
		}
	}
	return false
}

// Hook is a named list of rules with the stages it runs at and what a finding
// does. Everything it checks is in Rules; Kind and Params are only read from
// settings written by an earlier version, and are expanded into rules when a
// list is normalized.
type Hook struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Enabled  bool     `json:"enabled"`
	Severity Severity `json:"severity"`
	// Events are the stages the hook runs at; none means a push.
	Events []Event `json:"events"`
	// Branches and Remotes narrow where the hook runs, as glob patterns. A
	// push is matched by its local branch and the branch it goes to.
	Branches []string `json:"branches"`
	Remotes  []string `json:"remotes"`
	Rules    []Rule   `json:"rules"`

	// Legacy fields of the first versions.
	Kind    Kind              `json:"kind,omitempty"`
	Event   Event             `json:"event,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	Command string            `json:"command,omitempty"`
	Timeout int               `json:"timeout,omitempty"`
}

// Rule is one test. It reads Targets (see TargetDocs), asks the matcher about
// each thing it reads, and reports what matches, or, with Not, what does not.
// At most one of Regex, Glob, Words, Expr and Command is the matcher; a rule
// with none reports everything it reads.
type Rule struct {
	// Name and Message say what a finding is about. Message may use {count}.
	Name    string `json:"name,omitempty"`
	Message string `json:"message,omitempty"`
	// Targets are what the rule reads; none means the facts as a whole, once.
	Targets []string `json:"targets,omitempty"`
	// If is an expression; the rule runs only when it is true.
	If string `json:"if,omitempty"`
	// Not reports what the matcher does not match.
	Not bool `json:"not,omitempty"`
	// Hint lists texts of which a line must hold one before it is tested, so a
	// rule over thousands of lines costs little.
	Hint []string `json:"hint,omitempty"`

	Regex   string   `json:"regex,omitempty"`
	Glob    []string `json:"glob,omitempty"`
	Words   []string `json:"words,omitempty"`
	Expr    string   `json:"expr,omitempty"`
	Command string   `json:"command,omitempty"`
	// Timeout is the seconds a command may take.
	Timeout int `json:"timeout,omitempty"`
	// Severity overrides the hook's for this rule.
	Severity Severity `json:"severity,omitempty"`
}

// MaxCommandTime is the longest a command may be given.
const MaxCommandTime = 600

// DefaultCommandTime is a command's time when none is set.
const DefaultCommandTime = 30

// Person is a name and an email address.
type Person struct{ Name, Email string }

func (p Person) String() string {
	switch {
	case p.Name == "":
		return p.Email
	case p.Email == "":
		return p.Name
	}
	return p.Name + " <" + p.Email + ">"
}

// Commit is one outgoing commit, or the commit being made.
type Commit struct {
	Hash, Subject string
	// Body is the message after the subject, read only when a hook asked.
	Body              string
	Author, Committer Person
	CoAuthors         []Person
	Parents           int
}

// Facts is what a push, a commit or a branch deletion is judged by.
type Facts struct {
	// Event is what the facts are for; empty means a push. A commit's facts
	// hold the commit being made as the one entry of Commits, with its message,
	// and its staged changes as Added and Paths.
	Event                  Event
	Root                   string
	Branch, Remote, Target string
	Head, RemoteHead       string
	NewBranch              bool
	Force, FollowTags      bool
	// User is the identity Git would commit as.
	User Person
	// Commits are the outgoing ones, newest first. Total counts them all,
	// including those past the read's limit.
	Commits []Commit
	Total   int
	// Behind counts the remote's commits this branch lacks.
	Behind int
	// Unpublished counts the commits of a branch that no remote has; it is
	// read for a branch about to be deleted.
	Unpublished int
	// Paths are every file the push or the commit changes, deletions too.
	Paths []string
	// Sizes are the sizes in bytes of the files of Paths as the push or the
	// commit leaves them; a deleted file has none.
	Sizes map[string]int64
	// Added are the added lines, as "+++ b/path" headers and "+" lines, cut at
	// a size limit.
	Added          string
	AddedTruncated bool
	// History are the lines each outgoing commit adds, whether or not a later
	// one removes them: the remote keeps every commit. It has the form of Added
	// with a "commit hash" line where the next commit starts. A commit being
	// made has its staged lines here.
	History          string
	HistoryTruncated bool
	// HistoryPaths are the files those commits add or change; one that is only
	// deleted is not among them.
	HistoryPaths []string
}

// Needs says what a read of the facts must carry for the hooks at hand.
type Needs struct {
	Behind, Diff, Body, Paths, Sizes bool
	// History and HistoryPaths ask for what each commit adds.
	History, HistoryPaths bool
}

// NeedsOf is what the hooks that run need, read off their rules: the targets
// they read and the names their expressions and commands use.
func NeedsOf(list []Hook) Needs {
	var n Needs
	for _, h := range list {
		for _, r := range h.Rules {
			for _, t := range r.Targets {
				switch t {
				case TargetAddedLines:
					n.Diff = true
				case TargetHistoryLines:
					n.History = true
				case TargetHistoryPaths:
					n.HistoryPaths = true
				case TargetPaths:
					n.Paths = true
				case TargetBody, TargetMessage:
					n.Body = true
				}
			}
			if r.Command != "" {
				n.Behind, n.Diff, n.Body, n.Paths, n.Sizes = true, true, true, true, true
				continue
			}
			text := r.Expr + " " + r.If
			n.Behind = n.Behind || strings.Contains(text, "behind")
			n.Diff = n.Diff || strings.Contains(text, "addedLineCount")
			n.Paths = n.Paths || strings.Contains(text, "paths") || strings.Contains(text, "fileCount")
			if hasWord(text, "size") {
				n.Sizes, n.Paths = true, true
			}
			n.Body = n.Body || strings.Contains(text, "body") || strings.Contains(text, "message")
			if strings.Contains(text, "fileCount") || strings.Contains(text, "addedLineCount") {
				n.Paths, n.Diff = true, true
			}
		}
	}
	return n
}

// Item is one line under a finding.
type Item struct {
	// Primary is the thing named: a person, a commit, a path.
	Primary string
	// Extra says more of it: the line a rule matched, the output of a command.
	Extra string
	// Authored and CoAuthored count a person's commits.
	Authored, CoAuthored int
}

// Finding is what a rule found.
type Finding struct {
	HookID, HookName string
	// Rule is the rule's name, Title what is said of the finding.
	Rule, Title string
	// Template is the message before {count} was filled in.
	Template string
	Severity Severity
	// Target is what the rule read.
	Target string
	// Count is how many things matched.
	Count int
	Items []Item
	// More counts the items left out of Items.
	More int
}

// Failure is a hook that could not be judged: a bad pattern, a command that
// would not start.
type Failure struct {
	HookID, HookName, Reason string
}

// Result is what the hooks said about one push.
type Result struct {
	Findings []Finding
	Failures []Failure
	// Ran counts the hooks that were run.
	Ran int
}

// Worst is the strongest severity among the findings, "" when there are none.
func (r Result) Worst() Severity {
	var worst Severity
	for _, f := range r.Findings {
		if f.Severity.rank() > worst.rank() {
			worst = f.Severity
		}
	}
	return worst
}

// For names branch in the findings that say nothing of where they were found,
// for a run over several branches.
func (r Result) For(branch string) Result {
	r.Findings = slices.Clone(r.Findings)
	for i, f := range r.Findings {
		if f.Target != "" {
			continue // its items are commits, files or branches already
		}
		if len(f.Items) == 0 {
			r.Findings[i].Items = []Item{{Primary: branch}}
			continue
		}
		items := slices.Clone(f.Items)
		for j := range items {
			items[j].Primary = branch + ": " + items[j].Primary
		}
		r.Findings[i].Items = items
	}
	return r
}

// Merge adds the findings of next, of another branch in the same action. What
// the same rule found again, as in the commits two stacked branches share, is
// said once.
func (r Result) Merge(next Result) Result {
	r.Findings, r.Failures = slices.Clone(r.Findings), slices.Clone(r.Failures)
	r.Ran += next.Ran
	for _, f := range next.Findings {
		at := slices.IndexFunc(r.Findings, func(have Finding) bool {
			return have.HookID == f.HookID && have.Rule == f.Rule && have.Template == f.Template && have.Severity == f.Severity && have.Target == f.Target
		})
		if at < 0 {
			r.Findings = append(r.Findings, f)
			continue
		}
		have := &r.Findings[at]
		have.Items = slices.Clone(have.Items)
		for _, item := range f.Items {
			same := slices.IndexFunc(have.Items, func(i Item) bool { return i.Primary == item.Primary && i.Extra == item.Extra })
			switch {
			case same >= 0:
				have.Items[same].Authored = max(have.Items[same].Authored, item.Authored)
				have.Items[same].CoAuthored = max(have.Items[same].CoAuthored, item.CoAuthored)
			case len(have.Items) < ItemLimit:
				have.Items = append(have.Items, item)
			default:
				have.More++
			}
		}
		have.More = max(have.More, f.More)
		if have.Target != "" {
			have.Count = len(have.Items) + have.More
			have.Title = strings.ReplaceAll(have.Template, "{count}", strconv.Itoa(have.Count))
		}
	}
	for _, f := range next.Failures {
		if !slices.Contains(r.Failures, f) {
			r.Failures = append(r.Failures, f)
		}
	}
	return r
}

// Runner runs a command rule and says what it printed and how it ended. A code
// of 0 passes and any other is a finding of the hook's severity, as is a
// TimeoutError; another error means the command could not be judged. The hook
// it is given carries the rule's Command and Timeout.
type Runner func(ctx context.Context, hook Hook, facts Facts) (output string, code int, err error)

// TimeoutError is a command stopped for taking longer than it may.
type TimeoutError struct{ Message string }

func (e *TimeoutError) Error() string { return e.Message }

// ItemLimit is how many items a finding lists.
const ItemLimit = 40

// Stages are the events the hook runs at; a hook with none is a push's.
func (h Hook) Stages() []Event {
	if len(h.Events) == 0 {
		if h.Event != "" {
			return []Event{h.Event}
		}
		return []Event{EventPrePush}
	}
	return h.Events
}

// runsAt reports whether the hook is one of event e; a hook with no event is a
// push's.
func (h Hook) runsAt(e Event) bool {
	if e == "" {
		e = EventPrePush
	}
	return slices.Contains(h.Stages(), e)
}

// Applies reports whether the hook runs for this push: it is enabled, is for
// the push, and its scope names the branch and the remote.
func (h Hook) Applies(branch, target, remote string) bool {
	return h.appliesTo(EventPrePush, branch, target, remote)
}

func (h Hook) appliesTo(e Event, branch, target, remote string) bool {
	if !h.Enabled || !h.runsAt(e) {
		return false
	}
	if len(h.Branches) > 0 && !MatchAny(h.Branches, branch) && !MatchAny(h.Branches, target) {
		return false
	}
	return len(h.Remotes) == 0 || remote == "" || MatchAny(h.Remotes, remote)
}

// Active lists the hooks that run for a push of branch.
func Active(list []Hook, branch string) []Hook { return ActiveAt(EventPrePush, list, branch) }

// ActiveAt lists the hooks that run at event e on branch.
func ActiveAt(e Event, list []Hook, branch string) []Hook {
	var active []Hook
	for _, h := range list {
		if h.Enabled && h.runsAt(e) && (len(h.Branches) == 0 || MatchAny(h.Branches, branch)) {
			active = append(active, h)
		}
	}
	return active
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

func line(c Commit) string { return short(c.Hash) + "  " + c.Subject }

// hasWord reports whether text uses name as a name of its own.
func hasWord(text, name string) bool {
	for i := 0; ; {
		at := strings.Index(text[i:], name)
		if at < 0 {
			return false
		}
		start, end := i+at, i+at+len(name)
		before := start == 0 || !isNameChar(text[start-1])
		after := end >= len(text) || !isNameChar(text[end])
		if before && after {
			return true
		}
		i = end
	}
}

func isNameChar(c byte) bool {
	return c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
