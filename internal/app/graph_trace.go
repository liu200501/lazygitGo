package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What a traced commit lights in the Graph. Git does not record which branch a
// commit belongs to, so there are two readings of "its branch".
const (
	// graphTraceLine is the one line through the commit: down its first
	// parents, and up to where that line ends or was merged.
	graphTraceLine = iota
	// graphTraceRelated is every ancestor and every descendant of the commit.
	graphTraceRelated
)

// graphTraceState is the commit the Graph follows, and how. An empty hash
// follows nothing, and every lane shows in its own colour.
type graphTraceState struct {
	// follow keeps the highlight on whichever commit is chosen; hash is the
	// one commit highlighted when it does not.
	follow bool
	hash   string
	mode   int
	cache  graphTraceCache
	// branches are those holding the highlighted commit.
	branches graphBranchesCache
}

// graphTraceCache keeps the last answer, which every visible row asks for.
type graphTraceCache struct {
	layout *graphLayoutData
	hash   string
	mode   int
	result *graphTraced
}

// graphTraced is what stays lit: the commits, and the lines between them by
// the child and parent they join.
type graphTraced struct {
	commits map[string]bool
	edges   map[[2]string]bool
}

func (t *graphTraced) commit(hash string) bool { return t == nil || t.commits[hash] }

func (t *graphTraced) edge(child, parent string) bool {
	return t == nil || t.edges[[2]string{child, parent}]
}

// graphTraceHash is the commit the highlight is for now, empty for none.
func (a *app) graphTraceHash() string {
	if !a.graphTrace.follow {
		return a.graphTrace.hash
	}
	commits := a.visibleCommits()
	if i := a.selectedCommit; i >= 0 && i < len(commits) {
		return commits[i].Hash
	}
	return ""
}

func (a *app) graphTracing() bool { return a.graphTrace.follow || a.graphTrace.hash != "" }

// toggleGraphTrace follows hash, or stops if it is already the one followed.
func (a *app) toggleGraphTrace(hash string) {
	if a.graphTraceHash() == hash {
		a.clearGraphTrace()
		return
	}
	a.graphTrace.hash = hash
}

func (a *app) clearGraphTrace() { a.graphTrace.follow, a.graphTrace.hash = false, "" }

// graphTraceFor returns what to light in the listed commits, or nil when
// nothing is followed, the followed commit not being in the list included: a
// filter that left it out must not grey out everything else.
func (a *app) graphTraceFor(commits []repository.Commit, layout *graphLayoutData) *graphTraced {
	return traceOf(&a.graphTrace, a.graphTraceHash(), commits, layout)
}

// traceOf is graphTraceFor for any list that keeps its own trace state, as the
// Workbench's history does.
func traceOf(trace *graphTraceState, hash string, commits []repository.Commit, layout *graphLayoutData) *graphTraced {
	if hash == "" || layout.len() == 0 || layout.len() != len(commits) {
		return nil
	}
	cached := &trace.cache
	if cached.layout == layout && cached.hash == hash && cached.mode == trace.mode {
		return cached.result
	}
	var result *graphTraced
	if trace.mode == graphTraceRelated {
		result = traceRelated(commits, hash)
	} else {
		result = traceLine(commits, layout, hash)
	}
	*cached = graphTraceCache{layout: layout, hash: hash, mode: trace.mode, result: result}
	return result
}

func commitIndex(commits []repository.Commit) map[string]int {
	at := make(map[string]int, len(commits))
	for i, commit := range commits {
		at[commit.Hash] = i
	}
	return at
}

// traceRelated lights every ancestor and every descendant of hash. The commits
// are newest first with parents after their children, so one pass each way
// reaches them all.
func traceRelated(commits []repository.Commit, hash string) *graphTraced {
	at := commitIndex(commits)
	start, ok := at[hash]
	if !ok {
		return nil
	}
	t := &graphTraced{commits: map[string]bool{hash: true}, edges: map[[2]string]bool{}}
	// Down: whatever a lit commit is built on.
	ancestors := map[string]bool{hash: true}
	for _, commit := range commits[start:] {
		if !ancestors[commit.Hash] {
			continue
		}
		t.commits[commit.Hash] = true
		for _, parent := range commit.Parents {
			ancestors[parent] = true
			t.edges[[2]string{commit.Hash, parent}] = true
		}
	}
	// Up: whatever is built on hash. Only the parent that leads back to it is
	// lit, so a merge's other side stays grey.
	descendants := map[string]bool{hash: true}
	for i := start - 1; i >= 0; i-- {
		for _, parent := range commits[i].Parents {
			if descendants[parent] {
				descendants[commits[i].Hash] = true
				t.commits[commits[i].Hash] = true
				t.edges[[2]string{commits[i].Hash, parent}] = true
			}
		}
	}
	return t
}

