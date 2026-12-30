package app

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commandID is the stable identity shared by the palette, Cockpit and
// activity targets. Candidates deliberately never expose an execution closure.
type commandID string

type commandGroup uint8

const (
	commandGroupApplication commandGroup = iota
	commandGroupNavigation
	commandGroupRepository
	commandGroupChanges
	commandGroupHistory
	commandGroupBranches
	commandGroupRemotes
	commandGroupStash
	commandGroupTags
	commandGroupWorktrees
	commandGroupSubmodules
	commandGroupCustom
)

var commandGroupLabels = [...]string{
	"Application", "Navigation", "Repository", "Changes", "History and graph",
	"Branches", "Remotes", "Stash", "Tags", "Worktrees",
	"Submodules", "Custom commands",
}

func (g commandGroup) label() string {
	if int(g) >= len(commandGroupLabels) {
		return "Commands"
	}
	return commandGroupLabels[g]
}

type commandKind uint8

const (
	commandIconDefault commandKind = iota
	commandIconNavigation
	commandIconFetch
	commandIconPull
	commandIconPush
	commandIconRefresh
	commandIconTerminal
	commandIconLog
	commandIconSettings
	commandIconHelp
	commandIconCommit
	commandIconContinue
	commandIconActivity
	commandIconCustom
)

type commandContext struct {
	Shell *shell
	App   *app
}

type commandState struct {
	Visible        bool
	Enabled        bool
	DisabledReason string
	ContextScore   int
	// FixID names another command that removes the reason this one is
	// disabled; FixLabel says what it does. The palette offers it with Tab.
	FixID    commandID
	FixLabel string
}

type commandSpec struct {
	ID     commandID
	Label  string
	Detail string
	// CustomIndex, when above zero, is 1 plus the index of the custom command
	// the row stands for; the row then offers to edit it.
	CustomIndex int
	// Badges are short chips shown after the detail, such as the selection a
	// placeholder stands for.
	Badges   []commandBadge
	Keywords []string
	Group    commandGroup
	Chord    string
	Icon     commandKind
	// Glyph overrides Icon with a specific drawing.
	Glyph *ui.SVG
	// Section heads the command's group in the list of the terminals' palette.
	Section string
	// Prefix is the palette mode character ('@', '#', '/', '!') that reveals
	// this command. Zero means an ordinary command shown in the default mode
	// and after '>'.
	Prefix byte
	// KeepOpen leaves the palette open after the command is accepted.
	KeepOpen bool
	// NoFilter skips the text match: the rows already answer the query, as the
	// results of a Git search do.
	NoFilter bool
	// Format, when set, builds the shown label from a translatable template and
	// FormatArgs, so "Apply stash: %s" is translated as a whole. Label stays the
	// English result, which search also matches. TranslateArgs translates the
	// arguments too (workspace section names).
	Format        string
	FormatArgs    []string
	TranslateArgs bool
	// Actions are alternatives to Run, reached with Tab in the palette.
	Actions []commandAction
	Resolve func(commandContext) commandState
	Run     func(commandContext)
}

// commandAction is a secondary action of a command row, such as copying the
// hash of a commit row. Candidates expose only its label.
// commandBadge is a short chip on a palette row; Muted draws it quietly.
type commandBadge struct {
	Text  string
	Muted bool
}

func (spec commandSpec) resolve(ctx commandContext) commandState {
	if ctx.App != nil {
		// Hooks check a Git push or commit; a jj repository never runs them.
		if ctx.App.jjMode() && strings.HasPrefix(string(spec.ID), "hooks/") {
			return commandState{}
		}
		if !ctx.App.canFetchAndTag() && (spec.ID == commandOpenFetch || strings.HasPrefix(string(spec.ID), "remotes/fetch/") || strings.HasPrefix(string(spec.ID), "tags/")) {
			return commandState{}
		}
		switch spec.ID {
		case commandOpenPull, commandOpenPush, "branches/force-push-lease":
			if !ctx.App.canSyncCurrentBranch() {
				return commandState{}
			}
		case commandCommitStaged, commandContinue, commandOpenPerformance,
			"changes/absorb", "changes/rerere", "changes/apply-patch", "changes/apply-mailbox-patch", "changes/discard-all", "changes/discard-unstaged",
			"changes/stash-staged", "changes/stash-unstaged", "changes/stash-keep-staged",
			"changes/hunk-stage-stage-or-unstage", "changes/hunk-discard",
			"branches/backup", "branches/delete-stale", "branches/move-commits", "history/rebase-plan",
			"history/checkout-as-branch":
			if !ctx.App.canMutateGitWorkspace() {
				return commandState{}
			}
		}
	}
	return spec.Resolve(ctx)
}

type commandAction struct {
	Label string
	Run   func(commandContext)
	// KeepOpen leaves the palette open after this action, to show more.
	KeepOpen bool
}

type textRange struct {
	Start int
	End   int
}

type commandCandidate struct {
	Section        string
	ID             commandID
	Label          string
	Detail         string
	Badges         []commandBadge
	CustomIndex    int
	Group          commandGroup
	Chord          string
	Icon           commandKind
	Glyph          *ui.SVG
	Enabled        bool
	DisabledReason string
	MatchRanges    []textRange
	Pinned         bool
	// ActionLabels are the labels of the row's secondary actions.
	ActionLabels []string
	// FixID is a command offered, as the row's only Tab action, to remove the
	// reason a disabled row cannot run.
	FixID commandID

	matchRank   int
	uses        int
	contextRank int
	recentRank  int
	emptyRank   int
	// suggestRank is the place among the fixed suggestions.
	suggestRank int
}

// suggestedCommands are the empty palette's suggestions, in this order.
var suggestedCommands = []commandID{
	"history/search-line-history", "history/search-file-history", "history/search-code-changes", "files/find", "history/find-commits", "commands/run",
}

type commandInvokeStatus uint8

const (
	commandInvokeUnknown commandInvokeStatus = iota
	commandInvokeHidden
	commandInvokeDisabled
	commandInvokeAccepted
)

type commandInvokeResult struct {
	Status   commandInvokeStatus
	Reason   string
	KeepOpen bool
	Label    string
}

func (r commandInvokeResult) Accepted() bool { return r.Status == commandInvokeAccepted }

type commandCatalog struct {
	specs []commandSpec
}

func newCommandCatalog(specs []commandSpec) *commandCatalog {
	return &commandCatalog{specs: append([]commandSpec(nil), specs...)}
}

// validate command IDs independently of the UI. Duplicate IDs would make an
// invoke-time revalidation resolve a different action than the selected row.
func (c *commandCatalog) validate() error {
	seen := make(map[commandID]struct{}, len(c.specs))
	for _, spec := range c.specs {
		if strings.TrimSpace(string(spec.ID)) == "" {
			return &commandCatalogError{"empty command ID"}
		}
		if _, ok := seen[spec.ID]; ok {
			return &commandCatalogError{"duplicate command ID: " + string(spec.ID)}
		}
		seen[spec.ID] = struct{}{}
	}
	return nil
}

type commandCatalogError struct{ message string }

func (e *commandCatalogError) Error() string { return e.message }

type commandMatch struct {
	rank   int
	ranges []textRange
}

