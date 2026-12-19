package app

import (
	"cmp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// branchesHolding names the branches, among those whose tips are listed, that
// hold hash. The commits are newest first with parents after their children,
// so every tip that holds it is above it and one pass up finds them all.
//
// Those reaching it by first parents, the branches it was made on, come first,
// and of them main or master, then the one checked out, local before remote,
// then the nearest. A remote branch is left out when its local one is listed.
func branchesHolding(commits []repository.Commit, hash string) []repository.CommitRef {
	start := slices.IndexFunc(commits, func(c repository.Commit) bool { return c.Hash == hash })
	if start < 0 {
		return nil
	}
	// How many first parents lead from each holding commit down to hash, or
	// -1 where only a merge's other side does.
	steps := map[string]int{hash: 0}
	type found struct {
		ref   repository.CommitRef
		steps int
		rank  int
	}
	var all []found
	for i := start; i >= 0; i-- {
		commit := commits[i]
		if i < start {
			distance, holds := -1, false
			for n, parent := range commit.Parents {
				if d, ok := steps[parent]; ok {
					holds = true
					if n == 0 && d >= 0 {
						distance = d + 1
					}
				}
			}
			if !holds {
				continue
			}
			steps[commit.Hash] = distance
		}
		for _, ref := range commit.Refs() {
			if ref.Kind != repository.CommitRefBranch && ref.Kind != repository.CommitRefRemote {
				continue
			}
			name := ref.Name
			if ref.Kind == repository.CommitRefRemote {
				_, name, _ = strings.Cut(name, "/")
				if name == "HEAD" {
					continue
				}
			}
			rank := 3
			switch {
			case name == "main" || name == "master":
				rank = 0
			case ref.Head:
				rank = 1
			case ref.Kind == repository.CommitRefBranch:
				rank = 2
			}
			if steps[commit.Hash] < 0 {
				rank += 4
			}
			all = append(all, found{ref, steps[commit.Hash], rank})
		}
	}
	slices.SortStableFunc(all, func(a, b found) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.steps, b.steps), strings.Compare(a.ref.Name, b.ref.Name))
	})
	local := map[string]bool{}
	for _, f := range all {
		if f.ref.Kind == repository.CommitRefBranch {
			local[f.ref.Name] = true
		}
	}
	var refs []repository.CommitRef
	for _, f := range all {
		if _, name, _ := strings.Cut(f.ref.Name, "/"); f.ref.Kind == repository.CommitRefRemote && local[name] {
			continue
		}
		refs = append(refs, f.ref)
	}
	return refs
}

// graphBranchesCache keeps the last answer of graphTraceBranches.
type graphBranchesCache struct {
	layout *graphLayoutData
	hash   string
	refs   []repository.CommitRef
}

// graphTraceBranches is branchesHolding for the highlighted commit.
func (a *app) graphTraceBranches() []repository.CommitRef {
	hash := a.graphTraceHash()
	if hash == "" {
		return nil
	}
	commits := a.visibleCommits()
	layout, _ := a.graphLayoutFor(commits)
	cache := &a.graphTrace.branches
	if cache.layout != layout || cache.hash != hash {
		*cache = graphBranchesCache{layout, hash, branchesHolding(commits, hash)}
	}
	return cache.refs
}

// graphBranchTags shows which branches the highlighted commit is on.
func (a *app) graphBranchTags() {
	const shown = 3
	refs := a.graphTraceBranches()
	if len(refs) == 0 {
		return
	}
	names := make([]string, len(refs))
	for i, ref := range refs {
		names[i] = ref.Name
	}
	every := strings.Join(names, "\n")
	ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0), s.Shrink(1), s.Overflow(s.Clip)).
		Label(tr("On branch") + ": " + strings.Join(names, ", ")).Tooltip(every).Children(func() {
		ui.Text(tr("On branch")).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
		a.commitRefBadges(repository.Commit{Marks: &repository.CommitMarks{Refs: refs[:min(len(refs), shown)]}}, nil)
		if len(refs) > shown {
			ui.Textf("+%d", len(refs)-shown).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
	})
}
