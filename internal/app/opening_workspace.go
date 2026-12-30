package app

import (
	"context"
	"math"
	"path/filepath"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type openingWorkspace struct {
	// plain is a folder known to hold no Git repository: it opens in the Editor,
	// so the placeholders show the Editor, not the pages of a repository.
	plain         bool
	root, restore string
	choice        int
	// started is when the open began. The placeholders wait out
	// openingSkeletonDelay from it, so a fast open never shows them. Zero
	// means no wait.
	started time.Time
}

const (
	// A small repository opens in less than this, and placeholders that
	// appear for a few frames only read as a flicker.
	openingSkeletonDelay = 150 * time.Millisecond
	openingSkeletonFade  = 100 * time.Millisecond
	// Once the placeholders are on screen they stay at least this long.
	openingSkeletonHold = 300 * time.Millisecond
)

// openingSkeletonProgress is how visible the placeholders are, from 0 while
// the open is still quick to 1 once they have faded in.
func openingSkeletonProgress(p *ui.Painter, started time.Time) float32 {
	if started.IsZero() {
		return 1
	}
	elapsed := p.Now().Sub(started)
	if elapsed >= openingSkeletonDelay+openingSkeletonFade || (elapsed >= openingSkeletonDelay && p.Preferences().ReduceMotion) {
		return 1
	}
	if elapsed < openingSkeletonDelay {
		// Nothing else repaints this pane, so ask to be drawn when they are due.
		p.RepaintAfter(openingSkeletonDelay - elapsed)
		return 0
	}
	p.AnimationFrameRate(30)
	return float32(elapsed-openingSkeletonDelay) / float32(openingSkeletonFade)
}

// openingSkeletonRemaining is how much longer a background read that has just
// finished should wait so that placeholders already on screen are not
// replaced at once. It is zero when they never appeared.
func openingSkeletonRemaining(started time.Time) time.Duration {
	elapsed := time.Since(started)
	if started.IsZero() || elapsed < openingSkeletonDelay {
		return 0
	}
	return max(0, openingSkeletonDelay+openingSkeletonHold-elapsed)
}

// waitOpeningSkeleton delays installing an opened repository, off the UI loop,
// while the placeholders have not been up for openingSkeletonHold.
func waitOpeningSkeleton(ctx context.Context, started time.Time) {
	if wait := openingSkeletonRemaining(started); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
}

// Follow the same precedence as installOpenedRepository. A click during
// loading takes priority over both the saved position and the default.
func (a *app) openingSection(p *openingWorkspace) int {
	if p.plain {
		return sectionCode
	}
	if p.choice != 0 {
		return p.choice - 1
	}
	if a.overviewCommitTarget.Hash != "" {
		return sectionHistory
	}
	if section := slices.Index(workspaceSectionIDs, p.restore); section >= 0 && a.sectionVisible(section) {
		return section
	}
	return a.repositoryStartSection()
}

func (a *app) openingHeader(preview *openingWorkspace) {
	islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Padding(3, 7))).Children(func() {
		ui.Text(filepath.Base(preview.root)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
		ui.Box().Style(s.Grow(1), s.Height(16), s.MinWidth(0)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
			progress := openingSkeletonProgress(p, preview.started)
			if progress == 0 {
				return
			}
			c := p.Theme().TextMuted.Alpha(.16 * progress)
			p.Fill(ui.Rect{X: r.X, Y: r.Y + 2, W: min(96, r.W/3), H: 12}, c, 6)
			for i := float32(1); i <= 5 && r.W > 150+i*30; i++ {
				p.Fill(ui.Rect{X: r.X + r.W - i*30, Y: r.Y, W: 16, H: 16}, c, 4)
			}
		}))
		iconButton("Cancel", "Cancel (Escape) — stop opening and go back to the picker", closeIcon, nil, a.cancelLoading)
	})
}

func (a *app) openingWorkspaceView(preview *openingWorkspace) {
	ui.DynamicOn(func() int { trackUI(); return a.openingSection(preview) }, func(section int) {
		if section == sectionOverview {
			a.openingOverview(preview)
			return
		}
		split, paired := openingSplits[section]
		if !paired {
			islandCard(ui.Box().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0))).Label(tr("Opening repository")).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
				drawOpeningSkeleton(p, r, section, preview.started)
			}))
			return
		}
		// Two cards side by side, as the real page has.
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
			islandCard(ui.Box().Style(s.Width(split.width), s.Shrink(1), s.MinWidth(160), s.MinHeight(0))).Label(tr("Opening repository")).
				Draw(safeDraw(func(p *ui.Painter, r ui.Rect) { drawSkeletonPane(p, r, preview.started, split.left) }))
			islandCard(ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0))).
				Draw(safeDraw(func(p *ui.Painter, r ui.Rect) { drawSkeletonPane(p, r, preview.started, split.right) }))
		})
	})
}