func commandTextMatch(spec commandSpec, label, query string) (commandMatch, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return commandMatch{}, true
	}
	localized := strings.ToLower(label)
	canonical := strings.ToLower(spec.Label)
	id := strings.ToLower(string(spec.ID))
	for _, candidate := range []struct {
		text  string
		label bool
	}{{localized, true}, {canonical, false}, {id, false}} {
		if candidate.text == query {
			match := commandMatch{rank: 0}
			if candidate.label {
				match.ranges = []textRange{{Start: 0, End: len(query)}}
			}
			return match, true
		}
	}
	for _, candidate := range []struct {
		text  string
		label bool
	}{{localized, true}, {canonical, false}, {id, false}} {
		if strings.HasPrefix(candidate.text, query) {
			match := commandMatch{rank: 1}
			if candidate.label {
				match.ranges = []textRange{{Start: 0, End: len(query)}}
			}
			return match, true
		}
	}
	for fieldIndex, field := range []string{localized, canonical} {
		for _, token := range strings.FieldsFunc(field, func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune("/:_-–—", r)
		}) {
			if !strings.HasPrefix(token, query) {
				continue
			}
			match := commandMatch{rank: 2}
			if fieldIndex == 0 {
				index := strings.Index(field, token)
				match.ranges = []textRange{{Start: index, End: index + len(query)}}
			}
			return match, true
		}
	}
	for _, keyword := range append(append([]string(nil), spec.Keywords...), spec.Chord) {
		if strings.Contains(strings.ToLower(keyword), query) {
			return commandMatch{rank: 3}, true
		}
	}
	if index := strings.Index(localized, query); index >= 0 {
		return commandMatch{rank: 4, ranges: []textRange{{Start: index, End: index + len(query)}}}, true
	}
	if index := strings.Index(canonical, query); index >= 0 {
		return commandMatch{rank: 4}, true
	}
	if ranges, ok := subsequenceRanges(localized, query); ok {
		return commandMatch{rank: 5, ranges: ranges}, true
	}
	if _, ok := subsequenceRanges(canonical, query); ok {
		return commandMatch{rank: 5}, true
	}
	// Several words need not be one phrase: "open stash page" finds Open Stash
	// when every word is somewhere in its label, id or keywords.
	if words := strings.Fields(query); len(words) > 1 {
		haystack := localized + " " + canonical + " " + id + " " + strings.ToLower(spec.Chord)
		for _, keyword := range spec.Keywords {
			haystack += " " + strings.ToLower(keyword)
		}
		all := true
		for _, word := range words {
			if !strings.Contains(haystack, word) {
				all = false
				break
			}
		}
		if all {
			return commandMatch{rank: 6}, true
		}
	}
	return commandMatch{}, false
}

func subsequenceRanges(text, query string) ([]textRange, bool) {
	if query == "" {
		return nil, true
	}
	var ranges []textRange
	remaining := query
	for index := 0; index < len(text) && remaining != ""; {
		// Search is ASCII case-folded by the callers for command labels. UTF-8
		// bytes that do not match are skipped as a complete rune.
		if text[index] == remaining[0] {
			start := index
			for index < len(text) && remaining != "" && text[index] == remaining[0] {
				index++
				remaining = remaining[1:]
			}
			ranges = append(ranges, textRange{Start: start, End: index})
			continue
		}
		_, size := utf8DecodeRuneInString(text[index:])
		index += size
	}
	return ranges, remaining == ""
}

// utf8DecodeRuneInString is a tiny seam that keeps match offsets in the
// original string without normalizing or reallocating its label.
func utf8DecodeRuneInString(value string) (rune, int) {
	for _, r := range value {
		return r, len(string(r))
	}
	return 0, 1
}

// commandQueryMode splits a leading palette mode character from the query:
// '>' commands only, ',' settings, '%' pull/merge requests, '@' branches, '#' commits, '/' files and '!' a shell
// command line. Everything else is the default mode.
func commandQueryMode(query string) (byte, string) {
	query = strings.TrimLeftFunc(query, unicode.IsSpace)
	if query == "" {
		return 0, ""
	}
	switch query[0] {
	case '>', '@', '#', '/', '!', '~', '^', '%', ',', '$':
		rest := query[1:]
		if query[0] != '!' {
			rest = strings.TrimSpace(rest)
		} else {
			rest = strings.TrimLeftFunc(rest, unicode.IsSpace)
		}
		return query[0], rest
	}
	return 0, strings.TrimSpace(query)
}

// Total counts the ordinary commands visible in the current context.
func (c *commandCatalog) Total(ctx commandContext) int {
	if c == nil {
		return 0
	}
	total := 0
	for _, spec := range c.specs {
		if spec.Prefix != 0 {
			continue
		}
		if spec.Resolve != nil && spec.resolve(ctx).Visible {
			total++
		}
	}
	return total
}

// Search resolves every candidate at read time. Resolve functions must only
// inspect published UI state; they never execute Git, disk or network work.
func (c *commandCatalog) Search(ctx commandContext, query string, recent []commandID) []commandCandidate {
	return c.SearchPinned(ctx, query, recent, nil)
}

// SearchPinned is Search with the user's pinned commands shown first in the
// empty-query list.
func (c *commandCatalog) SearchPinned(ctx commandContext, query string, recent, pinned []commandID) []commandCandidate {
	return c.SearchWith(ctx, query, commandSearchHints{Recent: recent, Pinned: pinned})
}

// commandSearchHints is what ordering learns from the user: recent and pinned
// commands, and how often each command has been run.
type commandSearchHints struct {
	Recent, Pinned []commandID
	Uses           map[commandID]int
	// Mode, when set, replaces the mode the query's first character picks and
	// takes the whole query as text; 'a' lists one commit's actions.
	Mode byte
}

// SearchWith is Search ordered with the user's own history.
func (c *commandCatalog) SearchWith(ctx commandContext, query string, hints commandSearchHints) []commandCandidate {
	if c == nil {
		return nil
	}
	recent, pinned := hints.Recent, hints.Pinned
	var mode byte
	if hints.Mode != 0 {
		mode, query = hints.Mode, strings.TrimSpace(query)
	} else {
		mode, query = commandQueryMode(query)
	}
	recentRanks := make(map[commandID]int, len(recent))
	for index, id := range recent {
		if _, ok := recentRanks[id]; !ok {
			recentRanks[id] = index
		}
	}
	pinnedSet := make(map[commandID]bool, len(pinned))
	for _, id := range pinned {
		pinnedSet[id] = true
	}
	plainMode := mode == 0 || mode == '>'
	candidates := make([]commandCandidate, 0, len(c.specs))
	for _, spec := range c.specs {
		if plainMode && spec.Prefix != 0 || !plainMode && spec.Prefix != mode {
			continue
		}
		state := commandState{}
		if spec.Resolve != nil {
			state = spec.resolve(ctx)
		}
		if !state.Visible {
			continue
		}
		label := tr(spec.Label)
		if spec.Format != "" {
			label = spec.formattedLabel()
		}
		if spec.Prefix == '!' {
			label = spec.Label
		}
		match, matched := commandMatch{}, true
		if spec.Prefix != '!' && !spec.NoFilter {
			match, matched = commandTextMatch(spec, label, query)
		}
		if !matched {
			continue
		}
		recentRank, isRecent := recentRanks[spec.ID]
		if !isRecent {
			recentRank = len(recent) + 1
		}
		emptyRank := 3
		if mode == 0 && query == "" {
			switch {
			case pinnedSet[spec.ID]:
				emptyRank = -1
			case slices.Contains(suggestedCommands, spec.ID):
				emptyRank = 0
			case isRecent:
				emptyRank = 1
			case spec.Group == commandGroupNavigation:
				emptyRank = 2
			default:
				continue
			}
		}
		suggestRank := 0
		if emptyRank == 0 {
			suggestRank = slices.Index(suggestedCommands, spec.ID)
		}
		actionLabels := commandActionLabels(spec.Actions)
		if !state.Enabled && state.FixID != "" {
			actionLabels = []string{tr(state.FixLabel)}
		}
		detail := spec.Detail
		if spec.Prefix == 0 {
			detail = tr(detail)
		}
		candidates = append(candidates, commandCandidate{
			Section: spec.Section, ID: spec.ID, Label: label, Detail: detail, Badges: spec.Badges, CustomIndex: spec.CustomIndex, Group: spec.Group,
			Chord: spec.Chord, Icon: spec.Icon, Glyph: spec.Glyph, Enabled: state.Enabled,
			DisabledReason: tr(state.DisabledReason), MatchRanges: match.ranges,
			Pinned:       pinnedSet[spec.ID],
			uses:         hints.Uses[spec.ID],
			ActionLabels: actionLabels,
			FixID:        state.FixID,
			matchRank:    match.rank, contextRank: state.ContextScore,
			recentRank: recentRank, emptyRank: emptyRank, suggestRank: suggestRank,
		})
	}
	// What cannot run now comes after what can, however well it matches; a
	// command with a step that fixes why it cannot run counts as one that can.
	unusable := func(c commandCandidate) int {
		// A pinned command leads the empty list because the user put it there.
		// The shell mode's hint is a line of help, not a command: it stays first.
		if c.Enabled || c.FixID != "" || c.emptyRank == -1 || c.ID == "commands/run-hint" {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(candidates, func(a, b commandCandidate) int {
		for _, comparison := range []int{
			unusable(a) - unusable(b),
			a.emptyRank - b.emptyRank,
			a.suggestRank - b.suggestRank,
			a.matchRank - b.matchRank,
			b.contextRank - a.contextRank,
			b.uses - a.uses,
			a.recentRank - b.recentRank,
			int(a.Group) - int(b.Group),
			strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label)),
			strings.Compare(string(a.ID), string(b.ID)),
		} {
			if comparison != 0 {
				return comparison
			}
		}
		return 0
	})
	limit := 0
	switch {
	case mode == 0 && query == "":
		limit = 40
	case !plainMode:
		limit = 100
	}
	if limit > 0 && len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates
}

