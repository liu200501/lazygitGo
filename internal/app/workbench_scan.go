package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type workbenchScan struct {
	root       string
	busy, done bool
	// choosing is the folder picker being open.
	choosing          bool
	cancel            context.CancelFunc
	problem           string
	skipped, existing int
	// read counts the folders looked into so far.
	read    int64
	counted map[string]bool
	choices []*scanChoice
}

type scanChoice struct {
	id, path string
	selected bool
}

func (w *workbenchState) closeScan() {
	if w.scan != nil && w.scan.cancel != nil {
		w.scan.cancel()
	}
	w.scan = nil
}

func (a *app) startWorkbenchScan(w *workbenchState, scan *workbenchScan, browse bool) {
	if scan.busy || scan.choosing {
		return
	}
	if browse {
		// The scan starts once a folder is chosen, not while the picker is open.
		scan.choosing = true
		opts := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Scan folder"), ButtonLabel: tr("Scan"), Directory: true}
		go func() {
			defer a.recoverBackground()
			paths, err := chooseRepositoryFolder(opts)
			a.update(func() {
				if a.workbench != w || w.scan != scan {
					return
				}
				scan.choosing = false
				if err != nil {
					scan.problem = err.Error()
					return
				}
				if len(paths) > 0 {
					scan.root = paths[0]
					a.startWorkbenchScan(w, scan, false)
				}
			})
		}()
		return
	}
	root := strings.TrimSpace(scan.root)
	if root == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	*scan = workbenchScan{root: root, busy: true, cancel: cancel}
	git := w.git
	var scanned atomic.Int64
	// Collect Git callbacks off the UI thread. Publish one batch per tick,
	// even if hundreds of candidates arrive between frames.
	var mu sync.Mutex
	var pending []workbench.Repo
	found := func(r workbench.Repo) {
		mu.Lock()
		pending = append(pending, r)
		mu.Unlock()
	}
	go func() {
		defer a.recoverBackground()
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				n := scanned.Load()
				mu.Lock()
				batch := pending
				pending = nil
				mu.Unlock()
				a.update(func() {
					if a.workbench == w && w.scan == scan && ctx.Err() == nil {
						scan.read = n
						if len(batch) > 0 {
							scan.merge(w, batch)
						}
					}
				})
			}
		}
	}()
	go func() {
		defer a.recoverBackground()
		defer cancel()
		result, err := git.DiscoverWith(ctx, root, workbench.DiscoverOptions{Found: found, Scanned: &scanned})
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.workbench != w || w.scan != scan {
				return
			}
			scan.busy = false
			if err != nil {
				scan.problem = err.Error()
				return
			}
			scan.root = result.Root
			scan.done = true
			scan.skipped = result.Skipped
			scan.read = scanned.Load()
			// What the scan settled on, in case a repository was reported under a
			// linked worktree first.
			scan.merge(w, result.Repos)
		})
	}()
}

// merge keeps checkbox bindings and user selections across batches and
// replaces a linked checkout with the primary path when one turns up.
func (scan *workbenchScan) merge(w *workbenchState, repos []workbench.Repo) {
	w.indexPaths()
	known := make(map[string]bool, len(w.repos))
	for _, r := range w.repos {
		known[r.ID] = true
	}
	removed := make(map[string]bool, len(w.config.Removed))
	for _, path := range w.config.Removed {
		removed[path] = true
	}
	if scan.counted == nil {
		scan.counted = map[string]bool{}
	}
	byID := make(map[string]*scanChoice, len(scan.choices)+len(repos))
	for _, c := range scan.choices {
		byID[c.id] = c
	}
	for _, r := range repos {
		_, listed := w.pathIdx[r.Path]
		if listed || known[r.ID] {
			scan.counted[r.ID] = true
			delete(byID, r.ID)
			continue
		}
		if scan.counted[r.ID] {
			continue
		}
		if c := byID[r.ID]; c != nil {
			if c.path != r.Path && removed[r.Path] {
				c.selected = false
			}
			c.path = r.Path
		} else {
			byID[r.ID] = &scanChoice{id: r.ID, path: r.Path, selected: !removed[r.Path]}
		}
	}
	scan.existing = len(scan.counted)
	scan.choices = scan.choices[:0]
	for _, c := range byID {
		scan.choices = append(scan.choices, c)
	}
	slices.SortFunc(scan.choices, func(a, b *scanChoice) int { return strings.Compare(a.path, b.path) })
}