// skeletonCardShown, set by tests, learns where each placeholder card is.
var skeletonCardShown func(kind overviewSkeleton, r ui.Rect)

// The least heights of the Overview's cards that have none of their own, as
// their content usually makes them.
const (
	skelTileHeight   = 148
	skelRecentHeight = 40 + cockpitRecentRows*38
)

// openingOverview lays its placeholders out by the rules of cockpitView and
// cockpitCards: the cards share what height the window has left the same way,
// so that nothing moves as the real ones take their places.
func (a *app) openingOverview(preview *openingWorkspace) {
	root := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0),
		s.Dynamic(func() s.Attr { return s.Padding(0, 0, cardGap(), 0) }))
	size := root.Size()
	root.Children(func() {
		scroll := ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Label(tr("Opening repository"))
		viewport := scroll.Size()
		scroll.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(0),
				s.Dynamic(func() s.Attr { return s.MinHeight(viewport.Get().Height) })).Children(func() {
				ui.DynamicOn(func() cockpitPageKey { return a.cockpitPageKey(size.Get().Width) }, func(key cockpitPageKey) {
					openingOverviewCards(key, preview.started)
				})
			})
		})
	})
}

func openingOverviewCards(key cockpitPageKey, started time.Time) {
	card := func(kind overviewSkeleton, attrs ...s.Attr) {
		// The cards' own padding, which counts as they share the height.
		islandCard(ui.Box().Style(s.MinWidth(0), s.Padding(7, 10)).Style(attrs...)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
			if skeletonCardShown != nil {
				skeletonCardShown(kind, r)
			}
			drawOverviewSkeleton(p, r, kind, started)
		}))
	}
	// One across the page, which takes a share of the height left over or keeps
	// its own.
	across := func(kind overviewSkeleton, height float32, grows bool) {
		attrs := []s.Attr{s.Width(s.Fill), s.MinHeight(height), s.NoShrink(true)}
		if grows {
			attrs = append(attrs, s.Grow(1))
		}
		card(kind, attrs...)
	}
	beside := func(kind overviewSkeleton, share float32) { card(kind, s.Width(0), s.Grow(share)) }

	across(skelContributors, cockpitContributorsMinHeight, key.wide)
	if key.wider {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(cockpitActivityRowMinHeight), s.Grow(1), s.NoShrink(true),
			s.Align(s.Stretch)).Children(func() {
			beside(skelHeatmap, 2)
			beside(skelLanguages, 1)
		})
	} else {
		across(skelHeatmap, cockpitActivityRowMinHeight, false)
		across(skelLanguages, cockpitActivityRowMinHeight, false)
	}
	if key.wide {
		ui.Box().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(2), s.NoShrink(true),
			s.Columns(s.Repeat(1, s.Fr(1))), s.Rows(s.Repeat(2, s.Fr(1)))).Children(func() {
			for _, pair := range [2][2]overviewSkeleton{{skelWorkingTree, skelCommits}, {skelBranches, skelCollaboration}} {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(skelTileHeight), s.Align(s.Stretch)).Children(func() {
					beside(pair[0], 1)
					beside(pair[1], 1)
				})
			}
		})
	} else {
		across(skelWorkingTree, skelTileHeight, false)
		across(skelCommits, skelTileHeight, true)
		across(skelBranches, skelTileHeight, true)
		across(skelCollaboration, skelTileHeight, true)
	}
	across(skelRecent, skelRecentHeight, true)
}

type overviewSkeleton int

// One per Overview card, in the order the real page shows them.
const (
	skelContributors overviewSkeleton = iota
	skelHeatmap
	skelLanguages
	skelWorkingTree
	skelCommits
	skelBranches
	skelCollaboration
	skelRecent
)

// skeletonCanvas draws grey placeholders inside one card. Everything fades in
// with the opening progress and breathes unless motion is reduced.
type skeletonCanvas struct {
	p        *ui.Painter
	r        ui.Rect
	w, h     float32
	padX     float32
	padY     float32
	progress float32
	motion   bool
	phase    float64
	muted    s.Color
}