// Invoke resolves the spec again immediately before running it. In particular,
// it never trusts a candidate created before a tab, selection or refresh change.
func (c *commandCatalog) Invoke(ctx commandContext, id commandID) commandInvokeResult {
	return c.InvokeAction(ctx, id, 0)
}

func commandActionLabels(actions []commandAction) []string {
	if len(actions) == 0 {
		return nil
	}
	labels := make([]string, len(actions))
	for index, action := range actions {
		labels[index] = tr(action.Label)
	}
	return labels
}

// InvokeAction runs a command's default action (0) or one of its secondary
// actions (1…), with the same invoke-time revalidation as Invoke.
func (c *commandCatalog) InvokeAction(ctx commandContext, id commandID, action int) commandInvokeResult {
	if c == nil {
		return commandInvokeResult{Status: commandInvokeUnknown, Reason: "Command is unavailable"}
	}
	for _, spec := range c.specs {
		if spec.ID != id {
			continue
		}
		state := commandState{}
		if spec.Resolve != nil {
			state = spec.resolve(ctx)
		}
		if !state.Visible {
			return commandInvokeResult{Status: commandInvokeHidden, Reason: "Command is not available in this context"}
		}
		if !state.Enabled || spec.Run == nil {
			reason := state.DisabledReason
			if reason == "" {
				reason = "Command is currently unavailable"
			}
			if action == 1 && state.FixID != "" && len(spec.Actions) == 0 {
				return c.InvokeAction(ctx, state.FixID, 0)
			}
			return commandInvokeResult{Status: commandInvokeDisabled, Reason: reason}
		}
		if current := ctx.App; current != nil {
			current.commandLog.RecordPalette(string(spec.ID), tr(spec.Label))
		} else if ctx.Shell != nil {
			if current := ctx.Shell.activeApp(); current != nil {
				current.commandLog.RecordPalette(string(spec.ID), tr(spec.Label))
			}
		}
		run, keepOpen := spec.Run, spec.KeepOpen
		label := tr(spec.Label)
		if spec.Format != "" {
			label = spec.formattedLabel()
		}
		if action > 0 && action <= len(spec.Actions) {
			run, keepOpen = spec.Actions[action-1].Run, spec.Actions[action-1].KeepOpen
			label = tr(spec.Actions[action-1].Label)
		} else if action > 0 {
			keepOpen = false
		}
		run(ctx)
		return commandInvokeResult{Status: commandInvokeAccepted, KeepOpen: keepOpen, Label: label}
	}
	return commandInvokeResult{Status: commandInvokeUnknown, Reason: "Command is unavailable"}
}

const (
	commandOpenSettings      commandID = "settings/open"
	commandOpenHelp          commandID = "keybindings/open"
	commandOpenFetch         commandID = "repository/fetch"
	commandOpenPull          commandID = "repository/pull"
	commandOpenPush          commandID = "repository/push"
	commandOpenRefresh       commandID = "repository/refresh"
	commandOpenTerminal      commandID = "terminal/toggle"
	commandOpenLog           commandID = "command-log/open"
	commandCommitStaged      commandID = "changes/commit-staged"
	commandContinue          commandID = "operation/continue"
	commandOpenRecovery      commandID = "recovery/open"
	commandOpenPerformance   commandID = "repository/performance"
	commandOpenHostingAccess commandID = "application/hosting-access"
	commandOpenCockpit       commandID = "workspace/overview"
	commandOpenChanges       commandID = "workspace/changes"
	commandNextUnreviewed    commandID = "git/Changes/Go to the next unreviewed file"
)

var (
	staticSpecsOnce sync.Once
	staticSpecs     []commandSpec
	staticCatalog   *commandCatalog
)

func staticCommandSpecs() []commandSpec {
	staticSpecsOnce.Do(func() {
		staticSpecs = buildStaticCommandSpecs()
		staticCatalog = newCommandCatalog(staticSpecs)
	})
	return staticSpecs
}

