package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type cockpitUIState struct {
	scroll *ui.ScrollState
	// tileInRow says the card being built shares a row with another, so it takes
	// an equal share of the width; otherwise it fills the width of its column.
	tileInRow bool
	// tileGrow is the share of a row the card being built takes, 1 when unset.
	tileGrow float32
	// tileFit says a card stacked on its own is as high as its content, instead
	// of taking an equal share of the column's height.
	tileFit bool
	// tileMinHeight is the least height of a tile whose content does not give it.
	tileMinHeight float32
	// width is the Overview's measured width, so charts can size their bars to it.
	width float32
	// contributors is the history statistics the Overview's Contributors card
	// shows, read in the background when the Overview is entered.
	contributors cockpitContributors
	// insights are the heat map, language and branch health views.
	insights cockpitInsights
	// commitBranch is the branch the Commit history card shows.
	commitBranch cockpitCommitBranch
	// workPie shows the Working tree card as a pie chart instead of bars.
	workPie bool
	// collab is the branch the Collaboration card is about.
	collab cockpitCollab
	// summary is cockpitSummary as of summaryAt, so the cards that follow it
	// project it once for each change of state.
	summary   cockpitSummary
	summaryAt cockpitSummaryStamp
}

// cockpitSummaryStamp names one revision of one window.
type cockpitSummaryStamp struct {
	signal   *ui.Signal[int]
	revision int
}

// cockpitCollab is the Collaboration card's own branch: the one checked out
// until the user picks another, whatever the other cards show.
type cockpitCollab struct {
	branch string
	chosen bool
}

// contributorSummarySession is the optional capability behind the card;
// sessions without it leave the card out. An empty branch is every branch.
type contributorSummarySession interface {
	ContributorSummary(ctx context.Context, branch string) (repository.ContributorSummary, error)
}

// contributorSinceSession reads only the commits since a time, which keeps the
// Overview quick on a huge history; sessions without it read everything.
type contributorSinceSession interface {
	ContributorSummarySince(ctx context.Context, branch string, since int64) (repository.ContributorSummary, error)
}

// contributorBetweenSession reads the commits between two times, for one past
// year of a huge history.
type contributorBetweenSession interface {
	ContributorSummaryBetween(ctx context.Context, branch string, since, until int64) (repository.ContributorSummary, error)
}

// firstCommitSession tells when the history began.
type firstCommitSession interface {
	FirstCommitTime(ctx context.Context, branch string) (int64, error)
}

// contributorHistorySession reads a whole history, past the limit of the
// other reads, handing over the newest of it first.
type contributorHistorySession interface {
	ContributorHistory(ctx context.Context, branch string, publish func(repository.ContributorSummary)) (repository.ContributorSummary, error)
}

// readContributorSummary reads the history since a Unix time (0 for all of it),
// as narrowly as the session allows.
func readContributorSummary(ctx context.Context, session contributorSummarySession, branch string, since int64) (repository.ContributorSummary, error) {
	if narrow, ok := session.(contributorSinceSession); ok {
		return narrow.ContributorSummarySince(ctx, branch, since)
	}
	return session.ContributorSummary(ctx, branch)
}

// contributorReadSince is the Unix time the Overview's read of a period starts
// at: twice the period back, so the period before it can be compared. All time
// reads everything.
func contributorReadSince(period int, now time.Time) int64 {
	if period < 0 || period >= len(contributorRanges) || contributorRanges[period].days == 0 {
		return 0
	}
	return now.AddDate(0, 0, -2*contributorRanges[period].days).Unix()
}

// cockpitCurrentBranch is the checked-out branch the Overview's cards follow,
// "" while HEAD is detached. The first read of a repository names it before the
// branch list arrives; known is false while neither has.
func (a *app) cockpitCurrentBranch() (name string, known bool) {
	if len(a.snapshot.Branches) > 0 {
		return a.currentBranchName(), true
	}
	if a.snapshot.HeadBranch != nil {
		return a.snapshot.HeadBranch.Name, true
	}
	return "", false
}

// syncCockpitBranch makes the Overview follow the checked-out branch until the
// user picks another one in the branch menu.
func (a *app) syncCockpitBranch() {
	state := &a.cockpit.contributors
	if state.branchChosen {
		return
	}
	// While the checkout is unknown, an empty name would mean "every branch":
	// keep what was chosen.
	current, known := a.cockpitCurrentBranch()
	if !known {
		return
	}
	label := ""
	if current != "" {
		label = current + " (" + tr("current") + ")"
	}
	// Only another branch resets the read. The picker's text is just a label
	// the user may have edited, so a different label alone never does.
	if state.branch != current {
		state.branch = current
		state.loading, state.loaded = false, false
		state.token++
	}
	state.branchInput = label
}

type contributorCacheEntry struct {
	summary    repository.ContributorSummary
	generation uint64
	loadedAt   time.Time
}

type cockpitContributors struct {
	loading     bool
	loaded      bool
	unavailable bool
	err         string
	summary     repository.ContributorSummary
	// period is the chosen range and stats the history counted for it.
	period int
	stats  contributorRangeStats
	// branch is the branch whose history is counted, "" for every branch;
	// branchInput is the text of the branch picker.
	branch      string
	branchInput string
	// branchChosen is set once the user picks a branch; until then the Overview
	// follows the checked-out one. windowed says the read holds only the
	// recent part of the history.
	branchChosen bool
	windowed     bool
	// cache keeps each branch's read for a while, so going back to a branch is
	// instant.
	cache      map[string]contributorCacheEntry
	generation uint64
	loadedAt   time.Time
	token      uint64
	// reading is the cache key of the read in flight, and cancel stops it,
	// as when another read replaces it.
	reading string
	cancel  context.CancelFunc
}

// apply shows a summary and counts the chosen period of it.
func (a *app) applyContributorSummary(summary repository.ContributorSummary, generation uint64, at time.Time) {
	current := &a.cockpit.contributors
	current.err = ""
	current.summary, current.loaded = summary, true
	current.generation, current.loadedAt = generation, at
	a.recomputeContributorStats()
}

// cockpitContributorsMaxAge is how long a read of the history is reused when
// the Overview is entered again.
const cockpitContributorsMaxAge = 2 * time.Minute

// loadCockpitContributors counts the contributors of the chosen branch: from
// the cache when a recent read is held, otherwise from Git in the background.
func (a *app) loadCockpitContributors() {
	state := &a.cockpit.contributors
	if a.session == nil {
		return
	}
	a.syncCockpitBranch()
	// A read of another period or branch gives way: all of a long history can
	// take a while.
	if state.loading && state.reading == contributorCacheKey(state.branch, state.period) {
		return
	}
	session, ok := a.session.(contributorSummarySession)
	if !ok {
		state.unavailable = true
		return
	}
	state.unavailable = false
	branch := state.branch
	now := time.Now()
	since := contributorReadSince(state.period, now)
	key := contributorCacheKey(branch, state.period)
	state.windowed = since > 0
	if entry, ok := state.cache[key]; ok && entry.generation == a.generation && time.Since(entry.loadedAt) < cockpitContributorsMaxAge {
		if !state.loaded || state.summary.TotalCommits != entry.summary.TotalCommits || state.generation != entry.generation {
			state.summary, state.loaded, state.generation, state.loadedAt = entry.summary, true, entry.generation, entry.loadedAt
		}
		state.err = ""
		if state.loading {
			state.loading = false
			state.token++
			state.cancel()
		}
		a.recomputeContributorStats()
		return
	}
	state.loading, state.loaded = true, false
	state.reading = key
	state.token++
	token := state.token
	generation := a.generation
	if state.cancel != nil {
		state.cancel()
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel
	whole, streams := a.session.(contributorHistorySession)
	streams = streams && since == 0
	// An older read of the whole history shows while it is read again, which
	// takes a while where it is long.
	old, held := state.cache[key]
	if held = held && streams && old.generation == a.generation; held {
		a.applyContributorSummary(old.summary, generation, old.loadedAt)
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var summary repository.ContributorSummary
		var err error
		if streams {
			summary, err = whole.ContributorHistory(ctx, branch, func(newest repository.ContributorSummary) {
				a.update(func() {
					if generation == a.generation && a.cockpit.contributors.token == token && !held {
						a.applyContributorSummary(newest, generation, time.Now())
					}
				})
			})
		} else {
			summary, err = readContributorSummary(ctx, session, branch, since)
		}
		a.update(func() {
			current := &a.cockpit.contributors
			if generation != a.generation || current.token != token {
				return
			}
			current.loading = false
			if err != nil {
				current.err = safeError(err)
				return
			}
			if current.cache == nil {
				current.cache = map[string]contributorCacheEntry{}
			}
			now := time.Now()
			current.cache[key] = contributorCacheEntry{summary: summary, generation: generation, loadedAt: now}
			a.applyContributorSummary(summary, generation, now)
		})
	}()
}

// selectContributorBranch counts another branch's history ("" is every
// branch). A read of the previous branch still in flight is dropped.
func (a *app) selectContributorBranch(branch, label string) {
	state := &a.cockpit.contributors
	if state.branch == branch && state.branchInput == label {
		return
	}
	state.branch, state.branchInput = branch, label
	state.branchChosen = true
	state.loading = false
	state.token++
	state.loaded = false
	a.loadCockpitContributors()
}

// contributorBranchChoices are the branches the picker offers: every branch,
// the current one, then the other local branches and the remote ones.
func (a *app) contributorBranchChoices() []contributorBranchChoice {
	choices := []contributorBranchChoice{{label: tr("All branches")}}
	current := a.currentBranchName()
	if current != "" {
		choices = append(choices, contributorBranchChoice{branch: current, label: current + " (" + tr("current") + ")"})
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Name == current {
			continue
		}
		choices = append(choices, contributorBranchChoice{branch: branch.Name, label: branchDisplay(branch)})
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			name := remote.Name + "/" + branch.Name
			choices = append(choices, contributorBranchChoice{branch: name, label: name})
		}
	}
	return choices
}

