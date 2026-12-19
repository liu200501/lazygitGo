package app

import (
	"context"
	"errors"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// newOverview opens the dialog for an additional Overview.
func (a *app) newOverview() { a.beginOverviewSetup(true) }

func (a *app) beginOverviewSetup(isNew bool) {
	o := a.setupHost()
	if o == nil {
		return
	}
	local, _ := a.followableRecents()
	setup := &o.setup
	o.setupVersion++
	*setup = overviewSetup{open: true, isNew: isNew, selected: map[string]bool{}, names: map[string]string{}}
	if isNew {
		name := tr("New overview")
		if len(o.config.Overviews) == 0 {
			name = tr("My repositories")
		}
		setup.name = uniqueOverviewName(o.config.Overviews, name, "")
		if len(o.config.Overviews) == 0 {
			// The first time: start with the most recent few ticked, so the
			// common case is one click on the confirm button.
			for i, repo := range local {
				if i >= 5 {
					break
				}
				setup.selected[repo.Path] = true
			}
		}
		return
	}
	def := o.cur()
	setup.name = def.Name
	known := make(map[string]string, len(local))
	for _, repo := range local {
		known[cleanRepoPath(repo.Path)] = repo.Path
	}
	var unmatched []string
	for _, repo := range def.Repos {
		path := repo.Path
		if recent := known[cleanRepoPath(path)]; recent != "" {
			path = recent
			setup.selected[path] = true
		} else {
			setup.custom = append(setup.custom, path)
			unmatched = append(unmatched, path)
		}
		if repo.Name != "" && setup.names[path] == "" {
			setup.names[path] = repo.Name
		}
	}
	if len(unmatched) > 0 && len(known) > 0 && a.opener != nil {
		a.matchOverviewRecentRoots(o, known, unmatched)
	}
}

func (a *app) matchOverviewRecentRoots(o *overviewState, known map[string]string, unmatched []string) {
	o.setup.resolving = true
	version, opener := o.setupVersion, a.opener
	go func() {
		defer a.recoverBackground()
		matches := make(map[string]string)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, path := range unmatched {
			if root, err := openOverviewWorkspaceRoot(ctx, opener, path); err == nil {
				matches[path] = known[root]
			}
		}
		a.update(func() {
			if a.setupHost() != o || o.setupVersion != version {
				return
			}
			setup := &o.setup
			setup.resolving = false
			kept := setup.custom[:0]
			for _, path := range setup.custom {
				recent := matches[path]
				if recent == "" {
					kept = append(kept, path)
					continue
				}
				setup.selected[recent] = true
				if setup.names[recent] == "" {
					setup.names[recent] = setup.names[path]
				}
			}
			setup.custom = kept
		})
	}()
}

func (a *app) closeOverviewSetup() {
	if o := a.setupHost(); o != nil {
		o.setupVersion++
		o.setup = overviewSetup{}
		if o == a.pickerEdit {
			a.pickerEdit = nil
		}
	}
}

// setupHost owns the setup dialog: the Overview tab's state, or on the home page
// the throwaway state the picker's Edit button opens it with.
func (a *app) setupHost() *overviewState {
	if a.overview != nil {
		return a.overview
	}
	return a.pickerEdit
}

// newOverviewFromPicker opens the setup dialog for an additional Overview
// without opening the Overview page; the new one is added to the picker's list.
func (a *app) newOverviewFromPicker() {
	o := newOverviewState()
	o.config = loadOverviewConfig(a.dataDir())
	a.pickerEdit = o
	a.beginOverviewSetup(true)
}

// editOverviewFromPicker opens the setup dialog for one saved Overview without
// leaving the picker or opening the Overview page.
func (a *app) editOverviewFromPicker(id string) {
	config := loadOverviewConfig(a.dataDir())
	if config.byID(id) == nil {
		return
	}
	o := newOverviewState()
	o.config = config
	o.config.Active = id
	a.pickerEdit = o
	a.beginOverviewSetup(false)
}

// applyOverviewSetup stores the draft: a new Overview, or the changes to the
// one on show, and reads it.
func (a *app) applyOverviewSetup() {
	o := a.setupHost()
	if o == nil || !o.setup.open || o.setup.resolving {
		return
	}
	local, _ := a.followableRecents()
	var repos []overviewRepo
	for _, repo := range local {
		if o.setup.selected[repo.Path] {
			repos = append(repos, overviewRepo{Path: repo.Path, Name: o.setup.names[repo.Path]})
		}
	}
	for _, path := range o.setup.custom {
		repos = append(repos, overviewRepo{Path: path, Name: o.setup.names[path], Custom: true})
	}
	repos = normalizeOverviewRepos(repos)
	// Editing the list of repositories keeps the colors the user gave them.
	if def := o.cur(); def != nil && !o.setup.isNew {
		for i := range repos {
			for _, before := range def.Repos {
				if before.Path == repos[i].Path {
					repos[i].Color = before.Color
				}
			}
		}
	}
	isNew := o.setup.isNew
	name := cleanOverviewName(o.setup.name)
	if name == "" {
		name = tr("Overview")
	}
	exceptID := ""
	if !o.setup.isNew {
		if def := o.cur(); def != nil {
			exceptID = def.ID
		}
	}
	// Other tabs and the picker may have added or renamed Overviews since this
	// one loaded, so the check reads the file.
	if overviewNameTaken(loadOverviewConfig(a.dataDir()).Overviews, name, exceptID) {
		o.setup.err = trf("An Overview named \"%s\" already exists. Choose a different name.", name)
		return
	}
	if o.setup.isNew {
		id := newOverviewID(o.config.Overviews)
		o.config.Overviews = append(o.config.Overviews, overviewDef{
			ID: id, Name: name, Repos: repos, Days: overviewRanges[overviewDefaultRange],
		})
		o.config.Active = id
		o.syncRange()
	} else if def := o.cur(); def != nil {
		def.Name = name
		def.Repos = repos
	}
	o.filter, o.query = "", ""
	if o == a.pickerEdit {
		// Only the saved list changes; the picker's own choice of Overview stays.
		created := ""
		if isNew {
			created = o.config.Active
		}
		o.config.Active = a.overviewPicker.config.Active
		_ = saveOverviewConfig(a.dataDir(), o.config)
		a.overviewPicker.config = o.config
		a.overviewPicker.open = true
		a.closeOverviewSetup()
		if created != "" {
			// A new Overview opens on its own page; edits stay in the list.
			a.chooseOverview(created, overviewShow)
		}
		return
	}
	if def := o.cur(); def != nil {
		if saved, err := saveOverviewDef(a.dataDir(), *def, isNew); err == nil {
			o.config = saved
		}
	}
	a.closeOverviewSetup()
	a.reloadOverview()
}

func (o *overviewState) selectedCount() int {
	count := len(o.setup.custom)
	for _, on := range o.setup.selected {
		if on {
			count++
		}
	}
	return count
}

// addOverviewFolder asks for a folder, checks it is a Git repository, and adds
// it to the draft. Opening it is the check: it is the same test the picker
// applies, so a folder accepted here is one a tab can open later.
func (a *app) addOverviewFolder() {
	o := a.setupHost()
	if o == nil || o.setup.resolving || o.setup.checking || a.opener == nil {
		return
	}
	o.setup.checking = true
	o.setup.err = ""
	opener := a.opener
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Add a repository folder"),
		ButtonLabel: tr("Add"),
		Directory:   true,
	}
	version := o.setupVersion
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		path := ""
		if err == nil && len(paths) > 0 {
			path = cleanRepoPath(paths[0])
			root, openErr := openOverviewWorkspaceRoot(context.Background(), opener, path)
			if openErr == nil {
				path = root
			}
			err = openErr
		}
		a.update(func() {
			if a.setupHost() != o || version != o.setupVersion || !o.setup.open {
				return
			}
			o.setup.checking = false
			switch {
			case path == "" && err == nil:
				// The chooser was cancelled.
			case errors.Is(err, repository.ErrNotRepository):
				o.setup.err = trf("%s is not a Git repository", repoName(path))
			case err != nil:
				o.setup.err = safeError(err)
			default:
				a.addOverviewDraftPath(path)
			}
		})
	}()
}