func buildStaticCommandSpecs() []commandSpec {
	specs := []commandSpec{
		{ID: "workbench/open", Label: "Open Workbench", Detail: "Find worktrees and branches across your repositories", Keywords: []string{"workbench", "worktree", "branch", "ticket", "repositories", "find"}, Group: commandGroupApplication, Icon: commandIconNavigation, Glyph: workbenchIcon, Resolve: shellState, Run: func(ctx commandContext) { ctx.Shell.request(ctx.Shell.showWorkbench) }},
		{ID: "terminals/open", Label: "Open Terminals", Detail: "See and manage the terminals of every repository", Keywords: []string{"terminal", "terminals", "shell", "console", "background", "manage"}, Group: commandGroupApplication, Icon: commandIconTerminal, Resolve: shellState, Run: func(ctx commandContext) { ctx.Shell.request(ctx.Shell.showTerminals) }},
		{ID: "tabs/new-home", Label: "Open a new Home tab", Detail: "Open the repository picker in a new tab", Keywords: []string{"picker", "home", "new tab"}, Group: commandGroupApplication, Chord: cmdShortcutChord() + "+T", Icon: commandIconNavigation, Glyph: initRepoIcon, Resolve: shellState, Run: func(ctx commandContext) { ctx.Shell.request(ctx.Shell.showHome) }},
		{ID: "tabs/close-active", Label: "Close the active tab", Group: commandGroupApplication, Chord: cmdShortcutChord() + "+W", Icon: commandIconNavigation, Glyph: closeIcon, Resolve: func(ctx commandContext) commandState {
			state := shellState(ctx)
			if ctx.Shell == nil || ctx.Shell.activeTab() == nil || !ctx.Shell.canClose(ctx.Shell.activeTab()) {
				state.Enabled = false
				state.DisabledReason = "The last Home tab cannot be closed"
			}
			return state
		}, Run: func(ctx commandContext) {
			ctx.Shell.request(func() {
				if tab := ctx.Shell.activeTab(); tab != nil {
					ctx.Shell.closeTab(tab)
				}
			})
		}},
		{ID: "tabs/cycle-next", Label: "Switch to the next tab", Group: commandGroupApplication, Chord: "Ctrl+Tab", Icon: commandIconNavigation, Glyph: chevronRightIcon, Resolve: shellState, Run: func(ctx commandContext) { ctx.Shell.request(func() { ctx.Shell.cycleTab(1) }) }},
		{ID: "tabs/cycle-previous", Label: "Switch to the previous tab", Group: commandGroupApplication, Chord: "Ctrl+Shift+Tab", Icon: commandIconNavigation, Glyph: backIcon, Resolve: shellState, Run: func(ctx commandContext) { ctx.Shell.request(func() { ctx.Shell.cycleTab(-1) }) }},
		{ID: commandOpenSettings, Label: "Open Settings", Detail: "Preferences, workspace sections and custom commands", Keywords: []string{"preferences", "settings"}, Group: commandGroupApplication, Chord: "Ctrl+,", Icon: commandIconSettings, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openSettings() }},
		{ID: commandID("help/whats-new"), Label: "What's new", Detail: "Recent features worth a try", Keywords: []string{"features", "release", "changelog", "update", "version"}, Group: commandGroupApplication, Glyph: sparkIcon, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openWhatsNew() }},
		{ID: commandID("help/command-line"), Label: "Show what the lazygitgo command can do", Keywords: []string{"cli", "command line", "terminal", "help", "agent", "script"}, Group: commandGroupApplication, Glyph: terminalIcon, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openCommandLine() }},
		{ID: commandID("help/documentation"), Label: "Open documentation", Keywords: []string{"docs", "guide", "help", "manual"}, Group: commandGroupApplication, Icon: commandIconHelp, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openDocs() }},
		{ID: commandOpenHelp, Label: "Open Keyboard Shortcuts", Keywords: []string{"help", "keys", "shortcut help"}, Group: commandGroupApplication, Chord: "F1", Icon: commandIconHelp, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openKeybindings() }},
		{ID: commandOpenFetch, Label: "Fetch from the remotes", Keywords: []string{"fetch", "download", "sync"}, Group: commandGroupRepository, Chord: "f", Icon: commandIconFetch, Resolve: fetchState, Run: func(ctx commandContext) { ctx.App.beginFetch() }},
		{ID: commandOpenPull, Label: "Pull from the upstream branch", Keywords: []string{"pull", "update", "integrate"}, Group: commandGroupRepository, Chord: "p", Icon: commandIconPull, Resolve: repositoryState, Run: func(ctx commandContext) { ctx.App.confirmPull() }},
		{ID: commandOpenPush, Label: "Push to the remote", Keywords: []string{"push", "publish", "upload"}, Group: commandGroupRepository, Chord: "Shift+P", Icon: commandIconPush, Resolve: repositoryState, Run: func(ctx commandContext) { ctx.App.confirmPush() }},
		{ID: commandOpenPerformance, Label: "Optimize repository performance", Keywords: []string{"performance", "speed", "fast", "fsmonitor", "untracked cache", "commit-graph", "maintenance", "large repository"}, Group: commandGroupRepository, Icon: commandIconSettings, Resolve: repositoryStateAllowBusy, Run: func(ctx commandContext) { ctx.App.openRepositoryPerformance() }},
		{ID: "repository/health", Label: healthLabel, Detail: "See what takes space, what is left behind and what exists only here", Keywords: []string{"health", "doctor", "check", "size", "space", "large files", "stale", "unpushed", "cleanup", "report"}, Group: commandGroupRepository, Glyph: checkCircleIcon, Resolve: repositoryStateAllowBusy, Run: func(ctx commandContext) { ctx.App.openHealth() }},
		{ID: "application/git-setup", Label: "Git setup", Detail: "Git, hosting, identity and SSH keys, here or on the workspace's machine", Keywords: []string{"install git", "path", "user.name", "user.email", "identity", "sign in", "login", "github", "ssh", "key", "fingerprint"}, Group: commandGroupApplication, Glyph: gitIcon, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openMachineGitReady(gitReadyGit) }},
		{ID: commandOpenHostingAccess, Label: "Git hosting and access tokens", Detail: "The token is kept in your system keychain, not in settings.", Keywords: []string{"pull request", "merge request", "github", "gitlab", "token", "host", "server", "connect", "pr", "mr", "remote", "web", "address", "url", "browser", "origin"}, Group: commandGroupApplication, Icon: commandIconSettings, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openHostingAccess() }},
		{ID: commandOpenRefresh, Label: "Refresh the repository", Keywords: []string{"reload", "refresh", "status"}, Group: commandGroupRepository, Chord: "F5", Icon: commandIconRefresh, Resolve: repositoryState, Run: func(ctx commandContext) { ctx.App.beginRefresh() }},
		{ID: commandID("repository/clean-fork"), Label: "Clean fork from an official repository", Detail: "Copy official code as one root commit; keep no official commits, branches or tags; remember the upstream source for later syncs", Keywords: []string{"fork", "clean fork", "upstream", "import", "official", "no history"}, Group: commandGroupRepository, Icon: commandIconPull, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openCleanForkForm() }},
		{ID: commandID("repository/sync-upstream"), Label: "Sync upstream code", Detail: "Merge only the latest official code into this branch as one ordinary commit, using the recorded upstream base", Keywords: []string{"sync", "upstream", "official", "fork", "merge code"}, Group: commandGroupRepository, Icon: commandIconPull, Resolve: repositoryState, Run: func(ctx commandContext) { ctx.App.confirmSyncUpstream() }},
		{ID: "terminal/goto", Label: "Go to a terminal or agent", Detail: "Search the terminals of every repository, and the agents in them", Keywords: []string{"terminal", "agent", "switch", "jump", "claude", "codex"},
			Group: commandGroupNavigation, Glyph: terminalIcon, KeepOpen: true, Resolve: shellState,
			Run: func(ctx commandContext) { ctx.Shell.openTerminalPicker() }},
		{ID: "terminal/commands", Label: "Terminal commands", Detail: "Tabs, panes and workspaces of the terminals, and where to go", Keywords: []string{"terminal", "palette", "split", "tab", "pane"},
			Group: commandGroupNavigation, Glyph: commandIcon, KeepOpen: true, Resolve: shellState,
			Run: func(ctx commandContext) { ctx.Shell.openTerminalPalette() }},
		{ID: commandOpenTerminal, Label: "Toggle Terminal", Keywords: []string{"terminal", "shell", "console"}, Group: commandGroupApplication, Chord: "Ctrl+`", Icon: commandIconTerminal, Resolve: readyAppState, Run: func(ctx commandContext) { ctx.App.toggleTerminalPanel() }},
		{ID: commandOpenLog, Label: "Open Command Log", Keywords: []string{"commands", "output", "errors", "git log"}, Group: commandGroupApplication, Chord: "Ctrl+L", Icon: commandIconLog, Resolve: repositoryStateAllowBusy, Run: func(ctx commandContext) { ctx.App.openCommandLog() }},
		{ID: "changes/rerere", Label: "Remember conflict resolutions", Detail: "Turn Git's memory of resolved conflicts on or off for this repository", Keywords: []string{"rerere", "conflict", "rebase", "merge"}, Group: commandGroupChanges, Glyph: importIcon, Resolve: repositoryState, Run: func(ctx commandContext) { ctx.App.openRememberResolutions() }},
		{ID: "changes/absorb", Label: "Absorb staged changes", Detail: "Put each staged change into the commit that last touched those lines, after a preview", Keywords: []string{"absorb", "fixup", "amend", "autosquash"}, Group: commandGroupChanges, Icon: commandIconCommit, Resolve: commitState, Run: func(ctx commandContext) { ctx.App.openAbsorb() }},
		{ID: "changes/split-commits", Label: commitSplitLabel, Detail: commitSplitDetail, Keywords: []string{"split", "group", "several commits", "smart commit", "organize"}, Group: commandGroupChanges, Glyph: splitBelowIcon, Resolve: commitSplitState, Run: func(ctx commandContext) { ctx.App.openCommitSplit() }},
		{ID: commandCommitStaged, Label: "Commit staged changes", Detail: "Write a commit message for the current staged changes", Keywords: []string{"commit", "save", "staged"}, Group: commandGroupChanges, Chord: "c", Icon: commandIconCommit, Resolve: commitState, Run: func(ctx commandContext) { ctx.App.openCommitForm(false) }},
		{ID: commandContinue, Label: "Continue the interrupted operation", Keywords: []string{"continue", "merge", "rebase", "cherry-pick"}, Group: commandGroupRepository, Icon: commandIconContinue, Resolve: continueState, Run: func(ctx commandContext) { ctx.App.confirmContinueOperation() }},
		{ID: commandOpenRecovery, Label: "Open Safety Journal", Keywords: []string{"recovery", "undo", "journal", "operations"}, Group: commandGroupRepository, Icon: commandIconActivity, Glyph: softResetIcon, Resolve: repositoryStateAllowBusy, Run: func(ctx commandContext) { ctx.App.openActivityRecovery() }},
		{ID: "recovery/create-checkpoint", Label: "Create checkpoint", Detail: "Save all current work without changing it", Keywords: []string{"checkpoint", "snapshot", "save", "backup", "recovery"}, Group: commandGroupRepository, Glyph: softResetIcon, Resolve: repositoryState, Run: func(ctx commandContext) { ctx.App.openCheckpointForm() }},
		{ID: "history/resume-code-changes", Label: "Resume code change search", Keywords: []string{"previous", "last", "results", "pickaxe", "history", "code"}, Group: commandGroupHistory, Glyph: searchIcon,
			Resolve: func(ctx commandContext) commandState {
				state := historyChangesCommandState(ctx)
				if ctx.App == nil {
					state.Visible = false
					return state
				}
				search := &ctx.App.historyChanges
				// Leaving for a result keeps the search; offer it first so the
				// results are one keystroke away instead of searched again.
				state.Visible = state.Visible && search.started
				if state.Visible {
					state.ContextScore = 20000
				}
				return state
			},
			Run: func(ctx commandContext) { ctx.App.openHistoryChanges(nil) }},
		{ID: "history/search-code-changes", Label: historyChangesLabel, Detail: "Find the commits that added, changed or removed a piece of code.", Keywords: []string{"git log", "pickaxe", "diff", "history", "code", "bisect", "regression", "introduced", "find commit"}, Group: commandGroupHistory, Glyph: searchIcon, Resolve: historyChangesCommandState, Run: func(ctx commandContext) { ctx.App.openHistoryChanges(nil) }},
		{ID: "editor/line-endings-lf", Label: "Convert line endings to LF", Detail: "Every line of the open file ends in LF, as on macOS and Linux", Keywords: []string{"line ending", "eol", "newline", "lf", "unix"}, Group: commandGroupNavigation, Glyph: editIcon,
			Resolve: lineEndingCommandState, Run: func(ctx commandContext) { ctx.App.convertCodeLineEndings(ctx.App.activeCodeDocument(), "\n") }},
		{ID: "editor/line-endings-crlf", Label: "Convert line endings to CRLF", Detail: "Every line of the open file ends in CRLF, as on Windows", Keywords: []string{"line ending", "eol", "newline", "crlf", "windows"}, Group: commandGroupNavigation, Glyph: editIcon,
			Resolve: lineEndingCommandState, Run: func(ctx commandContext) { ctx.App.convertCodeLineEndings(ctx.App.activeCodeDocument(), "\r\n") }},
		{ID: "bisect/start", Label: "Git Bisect", Detail: "Find the commit that introduced a bug: start from the checked-out commit and name a good one", Keywords: []string{"bisect", "regression", "bug", "good", "bad", "introduced", "find commit"}, Group: commandGroupHistory, Glyph: searchIcon,
			Resolve: bisectCommandState(false), Run: func(ctx commandContext) { ctx.App.openBisectStartFromHead() }},
		{ID: "bisect/good", Label: "Bisect: mark this commit good", Keywords: []string{"bisect", "good"}, Group: commandGroupHistory, Glyph: thumbUpIcon,
			Resolve: bisectCommandState(true), Run: func(ctx commandContext) { ctx.App.confirmBisectMark("good", "") }},
		{ID: "bisect/bad", Label: "Bisect: mark this commit bad", Keywords: []string{"bisect", "bad"}, Group: commandGroupHistory, Glyph: thumbDownIcon,
			Resolve: bisectCommandState(true), Run: func(ctx commandContext) { ctx.App.confirmBisectMark("bad", "") }},
		{ID: "bisect/skip", Label: "Bisect: skip this commit", Keywords: []string{"bisect", "skip"}, Group: commandGroupHistory, Glyph: skipIcon,
			Resolve: bisectCommandState(true), Run: func(ctx commandContext) { ctx.App.confirmBisectMark("skip", "") }},
		{ID: "bisect/reset", Label: "Bisect: stop and return to my checkout", Keywords: []string{"bisect", "reset", "stop", "end"}, Group: commandGroupHistory, Glyph: undoIcon,
			Resolve: bisectCommandState(true), Run: func(ctx commandContext) { ctx.App.confirmBisectReset() }},
		{ID: "history/search-line-history", Label: "Search line history", Detail: "Pick a file and lines, or paste path/to/file.go:12-30 here", Keywords: []string{"lines", "line history", "log -L", "blame", "history", "file", "range", "bisect", "regression", "introduced", "find commit"}, Group: commandGroupHistory, Glyph: historyIcon, Resolve: lineHistoryCommandState,
			Run: func(ctx commandContext) { ctx.App.openLineHistoryForm() }},
		{ID: "history/search-file-history", Label: "Search file history", Detail: "Find a file and open its history (type ^ in the palette)", Keywords: []string{"file history", "log", "blame", "history", "file"}, Group: commandGroupHistory, Glyph: historyIcon, KeepOpen: true, Resolve: repositoryStateAllowBusy,
			Run: func(ctx commandContext) {
				ctx.Shell.palette.query = "^"
				ctx.Shell.palette.selected = 0
				ctx.Shell.palette.actionIndex = 0
			}},
		{ID: "files/find", Label: "Find files", Detail: "Find a file of the repository and open it in the Editor.", Keywords: []string{"file", "open", "go to file", "quick open"}, Group: commandGroupNavigation, Glyph: fileCodeIcon, KeepOpen: true, Resolve: repositoryStateAllowBusy,
			Run: func(ctx commandContext) {
				ctx.Shell.palette.query = "/"
				ctx.Shell.palette.selected = 0
				ctx.Shell.palette.actionIndex = 0
			}},
		{ID: "history/find-commits", Label: "Find commits", Detail: "Find a commit by its message or hash (type # in the palette)", Keywords: []string{"commit", "hash", "message", "log", "search"}, Group: commandGroupHistory, Glyph: historyIcon, KeepOpen: true, Resolve: repositoryStateAllowBusy,
			Run: func(ctx commandContext) {
				ctx.Shell.palette.query = "#"
				ctx.Shell.palette.selected = 0
				ctx.Shell.palette.actionIndex = 0
			}},
		{ID: "branches/pr-open", Label: "Open pull request in browser", Detail: "Show the current branch's pull or merge request on the web", Keywords: []string{"pull request", "merge request", "pr", "mr", "github", "gitlab", "browser", "web"}, Group: commandGroupBranches, Icon: commandIconDefault, Glyph: externalLinkIcon, Resolve: pullRequestCommandState, Run: func(ctx commandContext) { ctx.App.confirmOpenPullRequest() }},
		{ID: "remotes/web-address", Label: "Set remote web address", Detail: "Tell pull requests and the browser where this repository lives on the web", Keywords: []string{"remote", "web", "url", "address", "origin", "browser", "pull request"}, Group: commandGroupRemotes, Icon: commandIconDefault, Glyph: externalLinkIcon, Resolve: remoteWebAddressCommandState, Run: func(ctx commandContext) {
			if remote, ok := ctx.App.webRemote(); ok {
				ctx.App.openEditRemoteWebURL(remote)
			}
		}},
	}
	specs = append(specs, commandSpec{ID: "activity/open", Label: "Open Activity Center", Detail: "Commands, Safety Journal, transfers and notices across open repositories", Keywords: []string{"activity", "history", "notifications", "log", "recent", "journal"}, Group: commandGroupApplication, Chord: cmdShortcutChord() + "+Shift+A", Glyph: historyIcon, Resolve: shellState, Run: func(ctx commandContext) { ctx.Shell.openActivityCenter() }})
	specs = append(specs, commandSpec{ID: "activity/contributors", Label: "Show contributors", Detail: "Who contributed to this repository, how much, and what they committed", Keywords: []string{"contributors", "authors", "people", "who", "committers", "team"}, Group: commandGroupApplication, Glyph: personIcon, Resolve: func(ctx commandContext) commandState {
		state := shellState(ctx)
		state.ContextScore = 0
		return state
	}, Run: func(ctx commandContext) { ctx.Shell.openActivityCenterView(activityViewContributors) }})
	specs = append(specs, commandSpec{ID: "app/install-terminal-command", Label: "Install the lazygitGo terminal command", Detail: "Link lazygitGo into /usr/local/bin so lazygitGo . opens a folder from a terminal", Keywords: []string{"cli", "command line", "terminal", "path", "shell command", "launcher"}, Group: commandGroupApplication, Glyph: terminalIcon, Resolve: func(ctx commandContext) commandState {
		if !cliCommandSupported() {
			return commandState{}
		}
		state := combineCommandState(shellState(ctx), appState(ctx))
		state.ContextScore = 0
		return state
	}, Run: func(ctx commandContext) { ctx.Shell.installCLICommandFromPalette(ctx.App) }})
	specs = append(specs, commandSpec{ID: "app/keyboard-regions", Label: "Show keyboard regions", Detail: "Outline the regions the arrow keys move between, and where each arrow leads from the focused one", Keywords: []string{"keyboard", "focus", "navigation", "arrows", "regions", "debug"}, Group: commandGroupApplication, Glyph: keyboardIcon, Resolve: func(ctx commandContext) commandState {
		state := appState(ctx)
		state.ContextScore = 0
		return state
	}, Run: func(ctx commandContext) {
		ctx.App.regionOverlay = !ctx.App.regionOverlay
		ctx.Shell.invalidate()
	}})
	specs = append(specs, commandSpec{ID: "commands/run", Label: "Run a shell command", Detail: "Run a one-off command in the repository root; type ! in the palette to run one directly", Keywords: []string{"execute", "shell", "terminal", "command line", "run"}, Group: commandGroupApplication, Chord: ":", Glyph: terminalIcon, Resolve: func(ctx commandContext) commandState {
		state := localCommandState(ctx)
		state.ContextScore = 0
		return state
	}, Run: func(ctx commandContext) { ctx.App.openCommandPrompt() }})
	specs = append(specs, commandSpec{ID: "commands/show-failure", Label: "Show the latest failed command", Detail: "Open the command log at the most recent failure", Keywords: []string{"error", "failed", "failure", "log"}, Group: commandGroupApplication, Glyph: conflictIcon, Resolve: failedCommandState, Run: func(ctx commandContext) { ctx.App.openCommandLog() }})
	specs = append(specs, commandSpec{ID: "commands/retry-failed", Label: "Retry the latest failed command", Keywords: []string{"again", "rerun", "failed", "retry"}, Group: commandGroupApplication, Glyph: refreshIcon, Resolve: func(ctx commandContext) commandState {
		state := failedCommandState(ctx)
		if state.Enabled {
			state = combineCommandState(state, localCommandState(ctx))
			if state.Enabled && ctx.App.customCommandRunning {
				state.Enabled = false
				state.DisabledReason = "A command is already running"
			}
		}
		return state
	}, Run: func(ctx commandContext) {
		if entry, ok := ctx.App.latestFailedUserCommand(); ok {
			ctx.App.startCustomCommand(entry.Command, commandTitle(entry.Command))
		}
	}})
	specs = append(specs,
		commandSpec{ID: "settings/diff-split", Label: "Toggle side-by-side diff", Keywords: []string{"diff", "split", "layout", "unified"}, Group: commandGroupApplication, Glyph: diffSplitIcon, Resolve: quietAppState, Run: func(ctx commandContext) {
			ctx.App.settings.DiffSplit = !ctx.App.settings.DiffSplit
			ctx.App.applySettingsChange()
		}},
		commandSpec{ID: "settings/diff-wrap", Label: "Toggle diff line wrapping", Keywords: []string{"diff", "wrap", "long lines"}, Group: commandGroupApplication, Glyph: diffWrapIcon, Resolve: quietAppState, Run: func(ctx commandContext) {
			ctx.App.settings.DiffWrap = !ctx.App.settings.DiffWrap
			ctx.App.applySettingsChange()
		}},
		commandSpec{ID: "settings/diff-whitespace", Label: "Toggle whitespace-only diff changes", Keywords: []string{"diff", "whitespace", "ignore"}, Group: commandGroupApplication, Glyph: diffWhitespaceIcon, Resolve: func(ctx commandContext) commandState {
			state := quietAppState(ctx)
			if state.Enabled && ctx.App.state != stateReady {
				state.Enabled = false
				state.DisabledReason = "Open a workspace first"
			}
			return state
		}, Run: func(ctx commandContext) { ctx.App.toggleDiffWhitespace() }},
	)
	specs = append(specs,
		commandSpec{ID: "settings/export", Label: "Export settings", Detail: "Save the settings to a file, without passwords and tokens", Keywords: []string{"settings", "backup", "move", "transfer", "json"}, Group: commandGroupApplication, Glyph: exportIcon, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openSettingsTransfer((*app).confirmExportSettings) }},
		commandSpec{ID: "settings/import", Label: "Import settings", Detail: "Choose a file, see what it changes and pick what to take over", Keywords: []string{"settings", "restore", "move", "transfer", "json"}, Group: commandGroupApplication, Glyph: importIcon, Resolve: appState, Run: func(ctx commandContext) { ctx.App.openSettingsTransfer((*app).importSettings) }},
	)
	specs = append(specs, commandSpec{ID: "commands/customize", Label: "Customize commands", Detail: "Add, edit or remove custom shell commands", Keywords: []string{"custom commands", "settings"}, Group: commandGroupApplication, Glyph: settingsIcon, Resolve: func(ctx commandContext) commandState {
		state := appState(ctx)
		state.ContextScore = 0
		return state
	}, Run: func(ctx commandContext) { ctx.App.openSettingsSection(settingsPageCommands) }})
	specs = append(specs, commandSpec{ID: "theme/customize", Label: "Customize theme", Detail: "Build your own theme with a color picker", Keywords: []string{"theme", "appearance", "color", "custom", "palette"}, Group: commandGroupApplication, Glyph: themeIcon, Resolve: func(ctx commandContext) commandState {
		state := appState(ctx)
		state.ContextScore = 0
		return state
	}, Run: func(ctx commandContext) { ctx.App.openThemeEditor(); ctx.Shell.invalidate() }})
	for _, name := range themeNames {
		name := name
		specs = append(specs, commandSpec{ID: commandID("theme/" + name), Label: "Switch theme: " + name, Format: "Switch theme: %s", FormatArgs: []string{name}, Keywords: []string{"theme", "appearance", "color", "dark", "light", name}, Group: commandGroupApplication, Glyph: themeIcon, Resolve: func(ctx commandContext) commandState {
			state := appState(ctx)
			state.ContextScore = 0
			if state.Enabled && ctx.App.settings.Theme == name {
				state.Enabled = false
				state.DisabledReason = "This theme is already active"
			}
			return state
		}, Run: func(ctx commandContext) {
			ctx.App.settings.Theme = name
			ctx.App.applySettingsChange()
			ctx.Shell.invalidate()
		}})
	}
	for section := 0; section < workspaceSectionCount; section++ {
		section := section
		id := commandID("workspace/" + workspaceSectionIDs[section])
		if id == commandOpenCockpit || id == commandOpenChanges || section == sectionJournal {
			// commandOpenRecovery opens the journal, also while its page is hidden. The constants above name these same destinations; only one spec is
			// allowed for each stable ID.
			continue
		}
		specs = append(specs, commandSpec{
			ID: id, Label: "Open " + workspaceSections[section], Format: "Open %s", FormatArgs: []string{workspaceSections[section]}, TranslateArgs: true, Keywords: sectionKeywords(section), Group: commandGroupNavigation, Icon: commandIconNavigation,
			Resolve: workspaceState(section), Run: func(ctx commandContext) { ctx.App.setWorkspaceTab(section) },
		})
	}
	for _, section := range []struct {
		id    commandID
		index int
	}{{commandOpenCockpit, sectionOverview}, {commandOpenChanges, sectionChanges}} {
		specs = append(specs, commandSpec{ID: section.id, Label: "Open " + workspaceSections[section.index], Format: "Open %s", FormatArgs: []string{workspaceSections[section.index]}, TranslateArgs: true, Keywords: []string{workspaceSectionIDs[section.index], workspaceSections[section.index], "section", "navigate"}, Group: commandGroupNavigation, Icon: commandIconNavigation, Glyph: workspaceSectionGlyph(section.index), Resolve: workspaceState(section.index), Run: func(ctx commandContext) { ctx.App.setWorkspaceTab(section.index) }})
	}
	seenKeyboardIDs := map[commandID]int{}
	for _, command := range keyboardCommands() {
		if command.label == "Fetch from the remotes" || command.label == "Pull from the upstream branch" || command.label == "Push to the remote" {
			continue
		}
		command := command
		id := commandID("git/" + command.group + "/" + command.label)
		seenKeyboardIDs[id]++
		if seenKeyboardIDs[id] > 1 {
			// A few legacy actions intentionally share a label but have distinct
			// chords (for example both Worktree open bindings). Preserve the
			// first stable ID and namespace later variants by their chord.
			id += commandID("/" + command.keys)
		}
		specs = append(specs, commandSpec{
			ID: id, Label: command.label,
			Group: commandGroupForKeyboard(command.group), Chord: keyboardChordLabel(command), Icon: commandIconDefault, Glyph: keyboardCommandGlyph(command),
			Keywords: []string{command.group, command.label},
			Resolve: func(ctx commandContext) commandState {
				if id == commandNextUnreviewed && ctx.App != nil && ctx.App.workspaceTab == sectionOverview {
					state := repositoryState(ctx)
					reviewed, total := ctx.App.reviewProgress()
					if state.Enabled && reviewed >= total {
						state.Enabled = false
						state.DisabledReason = "Every changed file has been reviewed"
					}
					return state
				}
				if ctx.App != nil && !ctx.App.allowsRepositoryShortcut(command) {
					return commandState{}
				}
				return keyboardState(ctx, command)
			},
			Run: func(ctx commandContext) {
				if id == commandNextUnreviewed && ctx.App.workspaceTab == sectionOverview {
					ctx.App.setWorkspaceTab(sectionChanges)
				}
				command.run(ctx.App)
			},
		})
	}
	specs = append(specs, workspaceExtraSpecs()...)
	specs = append(specs, moreCommandSpecs()...)
	specs = append(specs, recentCommandSpecs()...)
	specs = append(specs, requestCommandSpecs()...)
	specs = append(specs, openingCommandSpecs()...)
	specs = append(specs, hookAndFilterCommandSpecs()...)
	specs = append(specs, lfsCommandSpecs()...)
	return specs
}