// branchPickerText is what a branch menu shows for the branch it holds, in the
// language the window has now: the label it was stored with is of the language
// of the time, which a change of language would leave behind. stored empty is
// a menu that shows its placeholder.
func (a *app) branchPickerText(branch, stored string) string {
	if stored == "" {
		return ""
	}
	for _, choice := range a.contributorBranchChoices() {
		if choice.branch == branch {
			return choice.label
		}
	}
	return stored
}

func flatGap(flat bool) float32 {
	if flat {
		return 2
	}
	return 6
}

func flatIcon(flat bool) float32 {
	if flat {
		return 15
	}
	return 13
}

type contributorBranchChoice struct {
	branch string
	label  string
}

const contributorBranchChoiceLimit = 60

// contributorBranchPickerWidth sizes the branch input to the branch name it
// holds, within bounds, so a long name is readable.
func contributorBranchPickerWidth(theme *ui.Theme, text string) float32 {
	width := float32(len([]rune(text)))*theme.FontSize*0.58 + 40
	return min(max(width, 150), 420)
}

// contributorBranchPicker is the searchable branch menu of the contributor
// views. A repository with hundreds of branches shows the first matches and
// says how many more there are.
func (a *app) contributorBranchPicker(width float32) {
	a.branchPicker(width, false)
}

// cockpitBranchPicker is the Contributors card's branch menu in the quiet
// header style.
func (a *app) cockpitBranchPicker() {
	a.cockpitFlatPicker(branchPickerSpec{
		shown: func() string {
			return a.branchPickerText(a.cockpit.contributors.branch, a.cockpit.contributors.branchInput)
		},
		label: tr("Branch for contributors"), placeholder: tr("All branches"),
		choices: a.contributorBranchChoices, choose: a.selectContributorBranch,
	})
}

// branchPickerSpec describes one branch menu: what it shows, the branches it
// offers and what choosing one does. Each card has its own, so choosing in one
// never moves another.
type branchPickerSpec struct {
	// width is the input's; 0 sizes it to the name shown. height, when set,
	// makes it as tall as a text field beside it, with that field's corners.
	width       float32
	height      float32
	shown       func() string
	flat        bool
	label       string
	placeholder string
	choices     func() []contributorBranchChoice
	// text is what the input reads after a choice; nil takes the choice's
	// label, with none for every branch.
	text   func(choice contributorBranchChoice) string
	choose func(branch, label string)
	// haystack is what typing is matched against, in place of the label; render
	// draws a row in place of the label's text; limit caps the rows shown; typed
	// hears what is typed, as for a name that is no choice yet.
	haystack func(choice contributorBranchChoice) string
	render   func(choice contributorBranchChoice)
	limit    int
	typed    func(text string)
	// icon is drawn before the input, in place of the branch mark.
	icon *ui.SVG
	// popupWidth, when set, is the list's width rather than the input's. With a
	// limit the list shows that many rows more each time it is scrolled to its end.
	popupWidth float32
	// fill makes the picker take the row's free width, shared with other fillers.
	fill bool
}

// branchPicker is the contributor views' picker, over the shared contributor
// branch.
func (a *app) branchPicker(width float32, flat bool) {
	a.branchPickerWith(branchPickerSpec{
		width: width, shown: func() string {
			return a.branchPickerText(a.cockpit.contributors.branch, a.cockpit.contributors.branchInput)
		}, flat: flat,
		label: tr("Branch for contributors"), placeholder: tr("All branches"),
		choices: a.contributorBranchChoices, choose: a.selectContributorBranch,
	})
}

// cockpitFlatPicker is a card header's quiet branch menu: the icon and the
// name, sized to the name, with the filtered menu opening below.
func (a *app) cockpitFlatPicker(spec branchPickerSpec) {
	spec.width, spec.flat = 0, true
	a.branchPickerWith(spec)
}

// branchPickerWith draws the branch menu. Its input reads spec.shown, except
// while the user types a filter in it. flat drops the pill for the card-header
// style.
func (a *app) branchPickerWith(spec branchPickerSpec) {
	text := ui.NewSignal(spec.shown())
	outer := ui.Row().Style(s.Align(s.Center), s.Gap(flatGap(spec.flat)), s.NoShrink(true))
	if spec.fill {
		outer.Style(s.Grow(1), s.MinWidth(0), s.NoShrink(false))
	}
	outer.Children(func() {
		mark := branchIcon
		if spec.icon != nil {
			mark = spec.icon
		}
		ui.Icon(mark).Style(s.FontSize(flatIcon(spec.flat)), s.TextColor(s.Palette.TextMuted))
		combo := ui.ComboboxBase(text)
		input := combo.Input.Element
		input.Label(spec.label)
		combo.Input.Placeholder(spec.placeholder)
		if spec.flat {
			input.Style(s.Padding(4, 6), s.Background(s.RGBA(0, 0, 0, 0)), s.BorderWidth(0), cockpitRadius(0),
				smallText(1), s.TextColor(s.Palette.TextMuted), restyled(func(theme *ui.Theme) s.Attr {
					shown := spec.shown()
					if shown == "" {
						shown = spec.placeholder
					}
					return s.Width(min(max(float32(len([]rune(shown)))*theme.FontSize*0.5+22, 64), 320))
				}))
		} else {
			width := s.Width(spec.width)
			if spec.fill {
				width = s.Grow(1)
			}
			input.Style(width, s.MinWidth(0), s.Padding(3, 10), s.Background(s.Palette.Surface), s.BorderWidth(1),
				s.BorderColor(s.Palette.Border), cornerRadius(999))
			if spec.height > 0 {
				input.Style(s.Height(spec.height), s.MinHeight(spec.height), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
			}
		}
		recordedField(input)
		// The input follows what it names, unless the user is typing in it.
		type picked struct {
			shown   string
			focused bool
		}
		if spec.typed != nil {
			ui.Watch(func() string { return text.Get() }, func(now, _ string) {
				if input.Focused() {
					spec.typed(now)
				}
			})
		}
		ui.Watch(func() picked { trackUI(); return picked{spec.shown(), input.Focused()} }, func(now, _ picked) {
			if !now.focused && text.Peek() != now.shown {
				text.Set(now.shown)
			}
		})
		more := ui.NewSignal(0)
		scroll := ui.NewScrollState()
		combo.Popup(func(panel ui.Element) {
			panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(0))
			if spec.popupWidth > 0 {
				panel.Style(s.Width(spec.popupWidth))
			}
			theme := ui.Untrack(ui.Current().Theme)
			if spec.limit > 0 {
				// Typing starts the list over; its end brings the next rows.
				ui.Watch(func() string { return combo.Filter() }, func(string, string) { more.Set(0); scroll.ScrollTo(0, 0) })
				ui.Watch(func() bool { return scroll.MaxY() > 0 && scroll.Y() >= scroll.MaxY()-160 }, func(atEnd, _ bool) {
					if atEnd {
						more.Set(more.Peek() + spec.limit)
					}
				})
			}
			ui.ScrollView().TrackScroll(scroll).Style(s.MaxHeight(theme.Space(70))).Children(func() {
				type shown struct {
					filter string
					more   int
				}
				ui.DynamicOn(live(func() shown { return shown{combo.Filter(), more.Get()} }), func(now shown) {
					extended := spec
					if spec.limit > 0 {
						extended.limit = spec.limit + now.more
					}
					a.branchPickerOptions(combo, extended, now.filter)
				})
				combo.Empty(func() {
					ui.Row().Style(s.Padding(7, 10)).Children(func() {
						ui.Text(tr("No branches match")).Style(s.TextColor(s.Palette.TextMuted))
					})
				})
			})
		})
	})
}

