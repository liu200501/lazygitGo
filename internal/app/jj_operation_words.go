package app

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// jjOperationKinds are the kinds of jj operation, in the order the filter offers
// them. jj writes no kind of its own: jjOperationKind reads it from the
// description.
var jjOperationKinds = []string{
	"Commit", "New change", "Describe", "Checkout",
	"Rebase", "Rewrite", "Abandon", "Undo",
	"Bookmark", "Tag", "Fetch", "Push",
	"Remote", "Workspace", "Snapshot", "Other",
}

const (
	jjUndoPrefix     = "undo: restore to operation "
	jjRedoPrefix     = "redo: restore to operation "
	jjCheckoutPrefix = "check out git remote's branch: "
	jjSnapshot       = "snapshot working copy"
)

// jjOperationWords leads from how a description begins to its kind. The first
// that fits wins, so the longer beginnings come first.
var jjOperationWords = []struct{ prefix, kind string }{
	{jjSnapshot, "Snapshot"},
	{"undo", "Undo"}, {"redo", "Undo"}, {"restore to operation", "Undo"}, {"revert operation", "Undo"},
	{"new ", "New change"}, {"create initial working-copy commit", "New change"},
	{"describe ", "Describe"},
	{"edit commit metadata", "Rewrite"},
	{"check out ", "Checkout"}, {"edit commit", "Checkout"}, {"move forward", "Checkout"},
	{"move backward", "Checkout"}, {"move sideways", "Checkout"}, {"updated to revision", "Checkout"},
	{"rebase ", "Rebase"},
	{"abandon ", "Abandon"},
	{"commit ", "Commit"},
	{"create bookmark", "Bookmark"}, {"delete bookmark", "Bookmark"}, {"point bookmark", "Bookmark"},
	{"rename bookmark", "Bookmark"}, {"forget bookmark", "Bookmark"}, {"track remote bookmark", "Bookmark"},
	{"untrack remote bookmark", "Bookmark"}, {"advance bookmark", "Bookmark"}, {"move bookmark", "Bookmark"},
	{"set tag", "Tag"}, {"delete tag", "Tag"}, {"create tag", "Tag"}, {"track remote tag", "Tag"},
	{"untrack remote tag", "Tag"},
	{"fetch ", "Fetch"},
	{"push ", "Push"},
	{"add git remote", "Remote"}, {"remove git remote", "Remote"}, {"rename git remote", "Remote"},
	{"set url of git remote", "Remote"},
	{"add workspace", "Workspace"}, {"forget workspace", "Workspace"}, {"remove workspace", "Workspace"},
	{"rename workspace", "Workspace"},
	{"squash ", "Rewrite"}, {"split ", "Rewrite"}, {"restore into", "Rewrite"}, {"absorb ", "Rewrite"},
	{"duplicate ", "Rewrite"}, {"parallelize ", "Rewrite"}, {"simplify ", "Rewrite"}, {"fixed ", "Rewrite"},
	{"arrange ", "Rewrite"}, {"revert commit", "Rewrite"}, {"resolve conflicts", "Rewrite"},
	{"sign commit", "Rewrite"}, {"unsign commit", "Rewrite"}, {"edit file", "Rewrite"},
	{"delete paths", "Rewrite"}, {"make paths", "Rewrite"}, {"run: rewrite", "Rewrite"},
	{"converge", "Rewrite"},
}

// jjOperationKind names the kind of a jj operation from its description.
func jjOperationKind(description string) string {
	text := strings.ToLower(strings.TrimSpace(description))
	for _, word := range jjOperationWords {
		if strings.HasPrefix(text, word.prefix) {
			return word.kind
		}
	}
	return "Other"
}

var jjLongID = regexp.MustCompile(`\b[0-9a-f]{40,}\b`)

// jjOperationText is a jj operation in one line. jj's own words stay, with IDs
// cut short, but for the few that are always the same.
func jjOperationText(entry repository.Commit) string {
	description := strings.TrimSpace(strings.SplitN(entry.Subject, "\n", 2)[0])
	switch {
	case entry.OperationRoot():
		return tr("Start of the operation log")
	case description == "":
		return tr("(no description set)")
	case description == jjSnapshot:
		return tr("Edits in the working copy")
	}
	if branch, ok := strings.CutPrefix(description, jjCheckoutPrefix); ok {
		return trf("Check out %s", branch)
	}
	return jjLongID.ReplaceAllStringFunc(description, func(id string) string {
		if len(id) == 40 {
			return id[:8]
		}
		return id[:12]
	})
}