func shellState(ctx commandContext) commandState {
	if ctx.Shell == nil {
		return commandState{Visible: true, DisabledReason: "The window is unavailable"}
	}
	return commandState{Visible: true, Enabled: true, ContextScore: 15}
}

func appState(ctx commandContext) commandState {
	if ctx.App == nil {
		return commandState{Visible: true, DisabledReason: "No workspace is active"}
	}
	return commandState{Visible: true, Enabled: true, ContextScore: 15}
}

func readyAppState(ctx commandContext) commandState {
	state := appState(ctx)
	if ctx.App == nil || ctx.App.state != stateReady {
		state.Enabled = false
		state.DisabledReason = "Open a workspace first"
		state.FixID, state.FixLabel = "tabs/new-home", "Open a new Home tab"
	}
	return state
}

func repositoryStateAllowBusy(ctx commandContext) commandState {
	state := readyAppState(ctx)
	if ctx.App != nil && ctx.App.state == stateReady && ctx.App.editorOnlyWorkspace() {
		state.Enabled = false
		state.DisabledReason = "This editor-only workspace has no Git repository"
	}
	if state.Enabled {
		state.ContextScore = 15
	}
	return state
}

// pullRequestCommandState hides the browser command in Branches, where its
// keyboard shortcut already supplies the same action.
func pullRequestCommandState(ctx commandContext) commandState {
	state := repositoryState(ctx)
	if ctx.App == nil || ctx.App.state != stateReady {
		return state
	}
	if !ctx.App.canSyncCurrentBranch() || currentKeyboardGroup(ctx.App) == "Branches" {
		state.Visible = false
		return state
	}
	if state.Enabled && ctx.App.hostingNotApplied() {
		state.Enabled = false
		state.DisabledReason = hostingNotAppliedMessage
		state.FixID, state.FixLabel = commandOpenHostingAccess, "Git setup"
	} else if state.Enabled && len(ctx.App.snapshot.Remotes) == 0 {
		state.Enabled = false
		state.DisabledReason = "This repository has no remote"
	} else if state.Enabled && ctx.App.snapshot.Branch == "" {
		state.Enabled = false
		state.DisabledReason = "No branch is checked out"
	}
	return state
}