// traceTrunk is the first-parent history of the repository's main branch: of
// "main" or "master", or else of what HEAD is on. Where several branches grow
// from one of its commits, the trunk's own line goes on along it rather than
// into whichever branch happens to be drawn above.
func traceTrunk(commits []repository.Commit, at map[string]int) map[string]bool {
	tip := -1
	for i, commit := range commits {
		for _, ref := range commit.Refs() {
			if ref.Kind == repository.CommitRefBranch && (ref.Name == "main" || ref.Name == "master") {
				tip = i
			}
		}
		if tip >= 0 {
			break
		}
	}
	if tip < 0 {
		for i, commit := range commits {
			for _, ref := range commit.Refs() {
				if ref.Head && tip < 0 {
					tip = i
				}
			}
		}
	}
	trunk := map[string]bool{}
	for i := tip; i >= 0; {
		trunk[commits[i].Hash] = true
		if len(commits[i].Parents) == 0 {
			break
		}
		next, read := at[commits[i].Parents[0]]
		if !read {
			break
		}
		i = next
	}
	return trunk
}

// traceLine lights the line through hash. Down it follows first parents, which
// is the branch the commit was made on. Up it follows the child that continues
// that line: the trunk's next commit on the trunk, else the one drawn in the
// same colour; where the line stops because it was merged, it goes on through
// the merge.
func traceLine(commits []repository.Commit, layout *graphLayoutData, hash string) *graphTraced {
	at := commitIndex(commits)
	start, ok := at[hash]
	if !ok {
		return nil
	}
	t := &graphTraced{commits: map[string]bool{hash: true}, edges: map[[2]string]bool{}}
	for i := start; len(commits[i].Parents) > 0; {
		parent := commits[i].Parents[0]
		// The line into a parent not read yet is still lit, to run off the end.
		t.edges[[2]string{commits[i].Hash, parent}] = true
		next, read := at[parent]
		if !read {
			break
		}
		t.commits[parent] = true
		i = next
	}
	// firsts holds the children that continue from a commit, merges those that
	// took it in as another parent; both nearest the commit last.
	firsts, merges := map[string][]int{}, map[string][]int{}
	for i, commit := range commits {
		for n, parent := range commit.Parents {
			if n == 0 {
				firsts[parent] = append(firsts[parent], i)
			} else {
				merges[parent] = append(merges[parent], i)
			}
		}
	}
	trunk := traceTrunk(commits, at)
	for i := start; ; {
		current := commits[i].Hash
		next := -1
		for _, child := range firsts[current] {
			// The last is the earliest made, unless one keeps the colour.
			next = child
			if layout.dots[child].color == layout.dots[i].color {
				break
			}
		}
		for _, child := range firsts[current] {
			if trunk[current] && trunk[commits[child].Hash] {
				next = child
			}
		}
		if next < 0 {
			if took := merges[current]; len(took) > 0 {
				next = took[len(took)-1]
			}
		}
		if next < 0 || next >= i {
			break
		}
		t.commits[commits[next].Hash] = true
		t.edges[[2]string{commits[next].Hash, current}] = true
		i = next
	}
	return t
}

// graphTraceDim is how strongly what is not followed still shows.
const graphTraceDim = 0.38

// graphTraceBar says that the Graph is following a commit, switches between
// the two readings, and stops it. It is one tinted strip, so that the commit,
// the choice and the close button read as the same thing.
func (a *app) graphTraceBar() {
	ui.Show(live(a.graphTracing), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.MinWidth(0), s.Padding(3, 4, 3, 10), cornerRadius(8),
			tintedChip(s.Palette.Accent, 0.09, 0.28)).Children(func() {
			// The commit takes what the choice leaves. With too little for it,
			// the choice and the close button go to a second line.
			ui.Row().Style(s.Grow(1), s.Basis(130), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
				ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.DynamicOn(live(a.graphTraceHash), func(hash string) {
					if hash == "" {
						return
					}
					subject := a.graphTraceSubject(hash)
					ui.Text(shortCommitHash(hash)).
						Style(smallText(1), s.Font(a.settings.BufferFont), s.TextColor(s.Palette.Accent), s.SingleLine(true), s.NoShrink(true))
					ui.Text(subject).Tooltip(subject).
						Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
				})
			})
			// Its own width, unless the pane is narrower than the two of
			// them, where the close button drops below the choice.
			ui.Row().Style(s.Wrap(true), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
				recordedChoice(ui.Segmented(bind(&a.graphTrace.mode), tr("Branch line"), tr("All related")).Element,
					&a.graphTrace.mode, 2).Label(tr("Highlight")).Style(smallText(1))
				commitHeaderButton("Stop highlighting", "Stop highlighting (Esc)", closeIcon, a.clearGraphTrace)
			})
		})
	})
}

func (a *app) graphTraceSubject(hash string) string {
	for _, commit := range a.visibleCommits() {
		if commit.Hash == hash {
			return commit.Subject
		}
	}
	return ""
}

func shortCommitHash(hash string) string {
	return hash[:min(8, len(hash))]
}