func newSkeletonCanvas(p *ui.Painter, r ui.Rect, started time.Time, padX, padY float32) (*skeletonCanvas, bool) {
	c := &skeletonCanvas{p: p, r: r, padX: padX, padY: padY, w: r.W - 2*padX, h: r.H - 2*padY}
	if c.w < 60 || c.h < 24 {
		return nil, false
	}
	if c.progress = openingSkeletonProgress(p, started); c.progress == 0 {
		return nil, false
	}
	c.motion = !p.Preferences().ReduceMotion
	c.phase = float64(p.Now().UnixMilli()%1800) * 2 * math.Pi / 1800
	if c.motion {
		p.AnimationFrameRate(24)
	}
	c.muted = p.Theme().TextMuted
	return c, true
}

func (c *skeletonCanvas) fill(x, y, width, height, radius float32, col s.Color) {
	width = min(width, c.w-x)
	height = min(height, c.h-y)
	if width <= 0 || height <= 0 {
		return
	}
	c.p.Fill(ui.Rect{X: c.r.X + c.padX + x, Y: c.r.Y + c.padY + y, W: width, H: height}, col.Alpha(c.progress), radius)
}

// block is a breathing bar.
func (c *skeletonCanvas) block(x, y, width, height float32) {
	alpha := float32(.16)
	if c.motion {
		alpha += .045 * float32(math.Sin(c.phase-float64(x+y)*.006))
	}
	c.fill(x, y, width, height, min(4, height/2), c.muted.Alpha(alpha))
}

// surface is a quiet panel such as a field or a tile.
func (c *skeletonCanvas) surface(x, y, width, height float32) {
	c.fill(x, y, width, height, 8, c.muted.Alpha(.08))
}

func (c *skeletonCanvas) circle(x, y, d float32) { c.fill(x, y, d, d, d/2, c.muted.Alpha(.16)) }

// title is the icon and title every pane starts with, and the controls at its
// right end.
func (c *skeletonCanvas) title(titleWidth float32, controls int) {
	c.fill(0, 0, 18, 18, 5, c.p.Theme().Accent.Alpha(.14))
	c.block(26, 3, titleWidth, 12)
	for i := range controls {
		c.fill(c.w-float32(i+1)*30+6, -3, 24, 24, 6, c.muted.Alpha(.1))
	}
}

var skeletonFractions = [...]float32{.82, .6, .72, .5, .66, .44, .58, .7}

// listRows is a short column of rows, each a leading mark and one bar. A tree
// indents some of them.
func (c *skeletonCanvas) listRows(x, y, width float32, count int, tree bool) {
	for i := 0; i < count; i++ {
		top := y + float32(i)*34
		if top+14 > c.h {
			return
		}
		indent := float32(0)
		if tree {
			indent = float32([...]int{0, 1, 1, 2, 0, 1, 1}[i%7]) * 16
			c.fill(x+indent, top+1, 12, 12, 3, c.muted.Alpha(.16))
		} else {
			c.circle(x, top, 14)
		}
		mark := indent + 24
		c.block(x+mark, top+2, max(30, (width-mark)*skeletonFractions[i%len(skeletonFractions)]), 10)
	}
}

// diffRows is a few lines of a diff or of code: a line number and a bar, with
// two runs tinted as added and removed when tinted is set.
func (c *skeletonCanvas) diffRows(x, y, width float32, count int, tinted bool) {
	for i := 0; i < count; i++ {
		top := y + float32(i)*26
		if top+10 > c.h {
			return
		}
		if tinted {
			switch i {
			case 2, 3:
				c.fill(x-6, top-6, width+12, 22, 0, c.p.Theme().Success.Alpha(.13))
			case 6:
				c.fill(x-6, top-6, width+12, 22, 0, c.p.Theme().Danger.Alpha(.13))
			}
		}
		c.block(x, top, 22, 10)
		indent := float32(i%3) * 18
		c.block(x+40+indent, top, max(40, (width-40-indent)*skeletonFractions[(i+3)%len(skeletonFractions)]), 10)
	}
}

type skeletonPane int

const (
	skelPaneTree skeletonPane = iota
	skelPaneList
	skelPaneDiff
	skelPaneDetail
	skelPaneEditor
)