// branchPickerOptions are the branches matching filter, the first of them when
// there are many.
func (a *app) branchPickerOptions(combo *ui.ComboboxParts, spec branchPickerSpec, filter string) {
	needle := strings.ToLower(strings.TrimSpace(filter))
	var matches []contributorBranchChoice
	for _, choice := range spec.choices() {
		hay := choice.label
		if spec.haystack != nil {
			hay = spec.haystack(choice)
		}
		if needle == "" || strings.Contains(strings.ToLower(hay), needle) {
			matches = append(matches, choice)
		}
	}
	limit := contributorBranchChoiceLimit
	if spec.limit > 0 {
		limit = spec.limit
	}
	shown := matches[:min(len(matches), limit)]
	for _, choice := range shown {
		label := choice.label
		if choice.branch == "" {
			label = ""
		}
		value := label
		if spec.text != nil {
			value = spec.text(choice)
		}
		item := combo.Item(value).Style(s.Padding(7, 10), s.Checked(s.Background(s.Palette.SurfaceHover)))
		if spec.render != nil {
			item.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
		}
		item.OnClick(handler(func() { spec.choose(choice.branch, label) }))
		item.Children(func() {
			if spec.render != nil {
				spec.render(choice)
				return
			}
			ui.Text(choice.label).Style(s.SingleLine(true)).Tooltip(choice.label)
		})
	}
	if more := len(matches) - len(shown); more > 0 {
		ui.Row().Style(s.Padding(7, 10)).Children(func() {
			ui.Text(trf("%d more — type to narrow the list", more)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	}
}

// cockpitRecentRows is how many activities the Overview lists.
const cockpitRecentRows = 5

func (a *app) cockpitInput() cockpitInput {
	reviewed, reviewTotal := a.reviewProgress()
	input := cockpitInput{
		Snapshot: a.snapshot, DetailsLoading: a.repositoryDetailsLoading,
		Crash: a.crash, ActionError: a.actionError, CommandFailure: a.actionError,
		Reviewed: reviewed, ReviewTotal: reviewTotal, ReviewLoading: a.review.loading,
		Remote:   a.location.IsRemote(),
		Indexing: a.code.filesLoading || a.code.searchRunning,
	}
	input.DirtyEditors = len(a.dirtyCodePaths())
	if a.fileEditState != nil && a.fileEditState.Buffer != nil && a.fileEditState.Buffer.Modified() {
		input.DirtyEditors++
	}
	if a.conflictView != nil && a.conflictView.Buffer != nil && a.conflictView.Buffer.Modified() {
		input.DirtyEditors++
	}
	input.LSPBusy = a.lsp.goStarting
	for _, server := range a.lsp.additional {
		if server != nil && (server.starting || server.analyzing) {
			input.LSPBusy = true
			break
		}
	}
	if activity, ok := a.activityInput(); ok {
		input.Transfers = activity.Transfers
		input.Recent = (activityFeed{}).Project(activityInputs{Apps: []activityAppInput{activity}}, activityQuery{Limit: cockpitRecentRows})
	}
	return input
}

func (a *app) cockpitSummary() cockpitSummary {
	return buildCockpitSummary(a.cockpitInput())
}

func (s *shell) commandStateFor(id commandID) commandState {
	ctx := s.commandContext()
	for _, spec := range s.catalogFor(ctx).specs {
		if spec.ID != id {
			continue
		}
		state := commandState{Visible: true, Enabled: true}
		if spec.Resolve != nil {
			state = spec.Resolve(ctx)
		}
		state.DisabledReason = tr(state.DisabledReason)
		return state
	}
	return commandState{DisabledReason: tr("Command is unavailable")}
}

func (a *app) runCockpitCommand(id commandID) {
	if a.invokeCommand == nil {
		return
	}
	if result := a.invokeCommand(id); !result.Accepted() && result.Reason != "" {
		a.notify("warning", "Command unavailable", result.Reason)
	}
}

func cockpitCommandIcon(id commandID) *ui.SVG {
	switch id {
	case commandOpenFetch:
		return fetchIcon
	case commandOpenPull:
		return pullIcon
	case commandOpenPush:
		return pushIcon
	case commandOpenRefresh:
		return refreshIcon
	case commandOpenLog:
		return logIcon
	case commandCommitStaged:
		return commitIcon
	case commandContinue:
		return continueIcon
	case commandOpenRecovery:
		return historyIcon
	case commandOpenChanges, commandOpenCockpit:
		return folderIcon
	default:
		return openRepoIcon
	}
}

// cockpitCommandButton resolves availability after every change and invokes by
// stable ID, so cards and the palette share both reasons and execution.
func (a *app) cockpitCommandButton(id commandID, label string, primary bool) {
	resolve := func() commandState {
		if a.resolveCommand != nil {
			return a.resolveCommand(id)
		}
		return commandState{Visible: true, Enabled: true}
	}
	tooltip := func() string {
		if reason := resolve().DisabledReason; reason != "" {
			return tr(label) + " · " + reason
		}
		return tr(label)
	}
	ui.Show(liveBool(func() bool { return resolve().Visible }), func() {
		// A disabled button takes no pointer: the row keeps its tooltip.
		ui.Row().Style(s.NoShrink(true)).Tooltip(live(tooltip)).Children(func() {
			var button ui.Element
			if primary {
				button = navPrimaryButton("")
			} else {
				button = navButton("")
			}
			// A compact icon: the name is in the tooltip and the accessible label.
			button = compactIconButton(button).Label(tr(label)).Tooltip(live(tooltip)).
				Disabled(liveBool(func() bool { return !resolve().Enabled }))
			button.OnClick(handler(func() {
				if resolve().Enabled {
					a.runCockpitCommand(id)
				}
			}))
			button.Children(func() {
				ui.Icon(cockpitCommandIcon(id)).Style(s.FontSize(14))
			})
		})
	})
}

func cockpitSeverityLabel(severity attentionSeverity) string {
	switch severity {
	case attentionSeverityError:
		return tr("Error")
	case attentionSeverityWarning:
		return tr("Attention")
	case attentionSeveritySuccess:
		return tr("Ready")
	default:
		return tr("Info")
	}
}

func cockpitSeverityColor(theme *ui.Theme, severity attentionSeverity) s.Color {
	switch severity {
	case attentionSeverityError:
		return theme.Danger
	case attentionSeverityWarning:
		return theme.Warning
	case attentionSeveritySuccess:
		return theme.Success
	}
	return theme.Accent
}

func cockpitSeverityGlyph(severity attentionSeverity) *ui.SVG {
	switch severity {
	case attentionSeverityError, attentionSeverityWarning:
		return conflictIcon
	case attentionSeveritySuccess:
		return commandSuccessIcon
	}
	return infoIcon
}

// cockpitRadius rounds by the theme's corner plus add.
func cockpitRadius(add float32) s.Attr {
	return themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + add)) })
}

// cockpitChip is a small rounded label: a status the eye can read in passing.
func cockpitChip(text string, color s.Color, icon *ui.SVG) {
	cockpitChipTip(text, "", color, icon)
}

// cockpitReadingChip is a chip that says the history is still being read.
func cockpitReadingChip(text string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 9), cornerRadius(999), s.NoShrink(true),
		s.Background(s.Palette.TextMuted.Alpha(0.14))).Label(text).Children(func() {
		ui.Spinner().Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
		ui.Text(text).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// cockpitChipTip is a chip that explains itself on hover when tip is not empty.
func cockpitChipTip(text, tip string, color s.Color, icon *ui.SVG) {
	chip := ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 9), cornerRadius(999), s.NoShrink(true),
		s.Background(color.Alpha(0.14)))
	if tip != "" {
		chip.Tooltip(tip)
	}
	chip.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.FontSize(12), s.TextColor(color))
		}
		ui.Text(text).Style(smallText(1), s.TextColor(color), s.SingleLine(true))
	})
}