func (scan *workbenchScan) selected() int {
	n := 0
	for _, choice := range scan.choices {
		if choice.selected {
			n++
		}
	}
	return n
}

func (a *app) workbenchScanDialog(w *workbenchState) {
	a.actionDialog(func() bool { return w.scan != nil }, 780, "Scan repositories", w.closeScan, func(panel, back ui.Element) {
		scan := w.scan
		// Tall from the start, so the results have room as they come in.
		panel.Style(s.Height(s.Percent(80)), s.MinHeight(420))
		a.dialogHeader(searchIcon, tr("Scan folder"), func() string { return tr("Find Git repositories in this folder and its subfolders.") }, "Close scan", w.closeScan)
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			submit := func() { a.startWorkbenchScan(w, scan, false) }
			input := textInput(bind(&scan.root)).Placeholder(tr("Enter a folder path")).OnSubmit(handler(submit)).OnChange(handler(func() { scan.done = false; scan.choices = nil; scan.problem = "" }))
			recordedField(input.Element).Label(tr("Folder path")).Disabled(live(func() bool { return scan.busy })).Style(s.Grow(1), s.MinWidth(0)).AutoFocus()
			iconTextButtonState("Browse", "Choose a folder to scan", folderIcon, false, func() bool { return scan.busy || scan.choosing }, func() { a.startWorkbenchScan(w, scan, true) })
			iconTextButtonState("Scan", "Scan this folder and its subfolders", searchIcon, false, func() bool { return scan.busy || strings.TrimSpace(scan.root) == "" }, submit)
		})
		ui.Show(live(func() bool { return scan.busy }), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner()
				ui.Text(live(func() string {
					return trf("Searching for repositories… %d folders read, %d found", scan.read, len(scan.choices)+scan.existing)
				}))
			})
		})
		ui.Show(live(func() bool { return scan.problem != "" }), func() {
			ui.Text(live(func() string { return scan.problem })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Show(live(func() bool { return scan.done || len(scan.choices) > 0 }), func() {
			ui.Text(live(func() string {
				return trf("New repositories: %d   ·   Already in Workbench: %d   ·   Skipped: %d", len(scan.choices), scan.existing, scan.skipped)
			})).Style(s.TextColor(s.Palette.TextMuted))
			if len(scan.choices) == 0 {
				return
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Checkbox(bindFunc(func() bool { return scan.selected() == len(scan.choices) }, func(v bool) {
					for _, c := range scan.choices {
						c.selected = v
					}
				}), tr("Select all"))
				ui.Box().Style(s.Grow(1))
				ui.Text(live(func() string { return trf("%d selected", scan.selected()) })).Style(smallText(1), s.TextColor(s.Palette.TextMuted))

			})
			ui.List(live(func() []*scanChoice { return scan.choices }), func(c *scanChoice) string { return c.path }, func(c *scanChoice, _ ui.ListRow) {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(6, 4)).Children(func() {
					ui.Checkbox(bind(&c.selected), filepath.Base(c.path))
					ui.Text(c.path).Style(s.SingleLine(true), s.MinWidth(0), smallText(1), s.TextColor(s.Palette.TextMuted)).TooltipTruncated()
				})
			}).Style(s.MinHeight(0), s.Grow(1))
		})
		ui.Show(live(func() bool { return len(scan.choices) == 0 }), func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
				ui.Text(live(func() string {
					switch {
					case scan.busy:
						return tr("No repositories yet")
					case scan.done:
						return tr("No new repositories found")
					}
					return tr("No repositories yet")
				})).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.Show(live(func() bool { return !scan.busy && !scan.done }), func() {
					ui.Text(tr("Choose a folder, then scan it.")).Style(smallText(1), s.TextColor(s.Palette.TextMuted.Alpha(.7)))
				})
			})
		})
		wbRule()
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.NoShrink(true), s.Gap(10)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(w.closeScan))
			ui.Show(live(func() bool { return len(scan.choices) > 0 }), func() {
				navPrimaryButton(tr("Add")).Label(tr("Add selected")).Tooltip(tr("Add selected repositories to Workbench")).Disabled(liveBool(func() bool { return scan.selected() == 0 })).OnClick(handler(func() {
					var paths []string
					for _, c := range scan.choices {
						if c.selected {
							paths = append(paths, c.path)
						}
					}
					w.closeScan()
					w.mem.view, w.mem.query, w.mem.repoScope = 0, "", ""
					a.addWorkbenchPaths(w, paths)
				}))
			})
		})
	})
}