// drawSkeletonPane paints one side of a split page: a tree or a list on the
// left, or the diff, detail or editor beside it.
func drawSkeletonPane(p *ui.Painter, r ui.Rect, started time.Time, pane skeletonPane) {
	c, ok := newSkeletonCanvas(p, r, started, 16, 14)
	if !ok {
		return
	}
	switch pane {
	case skelPaneTree:
		c.title(110, 2)
		c.listRows(0, 44, c.w, 6, true)
	case skelPaneList:
		c.title(110, 2)
		c.surface(0, 34, c.w, 28)
		c.listRows(0, 82, c.w, 7, false)
	case skelPaneDiff:
		c.block(0, 2, c.w*.4, 14)
		c.block(0, 26, c.w*.2, 9)
		c.diffRows(0, 62, c.w, 9, true)
	case skelPaneDetail:
		c.block(0, 2, c.w*.5, 16)
		c.block(0, 30, c.w*.3, 10)
		c.listRows(0, 70, c.w, 4, false)
	case skelPaneEditor:
		c.surface(0, 0, 120, 28)
		c.diffRows(0, 52, c.w, 9, false)
	}
}

// openingSplits are the left and right pane of each section laid out as two cards,
// and the left card's width. Sections that are one card are not here.
var openingSplits = map[int]struct {
	left, right skeletonPane
	width       float32
}{
	sectionChanges:      {skelPaneTree, skelPaneDiff, 450},
	sectionCode:         {skelPaneTree, skelPaneEditor, 280},
	sectionHistory:      {skelPaneList, skelPaneDetail, 450},
	sectionGraph:        {skelPaneList, skelPaneDetail, 450},
	sectionReflog:       {skelPaneList, skelPaneDetail, 450},
	sectionJournal:      {skelPaneList, skelPaneDiff, 450},
	sectionBranches:     {skelPaneList, skelPaneDetail, 450},
	sectionStash:        {skelPaneList, skelPaneDiff, 450},
	sectionTags:         {skelPaneList, skelPaneDetail, 450},
	sectionWorktrees:    {skelPaneList, skelPaneDetail, 450},
	sectionSubmodules:   {skelPaneList, skelPaneDetail, 450},
	sectionPullRequests: {skelPaneList, skelPaneDetail, 480},
	sectionIssues:       {skelPaneList, skelPaneDetail, 420},
}

// drawOpeningSkeleton paints a section that is a single card.
func drawOpeningSkeleton(p *ui.Painter, r ui.Rect, section int, started time.Time) {
	c, ok := newSkeletonCanvas(p, r, started, 16, 14)
	if !ok {
		return
	}
	switch section {
	case sectionTerminal:
		c.block(0, 4, c.w*.33, 12)
		c.block(0, 30, 9, 16)
	case sectionCompare:
		// The title with its mode tabs, the two ref fields with a swap and a
		// compare button, then the changed files beside their diff.
		c.title(100, 0)
		c.surface(150, -2, 150, 24)
		half := (c.w - 150) / 2
		c.surface(0, 40, half, 34)
		c.fill(half+8, 44, 26, 26, 6, c.muted.Alpha(.1))
		c.surface(half+42, 40, half, 34)
		c.fill(c.w-90, 40, 90, 34, 8, c.p.Theme().Accent.Alpha(.18))
		left := min(300, c.w*.3)
		c.listRows(0, 100, left, 5, true)
		c.diffRows(left+32, 104, c.w-left-32, 7, true)
	}
}