// cockpitChipButton is a chip that can be pressed.
func cockpitChipButton(text string, color s.Color, run func()) {
	chip := navButtonBase().Label(text).OnClick(handler(run))
	chip.Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 9), cornerRadius(999), s.NoShrink(true),
		s.Background(color.Alpha(0.14)), s.Hover(s.Background(color.Alpha(0.24))))
	chip.Children(func() {
		ui.Text(text).Style(smallText(1), s.TextColor(color), s.SingleLine(true))
	})
}

// cockpitPageKey is what decides how the Overview's cards are arranged.
type cockpitPageKey struct {
	// wide puts cards in pairs; wider adds the languages beside the activity.
	wide, wider          bool
	contributors, health bool
	heatmap, languages   bool
}

func (a *app) cockpitPageKey(width float32) cockpitPageKey {
	return cockpitPageKey{
		wide: width >= 760, wider: width >= 1100,
		contributors: !a.cockpit.contributors.unavailable, health: !a.cockpit.insights.healthUnavailable,
		heatmap: a.cockpitHeatmapVisible(), languages: !a.cockpit.insights.langUnavailable,
	}
}

// cockpitFadeHeight is how far down from the top the scrolled-away cards fade.
const (
	cockpitFadeHeight float32 = 24
	cockpitFadeStart  float32 = 40
)

func (a *app) cockpitView() {
	if a.editorOnlyWorkspace() {
		return
	}
	a.attachUI()
	// The scroll view ends a card gap above the window's edge, so a card cut by
	// it shows the gap too, and not only once the page is scrolled to its end.
	root := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0),
		s.Dynamic(func() s.Attr { return s.Padding(0, 0, cardGap(), 0) }))
	size := root.Size()
	root.Children(func() {
		a.cockpitHeatDayModal()
		a.languageFilesModal()
		scroll := ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).TrackScroll(lazyScroll(&a.cockpit.scroll)).
			Focusable().Label(tr("Overview"))
		viewport := scroll.Size()
		// Cards scrolled off the top fade into the backdrop, to say the page
		// still goes up.
		scroll.DrawOver(safeDraw(func(p *ui.Painter, r ui.Rect) {
			state := lazyScroll(&a.cockpit.scroll)
			// Nothing near the top: the fade starts once the page has moved
			// cockpitFadeStart, and takes as far again to reach full strength.
			if offset := state.Y() - cockpitFadeStart; offset > 0 {
				backdrop := islandBackdrop(p.Theme())
				strength := min(offset/cockpitFadeHeight, 1)
				p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: cockpitFadeHeight},
					ui.LinearGradient{From: backdrop.Alpha(0.4 * strength), To: backdrop.Alpha(0), Angle: 180}, 0)
			}
		}))
		width := func() float32 {
			a.cockpit.width = size.Get().Width
			return a.cockpit.width
		}
		scroll.Children(func() {
			// A scroll view measures its content without a height constraint. Use
			// the viewport as a minimum, so short pages grow and tall ones scroll.
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(0),
				s.Dynamic(func() s.Attr { return s.MinHeight(viewport.Get().Height) })).Children(func() {
				ui.DynamicOn(func() cockpitPageKey { trackUI(); return a.cockpitPageKey(width()) }, func(key cockpitPageKey) {
					a.cockpitCards(key, width)
				})
			})
		})
	})
}

// cockpitCards makes the Overview's cards for one arrangement. width is the
// page's, for the charts that size to it.
func (a *app) cockpitCards(key cockpitPageKey, width func() float32) {
	a.cockpit.tileInRow = false
	a.cockpitContributorsCard(key.wide)
	// Commit activity and the languages share a row when it is wide.
	if key.wider && (key.heatmap || key.languages) {
		a.cockpit.tileInRow, a.cockpit.tileGrow = true, 2
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(cockpitActivityRowMinHeight), s.Grow(1), s.NoShrink(true),
			s.Align(s.Stretch)).Children(func() {
			a.cockpitHeatmapCard(func() float32 { return width() * 2 / 3 })
			a.cockpit.tileGrow = 1
			a.cockpitLanguagesCard()
		})
		a.cockpit.tileGrow = 0
	} else {
		// Stacked, each is as high as its content: an equal share of the height
		// would squeeze the grid into the card's title.
		a.cockpit.tileInRow, a.cockpit.tileFit = false, true
		a.cockpitHeatmapCard(width)
		a.cockpitLanguagesCard()
		a.cockpit.tileFit = false
	}
	a.cockpit.tileInRow = key.wide
	if key.wide {
		ui.Box().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(2), s.NoShrink(true),
			s.Columns(s.Repeat(1, s.Fr(1))), s.Rows(s.Repeat(2, s.Fr(1)))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
				a.cockpitWorkingTreeCard(key.wider)
				a.cockpitCommitHistoryCard()
			})
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
				a.cockpitBranchHealthCard()
				a.cockpitCollaborationCard()
			})
		})
	} else {
		a.cockpitWorkingTreeCard(true)
		a.cockpitCommitHistoryCard()
		a.cockpitBranchHealthCard()
		a.cockpitCollaborationCard()
	}
	a.cockpit.tileInRow = false
	a.cockpitRecentCard()
}

// cockpitCard is one status tile: a tinted icon and title, then its content.
// Tiles in a row share its width and height. The content is made once: what
// changes in it is bound or made anew there.
func (a *app) cockpitCard(id, title string, icon *ui.SVG, body func()) {
	a.cockpitCardWithActions(id, title, icon, nil, body)
}

// cockpitCardWithActions is cockpitCard with filters and buttons sitting on the
// title's own row, after the title.
func (a *app) cockpitCardWithActions(id, title string, icon *ui.SVG, actions func(), body func()) {
	a.cockpitCardWithBadge(id, title, icon, nil, actions, body)
}

// cockpitCardWithBadge is cockpitCardWithActions with a badge beside the title.
func (a *app) cockpitCardWithBadge(id, title string, icon *ui.SVG, badge, actions func(), body func()) {
	card := ui.Column().Role(ui.RoleGroup).Style(s.MinWidth(0), s.Gap(4), s.Padding(7, 10), s.Overflow(s.Clip))
	// A card of its own row is stretched to the page's width, not set to it: the
	// margin would ride outside that and take the gap to what is beside the page.
	switch {
	case a.cockpit.tileInRow:
		card.Style(s.Width(0), s.Grow(max(a.cockpit.tileGrow, 1)))
	case a.cockpit.tileFit:
		card.Style(s.AlignSelf(s.Stretch), s.NoShrink(true))
	default:
		card.Style(s.AlignSelf(s.Stretch), s.Grow(1), s.NoShrink(true))
	}
	if a.cockpit.tileMinHeight > 0 {
		card.Style(s.MinHeight(a.cockpit.tileMinHeight))
	}
	a.cockpitCardKeys(id, islandCard(card).Label(tr(title))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(7), s.NoShrink(true), s.Wrap(true)).Children(func() {
			ui.Box().Style(s.Width(20), s.Height(20), cornerRadius(6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
				ui.Icon(icon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
			})
			heading := ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.FontSize(14))
			if badge != nil {
				badge()
				ui.Spacer()
			} else {
				heading.Style(s.Grow(1))
			}
			if actions != nil {
				actions()
			}
		})
		body()
	})
}

// cockpitPeriodButton is a card's own time-range control: a clock icon and the
// current period in words, as a button whose menu lists the periods, the
// current one checked. Each card keeps its own period. choose gets the new
// period's index when the user picked another one.
// picked draws it as a chosen chip, where it sits among other chips.
func cockpitPeriodButton(period func() int, label string, picked bool, choose func(int)) {
	current := func() int {
		if index := period(); index >= 0 && index < len(contributorRanges) {
			return index
		}
		return 0
	}
	button := navButtonBase().Label(label).
		Tooltip(live(func() string { return label + " · " + tr(contributorRanges[current()].label) }))
	button.Style(s.Padding(4, 8), s.Gap(6), s.Align(s.Center), cockpitRadius(0), s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	color := s.Palette.TextMuted
	if picked {
		color = s.Palette.Accent
		button.Style(s.Padding(3, 10), cornerRadius(999), s.BorderWidth(1),
			s.BorderColor(s.Palette.Accent.Alpha(0.6)), s.Background(s.Palette.Accent.Alpha(0.18)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.28))))
	}
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		for index, spec := range contributorRanges {
			m.Item(tr(spec.label)).Checked(index == current()).OnClick(handler(func() {
				if index != current() {
					choose(index)
				}
			}))
		}
	}))
	keepStopArrows(button)
	// The icon is followed by the period in words, so the card says what it shows.
	button.Children(func() {
		ui.Icon(historyIcon).Style(s.FontSize(15), s.TextColor(color))
		ui.Text(live(func() string { return tr(contributorRanges[current()].label) })).
			Style(smallText(1), s.TextColor(color), s.SingleLine(true))
		ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(color))
	})
}