func remoteWebAddressCommandState(ctx commandContext) commandState {
	state := repositoryStateAllowBusy(ctx)
	if ctx.App == nil || ctx.App.state != stateReady {
		return state
	}
	if state.Enabled {
		if _, ok := ctx.App.webRemote(); !ok {
			state.Enabled = false
			state.DisabledReason = "This repository has no remote"
		}
	}
	return state
}

func repositoryState(ctx commandContext) commandState {
	state := repositoryStateAllowBusy(ctx)
	if state.Enabled && ctx.App.actionBusy {
		state.Enabled = false
		state.DisabledReason = "Wait for the current repository action to finish"
	}
	if state.Enabled && ctx.App.session == nil {
		state.Enabled = false
		state.DisabledReason = "No repository session is available"
	}
	return state
}

func fetchState(ctx commandContext) commandState {
	state := repositoryState(ctx)
	if state.Enabled && len(ctx.App.snapshot.Remotes) == 0 {
		state.Enabled = false
		state.DisabledReason = "No remotes are configured"
	}
	return state
}

func commitState(ctx commandContext) commandState {
	state := repositoryState(ctx)
	state.Visible = true
	if state.Enabled && !hasStagedFiles(ctx.App.snapshot.Files) {
		state.Enabled = false
		state.DisabledReason = "No staged changes to commit"
		state.FixID, state.FixLabel = "git/Changes/Stage or unstage all changes", "Stage all changes"
	}
	return state
}