// drawOverviewSkeleton paints the shape of one Overview card's real content:
// the icon, title and controls row, then the same arrangement the card has
// once loaded, drawn as a few grey blocks.
func drawOverviewSkeleton(p *ui.Painter, r ui.Rect, kind overviewSkeleton, started time.Time) {
	c, ok := newSkeletonCanvas(p, r, started, 14, 9)
	if !ok {
		return
	}
	w, h := c.w, c.h
	block, surface, circle, fill, muted := c.block, c.surface, c.circle, c.fill, c.muted

	fill(0, 0, 20, 20, 6, p.Theme().Accent.Alpha(.14))
	block(28, 4, 64, 12)
	controls := map[overviewSkeleton][]float32{
		skelContributors:  {40, 96, 120, 64},
		skelHeatmap:       {52, 120, 52},
		skelWorkingTree:   {52, 30},
		skelCommits:       {60, 56},
		skelBranches:      {30},
		skelCollaboration: {30, 30},
	}[kind]
	right := w
	for _, width := range controls {
		right -= width
		fill(right, 0, width, 22, 6, muted.Alpha(.1))
		right -= 8
	}

	switch kind {
	case skelContributors:
		half := w * .5
		if w < 560 {
			half = w
		}
		// Left: the total, two chips and the daily bars.
		block(0, 34, 58, 24)
		block(66, 42, 92, 10)
		fill(0, 66, 96, 20, 10, muted.Alpha(.12))
		fill(104, 66, 120, 20, 10, muted.Alpha(.12))
		top, base := float32(98), h-8
		bars := [...]float32{.92, .74, .5, .86, .6, .46, .34, .5, .28, .16, .1}
		const gap = 8
		bw := min(36, (half-24-gap*float32(len(bars)-1))/float32(len(bars)))
		for i, f := range bars {
			bh := max(4, (base-top)*f)
			fill(float32(i)*(bw+gap), base-bh, bw, bh, 3, muted.Alpha(.16))
		}
		if w < 560 {
			break
		}
		// Right: the heading and a 2x2 grid of contributor tiles.
		fill(half, 8, 1, h-16, 0, muted.Alpha(.1))
		rx := half + 14
		rw := w - rx
		block(rx, 34, min(rw*.7, 360), 12)
		cw, ch := (rw-8)/2, (h-60)/2-4
		for i := range 4 {
			x, y := rx+float32(i%2)*(cw+8), 58+float32(i/2)*(ch+8)
			surface(x, y, cw, ch)
			circle(x+14, y+ch/2-18, 36)
			block(x+60, y+ch/2-12, max(20, min(120, cw-140)), 11)
			block(x+60, y+ch/2+6, max(20, min(90, cw-140)), 8)
			block(x+cw-58, y+ch/2-12, 40, 20)
		}
	case skelHeatmap:
		// The grid is one quiet panel with a few month labels above and the
		// summary chips under it, not 371 cells.
		for i := range 4 {
			block(60+float32(i)*w*.22, 34, 28, 9)
		}
		surface(52, 54, w-60, h-54-40)
		for i := range 3 {
			block(0, 62+float32(i)*34, 34, 9)
		}
		chipX := float32(0)
		for _, width := range [...]float32{156, 104, 150} {
			fill(chipX, h-26, width, 22, 11, muted.Alpha(.1))
			chipX += width + 8
		}
	case skelLanguages:
		// A donut and a short legend.
		d := min(h-52, w*.34)
		var ring ui.Path
		ring.Circle(c.r.X+c.padX+d/2+4, c.r.Y+c.padY+36+d/2, d/2-d*.1)
		p.StrokePath(&ring, d*.2, muted.Alpha(.14*c.progress))
		lx := d + 36
		for i := range 5 {
			y := 38 + float32(i)*max(18, min(26, (h-52)/5))
			fill(lx, y+1, 10, 10, 5, muted.Alpha(.2))
			block(lx+20, y, 50+float32((i*37)%40), 10)
		}
	case skelWorkingTree:
		// A big count, and three rows beside it.
		block(w*.12, 44, 56, 30)
		block(w*.12-6, 84, 90, 10)
		for i := range 3 {
			y := 38 + float32(i)*30
			block(w*.4, y, 70, 10)
			block(w*.4+100, y-2, w*.5*(1-.3*float32(i)), 14)
		}
	case skelCommits:
		// Each entry: a glyph, a subject and a dimmer line below it.
		for i, f := range [...]float32{.86, .8, .5} {
			y := 34 + float32(i)*(h-36)/3
			circle(0, y+6, 16)
			block(28, y, (w-28)*f, 11)
			block(28, y+16, min(220, w*.4), 9)
		}
	case skelBranches:
		// A centred notice.
		fill(w/2-120, h/2-4, 14, 14, 7, muted.Alpha(.16))
		block(w/2-98, h/2-2, 190, 11)
	case skelCollaboration:
		// Two counters and a label.
		fill(w/2-130, h/2-22, 120, 32, 8, muted.Alpha(.1))
		fill(w/2+4, h/2-22, 140, 32, 8, muted.Alpha(.1))
		block(w/2-40, h/2+22, 80, 9)
	case skelRecent:
		for i := range cockpitRecentRows {
			y := 36 + float32(i)*38
			if y+24 > h {
				break
			}
			fill(0, y, 22, 22, 6, muted.Alpha(.16))
			block(34, y+1, min(200, w*.3), 10)
			block(34, y+15, min(320, w*.5), 8)
		}
	}
}