// cockpitTextLink is a small underlined word acting as a button. A nil tooltip
// shows none.
func cockpitTextLink(text, label string, tooltip func() string, run func()) {
	button := navButtonBase().Label(label).OnClick(handler(run))
	if tooltip != nil {
		button.Tooltip(live(tooltip))
	}
	button.Style(s.Padding(2, 4), cockpitRadius(0), s.NoShrink(true), s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.Children(func() {
		ui.Text(text).Style(smallText(1), s.TextColor(s.Palette.Accent), s.Underline(true), s.SingleLine(true))
	})
}

// cockpitLoading is the placeholder a card shows while its data is read. It
// holds roughly the height the finished card has, so the page does not jump when
// the data arrives, and sits in the middle of that space.
func cockpitLoading(text string, height float32) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(height), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(8)).Children(func() {
		afterDelay(func() {
			ui.Spinner().Label(text)
			ui.Text(text).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}

// cockpitMetric is a tile's headline number with what it counts.
func cockpitMetric(value, caption string, color s.Color) {
	ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
		ui.Text(value).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(color), s.SingleLine(true))
		ui.Text(caption).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Margin(0, 0, 3, 0))
	})
}

// cockpitCentered puts a card's body in the middle of the space under the
// header, and across it too when horizontal is set. Taller than that space the
// body keeps its own height and starts at the top, so nothing is pushed out of
// the card from above.
func cockpitCentered(horizontal bool, body func()) {
	column := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.NoShrink(true), s.Justify(s.Center), s.Gap(4))
	if horizontal {
		column.Style(s.Align(s.Center))
	}
	column.Children(body)
}

// cockpitSummaryNow is cockpitSummary, projected once for each change of state.
// It follows nothing: a binding calls trackUI first.
func (a *app) cockpitSummaryNow() cockpitSummary {
	signal := uiRevision()
	stamp := cockpitSummaryStamp{signal, signal.Peek()}
	if a.cockpit.summaryAt != stamp {
		a.cockpit.summary, a.cockpit.summaryAt = a.cockpitSummary(), stamp
	}
	return a.cockpit.summary
}

// cockpitHealthButton opens the Repository health check. It has its name on it
// where there is room, as the check has no page of its own to be found by.
func (a *app) cockpitHealthButton(named bool) {
	button := navButton("")
	if named {
		button = compactTextButton(button).Style(s.Gap(5))
	} else {
		button = compactIconButton(button)
	}
	button.Style(s.NoShrink(true)).Label(tr(healthLabel)).
		Tooltip(tr(healthLabel) + " · " + tr("See what takes space, what is left behind and what exists only here")).
		OnClick(handler(a.openHealth)).Children(func() {
		ui.Icon(checkCircleIcon).Style(s.FontSize(14))
		if named {
			ui.Text(tr(healthLabel)).Style(smallText(1))
		}
	})
}

func (a *app) cockpitWorkingTreeCard(roomy bool) {
	work := func() cockpitWorkingTree { return a.cockpitSummaryNow().WorkingTree }
	// The buttons sit at the top right of the card, beside its title.
	actions := func() {
		a.cockpitHealthButton(roomy)
		cockpitToggleGroup(func() {
			cockpitViewToggle("Show changes as bars", barChartIcon,
				func() bool { return !a.cockpit.workPie }, func() { a.cockpit.workPie = false })
			cockpitViewToggle("Show changes as a pie chart", pieChartIcon,
				func() bool { return a.cockpit.workPie }, func() { a.cockpit.workPie = true })
		})
		a.cockpitCommandButton(commandOpenChanges, "Open Changes", false)
	}
	// Stacked, an equal share of the height can be less than the chart needs,
	// and the card would cut it off.
	a.cockpit.tileFit = true
	defer func() { a.cockpit.tileFit = false }()
	a.cockpitCardWithActions("working-tree", "Working tree", folderIcon, actions, func() {
		type state struct {
			total, staged, unstaged, untracked, conflicted int
			pie                                            bool
		}
		ui.DynamicOn(func() state {
			trackUI()
			w := work()
			return state{w.Total, w.Staged, w.Unstaged, w.Untracked, w.Conflicted, a.cockpit.workPie}
		}, func(work state) {
			total := work.total
			if total == 0 {
				// Nothing to count: say so once instead of listing zeros.
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
					s.Margin(4, 0)).Children(func() {
					ui.Icon(commitIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Success))
					ui.Text(tr("Working tree clean")).Style(smallText(-1), s.FontWeight(s.Bold))
				})
				return
			}
			parts := []cockpitWorkPart{
				{work.staged, tr("Staged"), s.Palette.Success},
				{work.untracked, tr("Untracked"), s.Palette.TextMuted},
				{work.unstaged, tr("Modified"), s.Palette.Warning},
			}
			number := s.Palette.Text
			if work.conflicted > 0 {
				parts = append(parts, cockpitWorkPart{work.conflicted, tr("Conflicts"), s.Palette.Danger})
				number = s.Palette.Danger
			}
			// Left: the total, in a column as wide as Branch health's tab list so
			// the two dividers line up (a narrow card gives that up for the chart's
			// room). Right: where those changes stand, as bars or a pie.
			cockpitCentered(false, func() {
				row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Stretch), s.Gap(10))
				size := row.Size()
				row.Children(func() {
					ui.Column().Style(s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center), s.Dynamic(func() s.Attr {
						if width := size.Get().Width; width > 0 && width < cockpitWorkNarrowWidth {
							return s.Padding(0, 2)
						}
						return s.Of(s.Width(150), s.Padding(0, 10))
					})).Children(func() {
						ui.Text(fmt.Sprintf("%d", total)).Style(s.FontSize(34), s.FontWeight(s.Bold), s.TextColor(number), s.SingleLine(true))
						ui.Text(tr("changed files")).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
					ui.Box().Style(s.Width(1), s.AlignSelf(s.Stretch), s.Background(s.Palette.Border.Alpha(0.6)), s.NoShrink(true))
					cockpitWorkChart(parts, total, work.pie)
				})
			})
		})
	})
}

// cockpitCollabState is what the Collaboration card says about its branch.
type cockpitCollabState struct {
	ok, head, known bool
	branch          string
	upstream        string
	ahead, behind   int
}

func (a *app) cockpitCollabState() cockpitCollabState {
	collaboration := a.cockpitSummaryNow().Collaboration
	state := cockpitCollabState{
		head: true, upstream: collaboration.Upstream,
		ahead: collaboration.Ahead, behind: collaboration.Behind, known: collaboration.DivergenceKnown,
	}
	branch, ok := a.collabBranch()
	if !ok {
		return state
	}
	state.ok, state.branch, state.head = true, branch.Name, branch.Head
	var counts [2]string
	counts[0], counts[1], state.known = aheadBehind(branch)
	state.ahead, _ = strconv.Atoi(counts[0])
	state.behind, _ = strconv.Atoi(counts[1])
	state.upstream = upstreamName(branch)
	return state
}

func (a *app) cockpitCollaborationCard() {
	state := func() cockpitCollabState { trackUI(); return a.cockpitCollabState() }
	actions := func() {
		type target struct {
			head   bool
			branch string
		}
		ui.DynamicOn(func() target { now := state(); return target{now.head, now.branch} }, func(on target) {
			if on.head {
				a.cockpitCommandButton(commandOpenPull, "Pull", false)
				a.cockpitCommandButton(commandOpenPush, "Push", false)
				return
			}
			// Another branch than the checked-out one: pull and push act on it alone.
			cockpitBranchActionButton(tr("Pull")+" · "+on.branch, pullIcon,
				func() bool { return a.cockpitCollabState().upstream != "" && !a.actionBusy },
				func() {
					if branch, ok := a.collabBranch(); ok {
						a.beginPullBranch(branch)
					}
				})
			cockpitBranchActionButton(tr("Push")+" · "+on.branch, pushIcon,
				func() bool { return !a.actionBusy },
				func() {
					if branch, ok := a.collabBranch(); ok {
						a.confirmPushBranch(branch)
					}
				})
		})
	}
	badge := func() {
		ui.Show(func() bool { return state().ok }, func() {
			a.cockpitFlatPicker(branchPickerSpec{
				shown: func() string {
					branch, _ := a.collabBranch()
					return branch.Name
				},
				label: tr("Branch for Collaboration"), placeholder: tr("Branch"),
				choices: a.collabBranchChoices,
				text:    func(choice contributorBranchChoice) string { return choice.branch },
				choose: func(name, _ string) {
					if name != "" {
						a.cockpit.collab.branch, a.cockpit.collab.chosen = name, true
					}
				},
			})
		})
	}
	a.cockpitCardWithBadge("collaboration", "Collaboration", branchesIcon, badge, actions, func() {
		ui.DynamicOn(state, func(now cockpitCollabState) {
			cockpitCentered(true, func() {
				if now.known {
					cockpitDivergenceBadges(now.ahead, now.behind)
				} else {
					cockpitMetric("—", tr("Upstream divergence unavailable"), s.Palette.TextMuted)
				}
				if now.upstream != "" {
					ui.Text(now.upstream).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.MinWidth(0))
				}
			})
		})
	})
}

