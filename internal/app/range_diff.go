package app

import (
	"context"
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const rangeDiffLabel = "Compare old and new versions"

// rangeDiffState is the comparison a push dialog opens before a force push:
// what each of the remote's commits becomes.
type rangeDiffState struct {
	open    bool
	loading bool
	err     string
	pairs   []repository.RangeDiffPair
	// shown marks the changed commits whose difference is unfolded.
	shown  map[int]bool
	token  uint64
	cancel context.CancelFunc
	// authors are who wrote the remote's commits, by hash.
	authors map[string]string
}

// pushCanCompare says the push would replace commits of the remote with others.
func (a *app) pushCanCompare() bool {
	_, ok := a.session.(repository.RangeDiffSession)
	r := a.pushReview.review
	return ok && !a.pushReview.loading && r.BehindTotal > 0 && r.Total > 0
}

func (a *app) openRangeDiff() {
	session, ok := a.session.(repository.RangeDiffSession)
	if !ok || !a.pushCanCompare() {
		return
	}
	a.closeRangeDiff()
	review := a.pushReview.review
	state := &a.rangeDiff
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	*state = rangeDiffState{open: true, loading: true, token: state.token + 1, cancel: cancel,
		shown: map[int]bool{}, authors: map[string]string{}}
	for _, commit := range review.Behind {
		state.authors[commit.Hash] = commit.AuthorName
	}
	token := state.token
	go func() {
		defer a.recoverBackground()
		pairs, err := session.RangeDiff(ctx, review.RemoteHead, review.Head)
		a.update(func() {
			if !state.open || state.token != token {
				return
			}
			state.loading = false
			switch {
			case errors.Is(err, repository.ErrRangeDiffTooLarge):
				state.err = tr("There are too many commits to compare one by one.")
			case errors.Is(err, context.Canceled):
			case err != nil:
				state.err = safeError(err)
			default:
				state.pairs = pairs
			}
		})
	}()
}

func (a *app) closeRangeDiff() {
	if a.rangeDiff.cancel != nil {
		a.rangeDiff.cancel()
		a.rangeDiff.cancel = nil
	}
	a.rangeDiff.open = false
}

func (a *app) rangeDiffModal() {
	state := &a.rangeDiff
	shown := func() bool { return state.open && a.pushReview.open }
	a.actionDialog(shown, 900, rangeDiffLabel, a.closeRangeDiff, func(panel, _ ui.Element) {
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr(rangeDiffLabel)).Style(s.FontSize(17), s.FontWeight(s.Bold))
				ui.Text(tr("What a force push does to each commit on the remote.")).Style(muted, smallText(1))
			})
			iconButton("Close comparison", "Escape", closeIcon, nil, a.closeRangeDiff)
		})
		ui.DynamicOn(live(func() [2]uint64 {
			ready := uint64(0)
			if !state.loading {
				ready = 1
			}
			return [2]uint64{state.token, ready}
		}), func(now [2]uint64) {
			switch {
			case now[1] == 0:
				ui.Row().Style(s.Justify(s.Center), s.Align(s.Center), s.Gap(10), s.Padding(30)).Children(func() {
					ui.Spinner().Label(tr("Searching Git…"))
					ui.Text(tr("Searching Git…")).Style(muted)
				})
			case state.err != "":
				ui.Text(state.err).Style(s.Padding(20, 0)).Selectable()
			default:
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(520), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for i, pair := range state.pairs {
							a.rangeDiffRow(i, pair)
						}
					})
				})
			}
		})
	})
}

// rangeDiffMark names what happens to a commit, with its color.
func rangeDiffMark(kind repository.RangeDiffKind) (string, s.Color) {
	switch kind {
	case repository.RangeDiffChanged:
		return "Changed", s.Hex("#a35200")
	case repository.RangeDiffDropped:
		return "Removed from remote", s.Hex("#c92a2a")
	case repository.RangeDiffAdded:
		return "New", s.Hex("#2b8a3e")
	}
	return "Unchanged", s.Hex("#5c6370")
}

func (a *app) rangeDiffRow(index int, pair repository.RangeDiffPair) {
	state := &a.rangeDiff
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Background(s.Palette.Surface),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			mark, color := rangeDiffMark(pair.Kind)
			pillBadge(tr(mark)).Style(s.Background(color), s.TextColor(s.Hex("#ffffff")), s.NoShrink(true))
			ui.Text(pair.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(pair.Subject)
			short := func(hash string) string { return hash[:min(len(hash), 7)] }
			hashes := short(pair.Old) + " → " + short(pair.New)
			switch {
			case pair.Old == "":
				hashes = short(pair.New)
			case pair.New == "":
				hashes = short(pair.Old)
				if author := state.authors[pair.Old]; author != "" {
					hashes += " · " + author
				}
			}
			ui.Text(hashes).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Font("monospace"), s.NoShrink(true))
			if pair.Kind == repository.RangeDiffChanged {
				dialogSecondaryButton(tr("Show difference")).Style(s.NoShrink(true)).
					OnClick(handler(func() { state.shown[index] = !state.shown[index] }))
			}
		})
		ui.Show(live(func() bool { return state.shown[index] }), func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				lines := strings.Split(strings.TrimRight(pair.Patch, "\n"), "\n")
				for i, line := range lines {
					if i == 200 {
						ui.Text("…").Style(smallText(1))
						break
					}
					style := []s.Attr{smallText(1), s.Font("monospace"), s.SingleLine(true)}
					switch {
					case strings.HasPrefix(line, "-"):
						style = append(style, s.TextColor(s.Palette.Danger))
					case strings.HasPrefix(line, "+"):
						style = append(style, s.TextColor(s.Palette.Success))
					case strings.HasPrefix(line, "@@") || strings.HasPrefix(line, " ##"):
						style = append(style, s.TextColor(s.Palette.TextMuted))
					}
					ui.Text(line).Style(style...)
				}
			})
		})
	})
}
