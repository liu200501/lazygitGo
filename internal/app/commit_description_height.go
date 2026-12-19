package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const commitDescriptionMaxAutoHeight = float32(320)

// commitDescriptionBandPadding is the room under a banded description.
const commitDescriptionBandPadding = float32(8)

// commitDescriptionFullscreenMaxHeight bounds the message in the maximized view.
const commitDescriptionFullscreenMaxHeight = float32(6000)

// commitDescriptionMeasurement is the natural height of one real commit
// message render. No Element is retained beyond the build that produced it.
type commitDescriptionMeasurement struct {
	height float32
	width  float32
}

func (m commitDescriptionMeasurement) valid() bool {
	return m.height > 0 && m.width > 0
}

func commitDescriptionAutomaticHeight(room float32, measured commitDescriptionMeasurement) float32 {
	maximum := commitDescriptionMaxAutoHeight
	if room > 0 {
		maximum = min(maximum, max(40, room*0.4))
	}
	minimum := min(commitMessageDefaultHeight, maximum)
	return min(max(measured.height, minimum), maximum)
}

// commitDescriptionView shows the message of the chosen commit, rendered or
// raw, and returns what measures it once it is laid out. banded continues the
// band of the commit's facts above it.
func (a *app) commitDescriptionView(chosen func() (repository.Commit, bool), state commitDetailViewState,
	scrollState *ui.ScrollState, banded bool) func() commitDescriptionMeasurement {
	message := state.message
	var measure func() commitDescriptionMeasurement
	type shown struct {
		hash, err, description string
		showLoading, loading   bool
		raw                    bool
	}
	ui.DynamicOn(live(func() shown {
		commit, _ := chosen()
		return shown{commit.Hash, message.error, message.message.Description,
			message.showLoading, message.loading, message.raw}
	}), func(now shown) {
		measure = nil
		muted := s.TextColor(s.Palette.TextMuted)
		switch {
		case now.showLoading:
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Loading the full commit message…"))
				ui.Text(tr("Loading the full commit message…")).Style(muted)
			})
		case now.loading:
		case now.err != "":
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(now.err)
				navButton(tr("Retry")).OnClick(handler(func() {
					if commit, ok := chosen(); ok {
						message.hash = ""
						state.requestMessage(commit)
					}
				}))
			})
		case now.description != "":
			// The maximized details scroll as a whole, so there the message takes
			// the height it needs rather than a viewport of its own.
			whole := scrollState != nil && scrollState == a.diffFullscreenMessageScroll
			column := ui.Column().Style(s.Width(s.Fill), s.Gap(4))
			if !whole {
				column.Style(s.Height(s.Fill), s.MinHeight(0))
			}
			padding := float32(0)
			if banded {
				padding = commitDescriptionBandPadding
				column.Style(s.Padding(0, 8, padding, 8), themed(func(t *ui.Theme) s.Attr {
					return s.Of(s.Radius(0, 0, t.Radius, t.Radius), s.Background(t.Text.Alpha(0.025)))
				}))
			}
			var header, document ui.Element
			column.Children(func() {
				header = ui.Row().Style(s.Align(s.Center), s.Gap(8))
				header.Children(func() {
					ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), muted, s.Grow(1))
					label, icon := tr("Show raw commit message"), fileCodeIcon
					if now.raw {
						label, icon = tr("Show rendered commit message"), fileDocIcon
					}
					flatIconButton(label, label, icon, 14, 3, nil, func() { message.raw = !message.raw })
				})
				var body ui.Element
				if whole {
					body = ui.Column().Style(s.Width(s.Fill), s.MaxHeight(commitDescriptionFullscreenMaxHeight))
				} else {
					view := ui.ScrollView()
					if scrollState != nil {
						scrollToTop(scrollState)
						view.TrackScroll(scrollState)
					}
					body = view.Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
				}
				body.Label(tr("Commit message")).Children(func() {
					if now.raw {
						document = ui.Text(now.description).Selectable().Style(s.Width(s.Fill))
						return
					}
					if message.markdown == nil {
						message.markdown = &markdown.Options{WrapCode: true}
					}
					document = markdown.View(now.description, message.markdown).Element
				})
			})
			headerSize, documentSize := header.Size(), document.Size()
			measure = func() commitDescriptionMeasurement {
				top, content := headerSize.Get(), documentSize.Get()
				if top.Height <= 0 || content.Height <= 0 {
					return commitDescriptionMeasurement{}
				}
				return commitDescriptionMeasurement{
					height: top.Height + 4 + content.Height + padding + commitDetailsPaneGap/2,
					width:  content.Width,
				}
			}
		}
	})
	return func() commitDescriptionMeasurement {
		if measure == nil {
			return commitDescriptionMeasurement{}
		}
		return measure()
	}
}

// commitDescriptionSplit keeps manual height changes by commit identity while
// allowing an untouched commit to pick its initial comfortable message size.
func (a *app) commitDescriptionSplit(chosen func() (repository.Commit, bool), state commitDetailViewState, filesAndDiff func()) ui.Element {
	message := state.message
	hash := func() string {
		commit, _ := chosen()
		return commit.Hash
	}
	var measure func() commitDescriptionMeasurement
	// applied is the height this view chose; another value is the user's drag.
	var applied float32
	appliedFor := ""
	if height := message.heightByCommit[ui.Untrack(hash)]; height > 0 {
		message.height = height
	}
	element := paneSplitVerticalReserve(&message.height, diffRegionMinHeight, commitDetailsPaneGap/2,
		func() { measure = a.commitDescriptionView(chosen, state, lazyScroll(&message.scroll), true) }, filesAndDiff)
	element.Style(s.Grow(1), s.MinHeight(0))
	room := element.Size()
	type wanted struct {
		hash   string
		height float32
		set    float32
	}
	ui.Watch(func() wanted {
		trackUI()
		now := wanted{hash: hash(), set: message.height}
		if measure != nil {
			if measured := measure(); measured.valid() {
				now.height = commitDescriptionAutomaticHeight(room.Get().Height, measured)
			}
		}
		return now
	}, func(now, _ wanted) {
		if now.hash != appliedFor {
			appliedFor, applied = now.hash, 0
			if custom := message.heightByCommit[now.hash]; custom > 0 {
				message.height, applied = custom, custom
				redraw()
				return
			}
		} else if applied != 0 && now.set != applied {
			if message.heightByCommit == nil {
				message.heightByCommit = make(map[string]float32)
			}
			message.heightByCommit[now.hash] = now.set
			applied = now.set
		}
		if message.heightByCommit[now.hash] > 0 || now.height <= 0 {
			return
		}
		if difference := now.height - message.height; difference > 0.5 || difference < -0.5 {
			message.height, applied = now.height, now.height
			redraw()
			return
		}
		// The size already fits: still the view's own, so a drag shows.
		applied = message.height
	})
	return element
}