func continueState(ctx commandContext) commandState {
	state := repositoryState(ctx)
	state.Visible = true
	if ctx.App == nil || ctx.App.state != stateReady {
		return state
	}
	if state.Enabled && ctx.App.snapshot.Operation == "" {
		state.Enabled = false
		state.DisabledReason = "No merge, rebase or other interrupted operation is in progress"
	} else if state.Enabled && hasConflictedFiles(ctx.App.snapshot.Files) {
		state.Enabled = false
		state.DisabledReason = "Resolve all conflicts before continuing"
		state.FixID, state.FixLabel = commandOpenChanges, "Open Changes"
	} else if state.Enabled && !ctx.App.operationCan(repository.OperationActionContinue) {
		state.Enabled = false
		state.DisabledReason = "The current operation cannot be continued"
	} else if state.Enabled && ctx.App.location.IsRemote() {
		state.Enabled = false
		state.DisabledReason = "Continue checks are disabled for SSH workspaces"
	}
	return state
}

func workspaceState(section int) func(commandContext) commandState {
	return func(ctx commandContext) commandState {
		state := readyAppState(ctx)
		if ctx.App == nil || ctx.App.state != stateReady || section < 0 || section >= workspaceSectionCount || !ctx.App.sectionVisible(section) {
			state.Visible = false
			return state
		}
		state.Enabled = true
		if ctx.App.workspaceTab == section {
			state.ContextScore = 10000
		} else {
			state.ContextScore = 10
		}
		return state
	}
}

func commandGroupForKeyboard(group string) commandGroup {
	switch group {
	case "Changes":
		return commandGroupChanges
	case "History and graph", "Historical files":
		return commandGroupHistory
	case "Branches":
		return commandGroupBranches
	case "Remotes", "Remote branches":
		return commandGroupRemotes
	case "Stash":
		return commandGroupStash
	case "Tags":
		return commandGroupTags
	case "Worktrees":
		return commandGroupWorktrees
	case "Submodules":
		return commandGroupSubmodules
	default:
		return commandGroupRepository
	}
}

func currentKeyboardGroup(a *app) string {
	if a == nil {
		return ""
	}
	switch a.workspaceTab {
	case sectionChanges:
		return "Changes"
	case sectionHistory, sectionGraph, sectionCompare, sectionReflog:
		return "History and graph"
	case sectionBranches:
		return "Branches"
	case sectionStash:
		return "Stash"
	case sectionTags:
		return "Tags"
	case sectionWorktrees:
		return "Worktrees"
	case sectionSubmodules:
		return "Submodules"
	case sectionTerminal:
		return "Terminal"
	case sectionActions:
		return "GitHub Actions"
	case sectionReleases:
		return "GitHub Releases"
	default:
		return ""
	}
}