// collabBranch is the branch the Collaboration card is about: the one the user
// picked, else the checked-out one.
func (a *app) collabBranch() (repository.Branch, bool) {
	state := a.cockpit.collab
	if state.chosen {
		for _, branch := range a.snapshot.Branches {
			if branch.Name == state.branch {
				return branch, true
			}
		}
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead {
			return branch, true
		}
	}
	return repository.Branch{}, false
}

// collabBranchChoices are the local branches, the checked-out one first.
func (a *app) collabBranchChoices() []contributorBranchChoice {
	var choices []contributorBranchChoice
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead {
			choices = append(choices, contributorBranchChoice{branch: branch.Name, label: branch.Name + " (" + tr("current") + ")"})
		}
	}
	for _, branch := range a.snapshot.Branches {
		if !branch.Head {
			choices = append(choices, contributorBranchChoice{branch: branch.Name, label: branch.Name})
		}
	}
	return choices
}

// confirmPushBranch publishes one branch other than the checked-out one.
func (a *app) confirmPushBranch(branch repository.Branch) {
	name := branch.Name
	a.confirmAttention("Push", name,
		"This publishes local commits to the remote branch. Review the destination and commits before continuing.", func() {
			a.guardPush(name, false, false, func() {
				a.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(ctx context.Context, s repository.Session) error {
					return requireBranchRemoteSession(s).PushStack(ctx, []string{name})
				}, a.requestPushed)
			})
		})
}

// cockpitBranchActionButton is a card header's icon button for an action on a
// branch.
func cockpitBranchActionButton(label string, icon *ui.SVG, enabled func() bool, run func()) {
	// A disabled button takes no pointer: the row keeps its tooltip.
	ui.Row().Style(s.NoShrink(true)).Tooltip(label).Children(func() {
		button := compactIconButton(navButton("")).Label(label).Tooltip(label).
			Disabled(liveBool(func() bool { return !enabled() }))
		button.OnClick(handler(func() {
			if enabled() {
				run()
			}
		}))
		button.Children(func() {
			ui.Icon(icon).Style(s.FontSize(14))
		})
	})
}

// cockpitRecentKey is what the Recent activity card shows, as one string.
func (a *app) cockpitRecentKey() string {
	var key strings.Builder
	now := time.Now()
	for _, item := range a.cockpitSummaryNow().Recent {
		fmt.Fprintf(&key, "%s\x00%s\x00%v\x00%v\x00%s\x00", item.ID.String(), item.Title, item.State, item.Severity,
			activityTimeLabel(activityTimestamp(item.OccurredAt, item.UpdatedAt), now))
	}
	return key.String()
}

func (a *app) cockpitRecentCard() {
	actions := func() {
		a.cockpitCommandButton(commandOpenLog, "Open Command log", false)
	}
	a.cockpitCardWithActions("recent", "Recent activity", historyIcon, actions, func() {
		ui.DynamicOn(func() string { trackUI(); return a.cockpitRecentKey() }, func(string) {
			recent := a.cockpitSummaryNow().Recent
			if len(recent) == 0 {
				ui.Text(tr("No activity has been recorded in this session")).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
			theme := ui.Untrack(ui.Current().Theme)
			now := time.Now()
			for _, item := range recent {
				row := navButtonBase().Role(ui.RoleOption).Label(item.Title + " — " + activityStateLabel(item.State))
				row.Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Padding(2, 8), s.Align(s.Center), cockpitRadius(0),
					s.Hover(s.Background(s.Palette.SurfaceHover)))
				row.OnClick(handler(func() {
					if a.openActivityTarget == nil {
						return
					}
					if result := a.openActivityTarget(item.Target); !result.Opened && result.Reason != "" {
						a.notify("warning", "Activity target unavailable", result.Reason)
					}
				}))
				row.Children(func() {
					glyph, color := activitySeverityGlyph(theme, item.Severity)
					ui.Icon(glyph).Style(s.FontSize(15), s.TextColor(color), s.NoShrink(true))
					ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(item.Title).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						ui.Text(activitySourceLabel(item.Source)+" · "+activityPersistenceLabel(item.Persistence)).
							Style(s.TextColor(s.Palette.TextMuted), smallText(2))
					})
					if when := activityTimeLabel(activityTimestamp(item.OccurredAt, item.UpdatedAt), now); when != "" {
						ui.Text(when).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
					}
					ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				})
			}
		})
	})
}

// cockpitContributorsKey is what the Contributors card shows.
type cockpitContributorsKey struct {
	reading                  bool
	err                      string
	loaded, windowed         bool
	total                    int
	first                    int64
	loadedAt                 time.Time
	period, commits, active  int
	previous, people, ranked int
	share                    int
	buckets, top             string
	list                     bool
}

// shownContributors is how many people the Contributors card names in its
// current view.
func (a *app) shownContributors() int {
	if a.settings.ContributorsList {
		return cockpitListContributors
	}
	return cockpitTopContributors
}

func (a *app) cockpitContributorsKey() cockpitContributorsKey {
	state := &a.cockpit.contributors
	stats := state.stats
	var top strings.Builder
	for _, share := range stats.Top[:min(len(stats.Top), a.shownContributors())] {
		fmt.Fprintf(&top, "%s\x00%s\x00%d\x00", contributorKey(share.Contributor), share.Contributor.Name, share.Commits)
	}
	return cockpitContributorsKey{
		err: state.err, loaded: state.loaded, windowed: state.windowed, reading: state.loading,
		total: state.summary.TotalCommits, first: state.summary.FirstCommit, loadedAt: state.loadedAt,
		period: stats.Range, commits: stats.Commits, active: stats.Active,
		previous: stats.PreviousCommits, people: stats.Total, ranked: len(stats.Top), share: stats.TopShare,
		buckets: fmt.Sprint(stats.Buckets, stats.BucketStart), top: top.String(), list: a.settings.ContributorsList,
	}
}

// showContributorsAsList picks the card's view and keeps it for the next time.
func (a *app) showContributorsAsList(list bool) {
	if a.settings.ContributorsList == list {
		return
	}
	a.settings.ContributorsList = list
	a.saveSettings()
}

// cockpitContributorsCard shows who has been working in a period the user
// picks: totals and trend, a chart of commits over the period and the most
// active contributors. It is left out when the session cannot read contributors.
func (a *app) cockpitContributorsCard(wide bool) {
	if a.cockpit.contributors.unavailable {
		return
	}
	actions := func() {
		a.cockpitBranchPicker()
		cockpitPeriodButton(func() int { return a.cockpit.contributors.period }, tr("Contributor period"), false, func(index int) {
			a.cockpit.contributors.period = index
			// The read covers twice the period, so a longer one needs a new read
			// (kept per branch and period, so going back is instant).
			a.recomputeContributorStats()
			a.loadCockpitContributors()
		})
		// A narrow card leaves the people out, so it has nothing to switch.
		if wide {
			list := func() bool { return a.settings.ContributorsList }
			cockpitToggleGroup(func() {
				cockpitViewToggle("Show contributors as cards", heatGridIcon, func() bool { return !list() },
					func() { a.showContributorsAsList(false) })
				cockpitViewToggle("Show contributors as a list", contributorListIcon, list,
					func() { a.showContributorsAsList(true) })
			})
		}
		if a.showContributors != nil {
			cockpitTextLink(tr("All"), tr("View all contributors"), func() string {
				state := &a.cockpit.contributors
				if state.loaded && state.stats.Total > cockpitTopContributors {
					return trf("View all contributors (%d more)", state.stats.Total-cockpitTopContributors)
				}
				return tr("Open the Activity Center's contributor list")
			}, func() { a.showContributors("") })
		}
	}
	// A narrow card is as high as its figures and chart, so nothing is squeezed
	// into overlapping.
	a.cockpit.tileFit = !wide
	if wide {
		a.cockpit.tileMinHeight = cockpitContributorsMinHeight
	}
	defer func() { a.cockpit.tileFit, a.cockpit.tileMinHeight = false, 0 }()
	a.cockpitCardWithActions("contributors", "Contributors", personIcon, actions, func() {
		ui.DynamicOn(func() cockpitContributorsKey { trackUI(); return a.cockpitContributorsKey() }, func(cockpitContributorsKey) {
			a.cockpitContributorsBody(wide)
		})
	})
}