// jjOperationLook is the icon and the colour a kind is told apart by.
func jjOperationLook(kind string) (*ui.SVG, style.Color) {
	switch kind {
	case "Commit":
		return commitNodeIcon, style.Palette.Success
	case "New change":
		return plusIcon, style.Palette.Success
	case "Describe":
		return editIcon, style.Palette.Success
	case "Checkout":
		return branchIcon, wbBranchInk
	case "Rebase":
		return rebaseIcon, style.Palette.Success
	case "Rewrite":
		return layersIcon, style.Palette.Success
	case "Abandon":
		return trashIcon, style.Palette.Danger
	case "Undo":
		return undoIcon, style.Palette.Warning
	case "Bookmark":
		return branchesIcon, wbBranchInk
	case "Tag":
		return tagsIcon, wbBranchInk
	case "Fetch":
		return fetchIcon, style.Palette.Accent
	case "Push":
		return pushIcon, style.Palette.Accent
	case "Remote":
		return remotesIcon, style.Palette.TextMuted
	case "Workspace":
		return worktreesIcon, style.Palette.TextMuted
	case "Snapshot":
		return diskIcon, style.Palette.TextMuted
	}
	return reflogIcon, style.Palette.TextMuted
}

// reflogEntryKind is the kind the filter puts an entry under, of Git's reflog
// or jj's operation log.
func reflogEntryKind(entry repository.Commit) string {
	if entry.OperationID() != "" {
		return jjOperationKind(entry.Subject)
	}
	return reflogOperation(entry.Subject)
}

// reflogEntrySearchText is what a search of an entry reads.
func reflogEntrySearchText(entry repository.Commit) string {
	if entry.OperationID() == "" {
		return reflogSearchText(entry.Subject)
	}
	return strings.Join([]string{entry.Subject, tr(jjOperationKind(entry.Subject)), jjOperationText(entry)}, "\x00")
}

// reflogEntryLook is how an entry shows in the list: its icon and colour, its
// line of text and the name of its kind.
type reflogEntryLook struct {
	icon         *ui.SVG
	tone         style.Color
	detail, kind string
	// commit says the text is a commit's subject.
	commit bool
}

func reflogLookOf(entry repository.Commit) reflogEntryLook {
	if entry.OperationID() != "" {
		kind := jjOperationKind(entry.Subject)
		icon, tone := jjOperationLook(kind)
		look := reflogEntryLook{icon: icon, tone: tone, detail: jjOperationText(entry), kind: tr(kind)}
		if entry.OperationRoot() {
			look.kind = ""
		}
		return look
	}
	operation, detail := reflogParts(entry.Subject)
	return reflogEntryLook{icon: reflogOperationIcon(operation), tone: reflogTone(operation), detail: detail,
		kind: reflogOperationLabel(entry.Subject, operation), commit: operation == "commit" || operation == "cherry-pick"}
}

// jjStep is the operation that Undo or Redo would act on.
type jjStep struct {
	// possible is false when jj would refuse for want of one.
	possible bool
	// entry is the operation, when the entries loaded so far hold it.
	entry repository.Commit
	known bool
}

// jjUndoStep tells what `jj undo` takes back when entries[at] is the latest
// operation: that one, or, after an undo, the one before those already undone.
func jjUndoStep(entries []repository.Commit, at int) jjStep {
	if at < 0 || at >= len(entries) {
		return jjStep{}
	}
	if id, ok := strings.CutPrefix(entries[at].Subject, jjUndoPrefix); ok {
		if at = jjOperationIndex(entries, at, id); at < 0 {
			return jjStep{possible: true}
		}
	}
	if entries[at].OperationRoot() {
		return jjStep{}
	}
	return jjStep{possible: true, entry: entries[at], known: true}
}

// jjRedoStep tells what `jj redo` brings back. There is nothing to redo unless
// the latest operation is an undo, or a redo that leads to one.
func jjRedoStep(entries []repository.Commit, at int) jjStep {
	if at < 0 || at >= len(entries) {
		return jjStep{}
	}
	if id, ok := strings.CutPrefix(entries[at].Subject, jjRedoPrefix); ok {
		if at = jjOperationIndex(entries, at, id); at < 0 {
			return jjStep{possible: true}
		}
	}
	if !strings.HasPrefix(entries[at].Subject, jjUndoPrefix) {
		return jjStep{}
	}
	// The operation an undo took back is what undoing meant just before it.
	step := jjUndoStep(entries, at+1)
	step.possible = true
	return step
}

func jjOperationIndex(entries []repository.Commit, from int, id string) int {
	id = strings.TrimSpace(id)
	for i := from + 1; i < len(entries); i++ {
		if string(entries[i].OperationID()) == id {
			return i
		}
	}
	return -1
}