func openOverviewWorkspaceRoot(ctx context.Context, opener repositoryOpener, path string) (string, error) {
	session, err := opener.Open(ctx, path)
	if err != nil {
		return "", err
	}
	defer closeRepositorySession(session)
	if location := openedLocation(session, repository.Snapshot{Root: path}, path); location.Valid() {
		return cleanRepoPath(location.String()), nil
	}
	return cleanRepoPath(path), nil
}

// addOverviewDraftPath adds a folder to the draft: ticking it when it is one of
// the recent repositories, listing it under added folders otherwise.
func (a *app) addOverviewDraftPath(path string) {
	o := a.setupHost()
	local, _ := a.followableRecents()
	for _, repo := range local {
		if cleanRepoPath(repo.Path) == path {
			o.setup.selected[repo.Path] = true
			return
		}
	}
	for _, existing := range o.setup.custom {
		if existing == path {
			return
		}
	}
	o.setup.custom = append(o.setup.custom, path)
}

// ---- Page ------------------------------------------------------------------

func (a *app) overviewView() {
	// The same floating islands the repository page uses: a header bar, then
	// the content card, on the window's backdrop. Another Overview chosen is
	// another state, and the page is made anew for it.
	ui.DynamicOn(live(func() *overviewState { return a.overview }), func(o *overviewState) {
		if o == nil {
			return
		}
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) })).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(islandGap/2)).Children(func() {
				a.overviewHeader(o)
				// Two island cards with a draggable divider between them, as the
				// repository page's lists and details have.
				o.sidebarW = min(max(o.sidebarW, overviewSidebarMinWidth), overviewSidebarMaxWidth)
				ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					paneSplit(&o.sidebarW, func() {
						islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip))).Children(func() {
							a.overviewSidebar(o)
						})
					}, func() {
						islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip))).Children(func() {
							a.overviewMain(o)
						})
					}).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
		})
		a.overviewSetupModal(o)
		a.overviewRenameModal(o)
		a.overviewPeriodModal(o)
	})
}