func (a *app) cockpitContributorsBody(wide bool) {
	state := a.cockpit.contributors
	switch {
	case state.err != "":
		ui.Text(tr("Could not read the contributors")).Style(s.FontWeight(s.Bold), smallText(1))
		ui.Text(state.err).Style(s.TextColor(s.Palette.Danger), smallText(1))
		return
	case !state.loaded:
		cockpitLoading(tr("Reading the history…"), 150)
		return
	case state.summary.TotalCommits == 0:
		// In the middle of the card, not stuck to its top left corner.
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(tr("No commits yet")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		return
	}
	stats := state.stats
	period := contributorRanges[stats.Range]
	summary := state.summary
	statsColumn := func() {
		caption := trf("of %d contributors were active", stats.Total)
		switch {
		case state.windowed && stats.Active == 1:
			caption = tr("contributor was active")
		case state.windowed:
			caption = tr("contributors were active")
		case stats.Total == 1:
			caption = tr("of 1 contributor was active")
		case stats.Active == 1:
			caption = trf("of %d contributors was active", stats.Total)
		}
		cockpitMetric(fmt.Sprintf("%d", stats.Active), caption, s.Palette.Text)
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			// The commits read so far are not the commits there are: the count
			// and what it covers wait until the rest of the history is read.
			reading := stats.Truncated && state.loading
			if reading {
				cockpitReadingChip(tr("reading the rest of the history…"))
				return
			}
			cockpitChip(contributorCountLabel(stats.Commits), s.Palette.Success, nil)
			if period.days != 0 && stats.PreviousCommits > 0 {
				change := (stats.Commits - stats.PreviousCommits) * 100 / stats.PreviousCommits
				color := s.Palette.TextMuted
				text := tr("same as the period before")
				switch {
				case change > 0:
					color, text = s.Palette.Success, trf("%s more than the period before", fmt.Sprintf("%d%%", change))
				case change < 0:
					color, text = s.Palette.Warning, trf("%s fewer than the period before", fmt.Sprintf("%d%%", -change))
				}
				cockpitChip(text, color, nil)
			}
			switch first := contributorDate(stats.BucketStart); {
			case stats.Truncated:
				cockpitChip(trf("latest %s commits read", groupedNumber(summary.TotalCommits)), s.Palette.TextMuted, nil)
			case first != "" && period.days == 0:
				cockpitChip(trf("since %s", first), s.Palette.TextMuted, nil)
			}
		})
		cockpitCommitChart(stats, stats.Truncated && state.loading)
	}
	topColumn := func() {
		if len(stats.Top) == 0 {
			ui.Text(tr("No commits in this period")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			return
		}
		// open shows the whole list on one person: the search finds them by
		// their email, which no one else shares.
		open := func(share contributorShare) {
			query := share.Contributor.Email
			if query == "" {
				query = share.Contributor.Name
			}
			if a.showContributors != nil {
				a.showContributors(query)
			}
		}
		heading := tr("Most active")
		switch {
		case a.settings.ContributorsList && len(stats.Top) > cockpitListContributors:
			heading = trf("Top %d of %d active", cockpitListContributors, len(stats.Top))
		case !a.settings.ContributorsList && len(stats.Top) > cockpitTopContributors:
			heading = trf("Top 4 of %d active · their share of commits %s", len(stats.Top), fmt.Sprintf("%d%%", stats.TopShare))
		}
		few := !a.settings.ContributorsList && len(stats.Top) <= cockpitFewContributors
		switch {
		case few && len(stats.Top) == 1:
			heading = tr("Only contributor in this period")
		case few:
			heading = trf("Most active · %d people", len(stats.Top))
		}
		ui.Text(heading).Style(s.FontWeight(s.Bold), smallText(1))
		if few {
			a.cockpitFewContributors(stats, period.days, open)
			return
		}
		if a.settings.ContributorsList {
			a.cockpitContributorList(stats, open)
			return
		}
		// The people are small cards, two across. A narrow Contributors card
		// makes them compact rather than stacking more than it can show.
		people := stats.Top[:min(len(stats.Top), cockpitTopContributors)]
		const columns = 2
		compact := a.cockpit.width < 1100
		avatar, numberSize := float32(44), float32(20)
		padding, gap := s.Padding(10, 12), float32(11)
		if compact {
			avatar, numberSize = 30, 16
			padding, gap = s.Padding(6, 8), 7
		}
		card := func(rank int, share contributorShare) {
			name := authorLabel(share.Contributor.Name, share.Contributor.Email)
			button := navButtonBase().Role(ui.RoleOption).Label(name + " — " + contributorCountLabel(share.Commits))
			button.Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(cockpitContributorCardMinHeight), s.Gap(gap), padding,
				s.Align(s.Center), s.Justify(s.Center), cockpitRadius(2), s.Background(s.Palette.SurfaceHover.Alpha(0.22)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Accent.Alpha(0.45))))
			button.OnClick(handler(func() { open(share) }))
			button.Children(func() {
				ui.Row().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(gap), s.Align(s.Center)).Children(func() {
					a.authorAvatar(repository.Commit{AuthorName: share.Contributor.Name, AuthorEmail: share.Contributor.Email}, avatar)
					ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Text(name).Style(s.SingleLine(true), s.MinWidth(0))
							if rank > len(trophyColors) {
								ui.Textf("#%d", rank).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
							}
							rankTrophy(rank)
						})
						// A compact card has room for the name and the trend.
						if !compact {
							detail := sharePercent(share.Commits, stats.Commits) + " · " + activeDaysLabel(share.ActiveDays, period.days)
							ui.Text(detail).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Width(s.Fill), s.MinWidth(0))
						}
						contributorTrend(stats, share)
					})
				})
				// A large, quiet total replaces the activity bar: the exact number
				// is useful here, while a relative bar only added visual noise.
				unit := tr("commits")
				if share.Commits == 1 {
					unit = tr("commit")
				}
				ui.Column().Style(s.NoShrink(true), s.Gap(1), s.Align(s.End)).Children(func() {
					ui.Text(groupedNumber(share.Commits)).Style(s.FontSize(numberSize), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true))
					// A compact card gives the room to the name; the button's own
					// name still says what the number counts.
					if !compact {
						ui.Text(unit).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
					}
				})
			})
		}
		// The cards sit in the middle of the room they have.
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Justify(s.Center), s.Gap(8)).Children(func() {
			for start := 0; start < len(people); start += columns {
				pair := people[start:min(start+columns, len(people))]
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.NoShrink(true),
					s.MinHeight(cockpitContributorCardMinHeight), s.MaxHeight(cockpitContributorCardHeight), s.Gap(8), s.Align(s.Stretch)).Children(func() {
					for offset, share := range pair {
						card(start+offset+1, share)
					}
				})
			}
		})
	}
	if wide {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Gap(16), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(statsColumn)
			ui.Box().Style(s.Width(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(0.5)))
			ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(topColumn)
		})
	} else {
		// No room beside the chart: the ranking is left out, and "All" still
		// opens the whole list.
		statsColumn()
	}
}

// A row of people is never shorter than its cards, which would then cover the
// gap to the next row, and a lone row does not stretch down the whole card.
const (
	// The wide card's height is set, not left to its content: measured, it
	// came to the chart's alone and cut off the second row of people.
	cockpitContributorsMinHeight    = 250
	cockpitContributorCardMinHeight = 68
	cockpitContributorCardHeight    = 110
)

// trophyColors are gold, silver and bronze, for the first three places.
var trophyColors = [...]s.Color{s.Hex("#e8b31d"), s.Hex("#a9b4c2"), s.Hex("#c9783a")}

// rankTrophy draws the cup of one of the first three places after its rank.
func rankTrophy(rank int) {
	if rank < 1 || rank > len(trophyColors) {
		return
	}
	ui.Icon(trophyIcon).Style(s.FontSize(13), s.NoShrink(true), s.TextColor(trophyColors[rank-1]))
}