func keyboardState(ctx commandContext, command keyboardCommand) commandState {
	state := repositoryState(ctx)
	group := currentKeyboardGroup(ctx.App)
	// The Branches page holds the local branches and, under them, the remote
	// branches and their remotes, so all three groups belong to it.
	branchesPage := group == "Branches" &&
		(command.group == "Remotes" || command.group == "Remote branches")
	if command.group != "Everywhere" && command.group != group && !branchesPage {
		state.Visible = false
		return state
	}
	if state.Enabled && (command.label == "Write a commit message" || command.label == "Commit the staged changes" || command.label == "Amend the chosen commit with staged changes") && !hasStagedFiles(ctx.App.snapshot.Files) {
		state.Enabled = false
		state.DisabledReason = "No staged changes to commit"
	}
	if command.group == group || command.group == "Everywhere" {
		state.ContextScore = 10000
	}
	return state
}

func (s *shell) catalogFor(ctx commandContext) *commandCatalog {
	_ = staticCommandSpecs()
	actions := workflowActionSpecs(ctx)
	dynamic := s.dynamicCommandSpecs(ctx)
	if ctx.App == nil || (len(ctx.App.settings.CustomCommands) == 0 && len(actions) == 0 && len(dynamic) == 0) {
		return staticCatalog
	}
	base := append([]commandSpec(nil), staticSpecs...)
	base = append(base, actions...)
	base = append(base, dynamic...)
	used := make(map[commandID]bool, len(base)+len(ctx.App.settings.CustomCommands))
	for _, spec := range base {
		used[spec.ID] = true
	}
	if ctx.App != nil {
		group := currentKeyboardGroup(ctx.App)
		for customIndex, custom := range ctx.App.settings.CustomCommands {
			custom, customIndex := custom, customIndex
			id := commandID(customShortcutDefinition(custom).id)
			for suffix := 2; used[id]; suffix++ {
				id = commandID(fmt.Sprintf("%s/%d", customShortcutDefinition(custom).id, suffix))
			}
			used[id] = true
			base = append(base, commandSpec{
				ID: id, Label: customShortcutDefinition(custom).label,
				Detail: custom.Command, Keywords: []string{"custom", "shell", custom.Command}, Group: commandGroupCustom,
				Chord: customCommandDisplayKey(custom.Key), Icon: commandIconCustom, CustomIndex: customIndex + 1,
				Resolve: func(ctx commandContext) commandState {
					state := repositoryState(ctx)
					if state.Enabled && !customCommandInContext(custom, group) {
						state.Enabled = false
						state.DisabledReason = "This custom command is restricted to another workspace section"
					}
					if state.Enabled && ctx.App.location.IsRemote() {
						state.Enabled = false
						state.DisabledReason = "Custom shell commands are unavailable in SSH workspaces"
					}
					return state
				},
				Run: func(ctx commandContext) { ctx.App.runCustomCommandByMenu(custom) },
			})
		}
	}
	return newCommandCatalog(base)
}

// keyboardChordLabel shows a shifted letter as Shift+letter: lazygit's z and
// Z (undo and redo) otherwise differ only by letter case.
func keyboardChordLabel(command keyboardCommand) string {
	keys := command.keys
	if command.mods&ui.Shift != 0 && len(keys) == 1 && keys[0] >= 'A' && keys[0] <= 'Z' {
		return "Shift+" + keys
	}
	return keys
}

// localCommandState gates shell commands: they run on this computer, in a
// ready local repository.
func localCommandState(ctx commandContext) commandState {
	state := repositoryStateAllowBusy(ctx)
	if state.Enabled && ctx.App.location.IsRemote() {
		state.Enabled = false
		state.DisabledReason = "Custom shell commands are unavailable in SSH workspaces"
	}
	return state
}

func workspaceSectionGlyph(section int) *ui.SVG {
	switch workspaceSectionIDs[section] {
	case "terminal-page":
		return terminalIcon
	case "actions":
		return actionsIcon
	case "releases":
		return releasesIcon
	case "code":
		return editIcon
	case "changes":
		return stageIcon
	case "history":
		return historyIcon
	case "graph":
		return graphIcon
	case "branches":
		return branchesIcon
	case "remotes":
		return remotesIcon
	case "stash":
		return stashIcon
	case "tags":
		return tagsIcon
	case "worktrees":
		return worktreesIcon
	case "submodules":
		return submodulesIcon
	case "reflog":
		return reflogIcon
	case "compare":
		return compareIcon
	}
	return folderOpenIcon
}

// keyboardCommandGlyph gives the lazygit-derived commands the drawing of what
// they act on: undo and redo get their own, the rest follow their group.
func keyboardCommandGlyph(command keyboardCommand) *ui.SVG {
	switch {
	case strings.HasPrefix(command.label, "Undo"):
		return revertIcon
	case strings.HasPrefix(command.label, "Redo"):
		return refreshIcon
	}
	switch commandGroupForKeyboard(command.group) {
	case commandGroupChanges:
		return stageIcon
	case commandGroupHistory:
		return graphIcon
	case commandGroupBranches:
		return branchesIcon
	case commandGroupRemotes:
		return remotesIcon
	case commandGroupStash:
		return stashIcon
	case commandGroupTags:
		return tagsIcon
	case commandGroupWorktrees:
		return worktreesIcon
	case commandGroupSubmodules:
		return submodulesIcon
	}
	return nil
}

// latestFailedUserCommand finds the newest failed command the user ran.
func (a *app) latestFailedUserCommand() (repository.CommandEntry, bool) {
	if a == nil {
		return repository.CommandEntry{}, false
	}
	return a.commandLog.LatestFailedUserCommand()
}

// failedCommandState shows the failure commands only while a user command has
// failed in this workspace.
func failedCommandState(ctx commandContext) commandState {
	state := appState(ctx)
	state.ContextScore = 0
	if ctx.App == nil {
		return state
	}
	if _, ok := ctx.App.latestFailedUserCommand(); !ok {
		state.Visible = false
	}
	return state
}

func combineCommandState(a, b commandState) commandState {
	if !b.Enabled {
		a.Enabled = false
		a.DisabledReason = b.DisabledReason
	}
	return a
}

// quietAppState is appState for commands that should be found by searching but
// never crowd the empty-query suggestions.
func quietAppState(ctx commandContext) commandState {
	state := appState(ctx)
	state.ContextScore = 0
	return state
}

// formattedLabel is the label of a spec built from a translatable template.
func (spec commandSpec) formattedLabel() string {
	args := make([]any, len(spec.FormatArgs))
	for index, arg := range spec.FormatArgs {
		if spec.TranslateArgs {
			arg = tr(arg)
		}
		args[index] = arg
	}
	return fmt.Sprintf(tr(spec.Format), args...)
}

// sectionKeywords are the words that find a section's "Open …" command; the
// Pull Request page also answers to the full names and to the hosting vocabulary.
func sectionKeywords(section int) []string {
	words := []string{workspaceSectionIDs[section], workspaceSections[section], "section", "page", "tab", "navigate"}
	if section == sectionPullRequests {
		words = append(words, "pull request", "pull requests", "merge request", "merge requests", "pr", "mr", "github", "gitlab", "review")
	}
	if section == sectionActions {
		words = append(words, "github actions", "actions", "workflow", "workflows", "ci")
	}
	if section == sectionReleases {
		words = append(words, "github releases", "releases", "release", "assets", "download")
	}
	if section == sectionIssues {
		words = append(words, "issue", "bug", "ticket", "github", "gitlab")
	}
	return words
}

// bisectCommandState enables a bisect command while a bisect is running (when
// running is true) or while none is (when it is false).
func bisectCommandState(running bool) func(commandContext) commandState {
	return func(ctx commandContext) commandState {
		state := repositoryState(ctx)
		if !state.Enabled {
			return state
		}
		active := ctx.App.snapshot.Bisect != nil && ctx.App.snapshot.Bisect.Active
		switch {
		case running && !active:
			state.Enabled, state.DisabledReason = false, "No bisect is running. Start one with Git Bisect."
		case !running && active:
			state.Enabled, state.DisabledReason = false, "A bisect is already running."
		case !ctx.App.canMutateGitWorkspace():
			state.Enabled, state.DisabledReason = false, "This workspace cannot be changed."
		}
		return state
	}
}