// cockpitContributorList is the most active people as rows that scroll inside
// the card, without making it any taller.
func (a *app) cockpitContributorList(stats contributorRangeStats, open func(contributorShare)) {
	people := stats.Top[:min(len(stats.Top), cockpitListContributors)]
	// A narrow card has room for the names and totals only.
	compact := a.cockpit.width < 1100
	ui.ScrollView().Label(tr("Most active")).Style(s.Width(s.Fill), s.MinWidth(0), s.Height(0), s.Grow(1), s.MinHeight(144)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(2)).Children(func() {
			for index, share := range people {
				name := authorLabel(share.Contributor.Name, share.Contributor.Email)
				row := navButtonBase().Role(ui.RoleOption).Label(name + " — " + contributorCountLabel(share.Commits))
				row.Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Gap(10), s.Padding(4, 10), s.Align(s.Center),
					cockpitRadius(0), s.Hover(s.Background(s.Palette.SurfaceHover)))
				row.OnClick(handler(func() { open(share) }))
				row.Children(func() {
					ui.Row().Style(s.Width(40), s.NoShrink(true), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(fmt.Sprintf("#%d", index+1)).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						rankTrophy(index + 1)
					})
					a.authorAvatar(repository.Commit{AuthorName: share.Contributor.Name, AuthorEmail: share.Contributor.Email}, 24)
					ui.Text(name).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					// Fixed widths, so that the bars line up down the list.
					if !compact {
						ui.Box().Style(s.Width(140), s.NoShrink(true)).Children(func() {
							contributorTrend(stats, share)
						})
						ui.Text(sharePercent(share.Commits, stats.Commits)).Style(s.Width(52), s.NoShrink(true), s.TextAlign(s.End), smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
					ui.Text(contributorCountLabel(share.Commits)).Style(s.MinWidth(88), s.NoShrink(true), s.TextAlign(s.End), smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			}
		})
	})
}

// activeDaysLabel says on how many days of the period someone committed.
func activeDaysLabel(active, days int) string {
	switch {
	case days > 0:
		// A year of bars starts partway into a day.
		return trf("Active %d/%d days", min(active, days), days)
	case active == 1:
		return tr("Active 1 day")
	}
	return trf("Active %d days", active)
}

// contributorTrend is one person's commits under each bar of the period's
// chart, against their own highest, so that a few commits still show a rhythm.
func contributorTrend(stats contributorRangeStats, share contributorShare) {
	const height = 14
	most := 1
	for _, count := range share.Buckets {
		most = max(most, count)
	}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(height), s.NoShrink(true), s.Align(s.End), s.Gap(2)).
		Label(tr("Commits over the period")).Children(func() {
		for index, count := range share.Buckets {
			bar, color := float32(3), s.Palette.Border.Alpha(0.8)
			if count > 0 {
				bar, color = max(5, height*float32(count)/float32(most)), s.Palette.Accent.Alpha(0.7)
			}
			// The whole slot answers the pointer, however low its bar.
			ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(height), s.Justify(s.End)).
				Tooltip(bucketTip(stats, index, count)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(bar), cornerRadius(1), s.Background(color))
			})
		}
	})
}

// cockpitCommitChart draws the period's commits as small bars, newest last,
// each with its date range and count in its tooltip.
func cockpitCommitChart(stats contributorRangeStats, reading bool) {
	most := 1
	for _, count := range stats.Buckets {
		most = max(most, count)
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Gap(3)).Children(func() {
		bars := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Stretch), s.Gap(3), s.MinHeight(44)).
			Label(tr("Commits over the period"))
		if reading {
			// The bars change as the rest of the history comes in: they
			// breathe, to say so.
			pulse := ui.Keyframes([]ui.Keyframe{{At: 0, Value: 0}, {At: 900 * time.Millisecond, Value: 1}, {At: 1800 * time.Millisecond, Value: 0}},
				ui.KeyframeOptions{Repeat: ui.RepeatForever})
			bars.Style(s.Dynamic(func() s.Attr { return s.Opacity(0.55 + 0.45*pulse.Get()) }))
		}
		bars.Children(func() {
			for index, count := range stats.Buckets {
				percent := float32(3)
				if count > 0 {
					percent = float32(max(8, 100*count/most))
				}
				color := s.Palette.Accent.Alpha(0.45)
				if index == len(stats.Buckets)-1 {
					color = s.Palette.Accent
				}
				// The bar and the space above it share the slot's height by ratio.
				// The tip follows the pointer: a slot is as tall as the chart, and
				// a short bar is far below its top.
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0)).Tooltip(bucketTip(stats, index, count)).TooltipFollowsPointer().Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(0), s.Grow(100-percent))
					ui.Box().Style(s.Width(s.Fill), s.Height(0), s.Grow(percent), cornerRadius(2), s.Background(color))
				})
			}
		})
		cockpitChartDates(stats)
	})
}

// bucketTip names the days of a bar and the commits made in them.
func bucketTip(stats contributorRangeStats, index, count int) string {
	from := bucketDate(stats, index)
	tip := from.Format("2006-01-02")
	if stats.BucketSeconds > secondsPerDay {
		tip += " – " + from.Add(time.Duration(stats.BucketSeconds-1)*time.Second).Format("2006-01-02")
	}
	return tip + " · " + contributorCountLabel(count)
}

// bucketDate is the day a bar starts on. Half a day is added so that a change
// of clocks does not turn a midnight into the evening before.
func bucketDate(stats contributorRangeStats, index int) time.Time {
	return time.Unix(stats.BucketStart+int64(index)*stats.BucketSeconds+secondsPerDay/2, 0).Local()
}

// cockpitChartDateCount is about how many dates fit under the bars.
const cockpitChartDateCount = 7

// cockpitChartDates writes dates under the bars: every bar's when there are
// few, else every few bars'. They count back from the newest.
func cockpitChartDates(stats contributorRangeStats) {
	count := len(stats.Buckets)
	step := max(1, (count+cockpitChartDateCount-1)/cockpitChartDateCount)
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Gap(3)).Children(func() {
		for index := 0; index < count; {
			// The oldest slot takes what does not divide, and has no date.
			width, label := step, ""
			if rest := count % step; index == 0 && rest != 0 {
				width = rest
			} else {
				label = chartDateLabel(stats, index)
			}
			ui.Column().Style(s.Width(0), s.Grow(float32(width)), s.MinWidth(0)).Children(func() {
				text := ui.Text(label).Style(smallText(3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				if step == 1 {
					text.Style(s.TextAlign(s.Center))
				}
			})
			index += width
		}
	})
}

// chartDateLabel names a bar's start as finely as the bars are wide: the day
// for days and weeks, the month for months, with the year for longer ones.
func chartDateLabel(stats contributorRangeStats, index int) string {
	date := bucketDate(stats, index)
	// Over more than a year, a day or a month alone would not say which.
	span := int64(len(stats.Buckets)) * stats.BucketSeconds
	switch {
	case span > 367*secondsPerDay:
		return i18n.MonthYearLabel(date, currentLanguage)
	case stats.BucketSeconds <= 7*secondsPerDay:
		return i18n.DayLabel(date, currentLanguage)
	case stats.BucketSeconds <= 45*secondsPerDay:
		// A bar of about a month is named by the month most of it is in.
		middle := date.Add(time.Duration(stats.BucketSeconds/2) * time.Second)
		if middle.Month() == time.January {
			return strconv.Itoa(middle.Year())
		}
		return i18n.MonthLabel(middle, currentLanguage)
	}
	return i18n.MonthLabel(date, currentLanguage)
}

// cockpitDivergenceBadges shows how far the branch leads and trails its
// upstream as two coloured badges: green for commits to push, amber for commits
// to pull, and a quiet grey while a side has none.
func cockpitDivergenceBadges(ahead, behind int) {
	badge := func(icon *ui.SVG, count int, caption string, color s.Color) {
		fill, edge, ink := color.Alpha(0.16), color.Alpha(0.5), color
		if count == 0 {
			fill, edge, ink = s.Palette.Surface.Alpha(0.5), s.Palette.Border, s.Palette.TextMuted
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Padding(4, 10), cockpitRadius(4),
			s.Background(fill), s.BorderWidth(1), s.BorderColor(edge)).
			Label(fmt.Sprintf("%d %s", count, caption)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(14), s.TextColor(ink))
			ui.Text(fmt.Sprintf("%d", count)).Style(smallText(-2), s.FontWeight(s.Bold), s.TextColor(ink), s.SingleLine(true))
			ui.Text(caption).Style(smallText(1), s.TextColor(ink), s.SingleLine(true))
		})
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		badge(arrowUpIcon, ahead, tr("ahead"), s.Palette.Success)
		badge(arrowDownIcon, behind, tr("behind"), s.Palette.Warning)
	})
}
