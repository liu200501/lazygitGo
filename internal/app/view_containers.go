package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// containerListTimeout bounds asking the engines, one of which may be a remote
// host that does not answer.
const containerListTimeout = 30 * time.Second

// containerPickerState is the first step of "Open container": the running
// containers. Its folders are browsed as an SSH profile's are.
type containerPickerState struct {
	// open makes the workspace picker choose among containers, not profiles.
	open    bool
	loading bool
	found   []container.Container
	// err is why an engine could not be asked, and hint what to do about it.
	err, hint string
	// noEngine is a machine without either: nothing went wrong.
	noEngine bool
	// query narrows the list by name or image.
	query string
	// showHidden lists the hidden containers, to bring them back.
	showHidden bool
	// places is where the engines can look, and place the one chosen; zero is
	// each engine's current one.
	places []container.Place
	place  container.Place
	// all lists every place together. pending counts those still to answer,
	// and failed names those that could not.
	all     bool
	pending int
	failed  []string
	seq     uint64
	cancel  context.CancelFunc
}

func (p *containerPickerState) stop() {
	p.seq++
	p.loading = false
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (a *app) openContainerPicker() {
	a.openSSHWorkspacePicker()
	a.showRemoteTab(true)
}

// openRemotePicker opens the dialog on the tab used last.
func (a *app) openRemotePicker() {
	a.openSSHWorkspacePicker()
	a.showRemoteTab(a.lastRemoteContainers)
}

// showRemoteTab turns the dialog to SSH profiles or to containers. What the
// containers tab listed stays while the dialog is open.
func (a *app) showRemoteTab(containers bool) {
	a.ssh.containers.open = containers
	a.lastRemoteContainers = containers
	if containers && a.ssh.containers.found == nil && !a.ssh.containers.loading {
		a.loadContainers()
	}
}

// remoteTabs are the two ways to a workspace elsewhere.
func (a *app) remoteTabs() {
	selected := bindFunc(func() int {
		if a.ssh.containers.open {
			return 1
		}
		return 0
	}, func(v int) { a.showRemoteTab(v == 1) })
	tabs := ui.TabsBase(selected)
	recordedInput(tabs.List).Label(tr("Connection type"))
	tabs.List.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(4), s.Padding(3), s.NoShrink(true), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) }))
	tabs.List.Children(func() {
		for _, one := range []struct {
			label string
			icon  *ui.SVG
		}{{"SSH", remotesIcon}, {"Docker / Podman", containerIcon}} {
			tab := tabs.Tab().Label(one.label)
			tab.Style(s.Direction(s.Horizontal), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(7, 11), cornerRadius(7),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.Background(s.Palette.Accent.Alpha(0.22)), s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)))
			tab.Children(func() {
				ui.Icon(one.icon).Style(s.FontSize(14), s.NoShrink(true))
				ui.Text(one.label).Style(s.SingleLine(true))
			})
		}
	})
}

// loadContainers asks the engines what runs now.
func (a *app) loadContainers() {
	picker := &a.ssh.containers
	picker.stop()
	picker.loading, picker.err, picker.hint, picker.noEngine = true, "", "", false
	picker.pending, picker.failed = 0, nil
	sequence := picker.seq
	ctx, cancel := context.WithTimeout(context.Background(), containerListTimeout)
	picker.cancel = cancel
	list, places := a.listContainers, a.listPlaces
	if places == nil && list == nil {
		places = container.Places
	}
	if list == nil {
		list = container.List
	}
	if picker.all {
		a.loadAllContainers(ctx, cancel, sequence, list, places)
		return
	}
	place := picker.place
	if place.Context != "" {
		listAt := a.listContainersAt
		if listAt == nil {
			listAt = container.ListAt
		}
		list = func(ctx context.Context) ([]container.Container, error) { return listAt(ctx, place) }
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var around []container.Place
		var asking safego.Group
		if places != nil {
			asking.Go(func() { around = places(ctx) })
		}
		found, err := list(ctx)
		// Without the other places the current one is still listed.
		_ = asking.Wait()
		a.updateChanged(func() bool {
			if sequence != a.ssh.containers.seq || !a.ssh.workspaceOpen {
				return false
			}
			a.ssh.containers.loading, a.ssh.containers.cancel = false, nil
			a.ssh.containers.found = found
			a.ssh.containers.places = around
			a.ssh.containers.noEngine = errors.Is(err, container.ErrNoEngine)
			if err != nil {
				a.ssh.containers.err, a.ssh.containers.hint = containerProblem(err)
				if far := remotePlace(place, around); far != "" && !a.ssh.containers.noEngine {
					text := strings.TrimSpace(err.Error())
					a.ssh.containers.err = trf("Could not reach %s", far)
					a.ssh.containers.hint = text[strings.LastIndexByte(text, '\n')+1:]
				}
			}
			return true
		})
	}()
}

// chooseContainer goes on to the folders of one container, starting where its
// image says work starts.
func (a *app) chooseContainer(found container.Container) {
	a.cancelSSHWorkspaceResolve()
	a.ssh.browser = sshBrowserState{}
	a.ssh.workspaceProfileID = sshworkspace.ContainerProfileAt(found.Engine, cmp.Or(found.Context, found.Pinned), found.Name).ID
	a.ssh.workspaceRoot = defaultSSHFolder
	if validSSHRoot(found.Workdir) && found.Workdir != "/" {
		a.ssh.workspaceRoot = found.Workdir
	}
	a.ssh.workspaceError, a.ssh.connectError = "", ""
	a.refreshSSHBrowserOnSelection()
}

func (a *app) containerStep() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(10)).Children(a.containerList)
}

func (a *app) containerList() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
		// Always here, so the toolbar does not change shape under the pointer.
		input := searchField(bind(&a.ssh.containers.query)).Placeholder(tr("Search containers"))
		input.Label(tr("Search containers")).Style(s.Grow(1), s.MinWidth(0))
		// Only with somewhere else to look.
		ui.Show(live(func() bool {
			p := &a.ssh.containers
			return p.all || p.place.Context != "" || slices.ContainsFunc(p.places, func(c container.Place) bool { return !c.Current })
		}), a.placeSwitcher, nil)
		// The hidden ones have a list of their own, once there are any.
		ui.Show(live(func() bool { return a.ssh.containers.showHidden || a.hiddenContainerCount() > 0 }), a.containerTabs, nil)
		flatIconButton("Refresh containers", "Refresh containers", refreshIcon, 15, 5,
			func() bool { return a.ssh.containers.loading }, a.loadContainers)
		// Always here: an engine may be missed with others listed, or none.
		flatIconButton("Container settings", "Container settings", settingsIcon, 15, 5,
			func() bool { return false }, a.openContainerPathSettings)
	})
	type shape struct {
		loading bool
		count   int
		err     string
		seq     uint64
		hidden  bool
		pending int
		failed  int
	}
	ui.DynamicOn(live(func() shape {
		p := &a.ssh.containers
		return shape{p.loading, len(p.found), p.err, p.seq, p.showHidden, p.pending, len(p.failed)}
	}), func(now shape) {
		switch {
		case now.loading:
			ui.Row().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				ui.Spinner().Label(tr("Looking for containers…"))
				ui.Text(tr("Looking for containers…")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case now.count == 0 && a.ssh.containers.noEngine:
			// Installed somewhere unusual is the other way to get here.
			containerNotice(containerIcon, s.Palette.TextMuted, now.err, a.ssh.containers.hint, func() {
				navButton(tr("Set path")).Label(tr("Set path")).OnClick(handler(a.openContainerPathSettings))
			})
		case now.count == 0 && now.err != "":
			containerNotice(warningIcon, s.Palette.Warning, now.err, a.ssh.containers.hint)
		case now.count == 0:
			containerNotice(containerIcon, s.Palette.TextMuted, tr("No running containers"), tr("Start a container, then refresh."))
		default:
			a.containerRows(now.hidden)
		}
		if !now.loading && (now.pending > 0 || now.failed > 0) {
			a.containerPlacesStatus()
		}
	})
}

// containerTabs switches between the listed containers and the hidden ones.
func (a *app) containerTabs() {
	selected := bindFunc(func() int {
		if a.ssh.containers.showHidden {
			return 1
		}
		return 0
	}, func(v int) { a.ssh.containers.showHidden = v == 1 })
	tabs := ui.TabsBase(selected)
	recordedInput(tabs.List).Label(tr("Container list"))
	tabs.List.Style(s.Direction(s.Horizontal), s.Gap(2), s.Padding(2), s.NoShrink(true), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }))
	tabs.List.Children(func() {
		for _, hidden := range []bool{false, true} {
			label := live(func() string {
				count := a.hiddenContainerCount()
				if hidden {
					return trf("Hidden %d", count)
				}
				return trf("Running %d", len(a.ssh.containers.found)-count)
			})
			tab := tabs.Tab().Label(label)
			tab.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(4, 11), cornerRadius(6), s.NoShrink(true),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text), s.FontWeight(s.Semibold)))
			tab.Children(func() { ui.Text(label).Style(s.SingleLine(true), smallText(1)) })
		}
	})
}

const containerRowHeight = 58

func containerKey(c container.Container) string {
	if c.Context != "" {
		return c.Engine + "@" + c.Context + "/" + c.Name
	}
	return c.Engine + "/" + c.Name
}

func placeLabel(place container.Place) string {
	if place.Context == "" {
		return tr("Current context")
	}
	return engineName(place.Engine) + " · " + place.Context
}

// remotePlace names the other machine that was asked, if it was one.
func remotePlace(chosen container.Place, around []container.Place) string {
	for _, place := range around {
		if place.Remote && (chosen.Context == "" && place.Current || chosen.Context == place.Context && chosen.Engine == place.Engine) {
			return place.Context
		}
	}
	return ""
}

// placeSwitcher chooses whose containers are listed.
func (a *app) placeSwitcher() {
	labels := func() []string {
		all := []string{tr("All"), placeLabel(container.Place{})}
		for _, place := range a.ssh.containers.places {
			all = append(all, placeLabel(place))
		}
		return all
	}
	chosen := bindFunc(func() string {
		if a.ssh.containers.all {
			return tr("All")
		}
		return placeLabel(a.ssh.containers.place)
	}, a.choosePlace)
	recordedInput(selectField(chosen, live(labels))).Label(tr("Docker context or Podman connection")).Style(s.Width(290), s.NoShrink(true))
}

func (a *app) choosePlace(label string) {
	picker := &a.ssh.containers
	next, all := container.Place{}, label == tr("All")
	for _, place := range picker.places {
		if placeLabel(place) == label {
			next = place
		}
	}
	if next == picker.place && all == picker.all {
		return
	}
	// What is shown belongs to the place being left.
	picker.place, picker.all, picker.found, picker.query, picker.showHidden = next, all, nil, "", false
	a.loadContainers()
}

func (a *app) containerHidden(c container.Container) bool {
	return slices.Contains(a.settings.HiddenContainers, containerKey(c))
}

// hiddenContainerCount counts the running containers that are hidden.
func (a *app) hiddenContainerCount() int {
	count := 0
	for _, one := range a.ssh.containers.found {
		if a.containerHidden(one) {
			count++
		}
	}
	return count
}

// setContainerHidden takes a container off the list, or brings it back.
func (a *app) setContainerHidden(c container.Container, hidden bool) {
	kept := slices.DeleteFunc(slices.Clone(a.settings.HiddenContainers), func(key string) bool { return key == containerKey(c) })
	if hidden {
		kept = append(kept, containerKey(c))
	}
	a.settings.HiddenContainers = kept
	// Nothing is left to bring back: the list is what there is to see.
	if a.hiddenContainerCount() == 0 {
		a.ssh.containers.showHidden = false
	}
	a.saveSettings()
}

// containerRows lists the containers, hidden or not, that match the search, in
// one framed list. Only the rows in view are built, so a machine with thousands
// costs no more than one with ten.
func (a *app) containerRows(hidden bool) {
	matching := func() []container.Container {
		query := strings.ToLower(strings.TrimSpace(a.ssh.containers.query))
		var found []container.Container
		for _, one := range a.ssh.containers.found {
			if a.containerHidden(one) == hidden &&
				(strings.Contains(strings.ToLower(one.Name), query) || strings.Contains(strings.ToLower(one.Image), query)) {
				found = append(found, one)
			}
		}
		return found
	}
	// Why there is no row, when there is none.
	nothing := func() string {
		switch {
		case len(matching()) > 0:
			return ""
		case strings.TrimSpace(a.ssh.containers.query) != "":
			return "No matching containers"
		}
		return "All running containers are hidden"
	}
	ui.DynamicOn(live(nothing), func(why string) {
		if why != "" {
			containerNotice(containerIcon, s.Palette.TextMuted, tr(why), "")
			return
		}
		framedList(matching, containerKey, containerRowHeight, tr("Running containers"),
			func(c container.Container) ui.Element { return a.containerRow(c, hidden) })
	})
}

// framedList is a picker's list: one frame, a hairline between the rows, the
// row under the pointer lit. It is as tall as what it holds, scrolls once the
// dialog is full, and builds only the rows in view.
func framedList[T any](items func() []T, key func(T) string, rowHeight float32, label string, row func(T) ui.Element) {
	pickerFrame().Children(func() { framedRows(items, key, rowHeight, label, row) })
}

func pickerFrame() ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0), s.Padding(4), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
}

// listNote is what a list says in place of its rows, and whether that is
// because they are being read.
type listNote struct {
	text string
	busy bool
}

// filledList is framedList with a frame that takes all of the room, for a dialog
// that stays still as rows arrive. Without rows, note is in the middle of it.
func filledList[T any](items func() []T, key func(T) string, rowHeight float32, label string, row func(T) ui.Element, note func() listNote) {
	pickerFrame().Style(s.Grow(1)).Children(func() {
		ui.DynamicOn(live(func() listNote {
			if len(items()) > 0 {
				return listNote{}
			}
			return note()
		}), func(now listNote) {
			if now == (listNote{}) {
				framedRows(items, key, rowHeight, label, row)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				if now.busy {
					ui.Spinner().Label(tr(now.text))
				}
				ui.Text(tr(now.text)).Style(s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

// framedRows are the rows in the frame of a list.
func framedRows[T any](items func() []T, key func(T) string, rowHeight float32, label string, row func(T) ui.Element) {
	list := ui.List(live(items), key, func(item T, r ui.ListRow) {
		r.Element().Style(cornerRadius(6))
		row(item).Draw(safeDraw(func(p *ui.Painter, box ui.Rect) {
			// A hairline under every row but the last, from where the text starts.
			if rows := items(); len(rows) > 0 && key(rows[len(rows)-1]) != key(item) {
				p.Fill(ui.Rect{X: box.X + 56, Y: box.Y + box.H - 1, W: box.W - 66, H: 1}, s.Palette.Border, 0)
			}
		}))
	}).RowHeight(rowHeight)
	list.RowStyle(s.Hover(s.Background(s.Palette.SurfaceHover)))
	list.Label(label).Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0), s.Height(func() s.Length {
		trackUI()
		return s.Px(float32(len(items())) * rowHeight)
	}))
}

// containerRow is one container: what opens it, and what hides it.
func (a *app) containerRow(found container.Container, hidden bool) ui.Element {
	services := currentServices()
	row := ui.Row().Style(s.Width(s.Fill), s.Height(containerRowHeight), s.Align(s.Center), s.Gap(8), s.Padding(0, 8, 0, 0)).Children(func() {
		open := navButtonBase().Key(containerKey(found)).Label(trf("Open container %s", found.Name)).
			OnClick(handler(func() { a.chooseContainer(found) }))
		open.Disabled(found.Paused)
		open.Style(s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Height(containerRowHeight), s.Align(s.Center),
			s.Padding(0, 10), s.Gap(12))
		open.Children(func() {
			ui.Box().Style(s.Width(34), s.Height(34), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.12)), cornerRadius(8)).Children(func() {
				ui.Icon(containerIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(found.Name).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					where := engineName(found.Engine)
					// Found somewhere other than where the command goes by itself.
					if found.Context != "" {
						where += " · " + found.Context
					}
					pickerBadge(where)
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					dot, line := s.Palette.Success, found.Status+" · "+found.Image
					if found.Paused {
						dot, line = s.Palette.Warning, trf("Paused · unpause it with %s", unpauseCommand(found))
					}
					ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true), s.Background(dot), cornerRadius(3))
					ui.Text(line).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				})
			})
		})
		label, icon := "Hide container %s", eyeOffIcon
		if hidden {
			label, icon = "Show container %s", eyeIcon
		}
		toggle := navButtonBase().Label(trf(label, found.Name)).Tooltip(trf(label, found.Name)).
			OnClick(handler(func() { a.setContainerHidden(found, !hidden) }))
		toggle.Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
			cornerRadius(6), s.Hover(s.Background(s.Palette.Border)))
		toggle.Children(func() { ui.Icon(icon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted)) })
	})
	row.PopoverMenu(safeEvent(func(m *ui.Menu) {
		m.Item(tr("Open")).Disabled(found.Paused).OnClick(handler(func() { a.chooseContainer(found) }))
		if found.Paused {
			m.Item(tr("Copy unpause command")).OnClick(handler(func() { a.notifyCopied(services, "command", unpauseCommand(found)) }))
		}
		m.Separator()
		m.Item(tr("Copy name")).OnClick(handler(func() { a.notifyCopied(services, "container name", found.Name) }))
		m.Item(tr("Copy image name")).OnClick(handler(func() { a.notifyCopied(services, "image name", found.Image) }))
		m.Separator()
		item := "Hide from list"
		if hidden {
			item = "Show in list"
		}
		m.Item(tr(item)).OnClick(handler(func() { a.setContainerHidden(found, !hidden) }))
	}))
	return row
}

func unpauseCommand(c container.Container) string {
	flag := ""
	switch {
	case c.Context == "":
	case c.Engine == container.Podman:
		flag = " --connection " + c.Context
	default:
		flag = " --context " + c.Context
	}
	return c.Engine + flag + " unpause " + c.Name
}

// applyContainerPaths gives the container lookup the saved locations.
func applyContainerPaths(settings appSettings) {
	container.SetPath(container.Docker, settings.DockerPath)
	container.SetPath(container.Podman, settings.PodmanPath)
}

// openContainerPathSettings opens where the paths are set, over the picker.
func (a *app) openContainerPathSettings() {
	a.openSettingsSection(settingsPageWorkspace)
	soughtSetting = "Docker path"
	a.containersAfterSettings = true
}

// returnToContainers lists afresh with the paths just set, when the settings
// were opened over the picker.
func (a *app) returnToContainers() {
	if !a.containersAfterSettings {
		return
	}
	a.containersAfterSettings = false
	if a.ssh.workspaceOpen && a.ssh.containers.open {
		a.loadContainers()
	}
}

// containerSettings lets the user say where Docker and Podman are when the app,
// started outside a shell, cannot find them.
func (a *app) containerSettings() {
	settingsGroup(containerIcon, "Containers", "Where Docker and Podman are when the app cannot find them")
	a.containerPathRow(container.Docker, "Docker path", &a.settings.DockerPath)
	a.containerPathRow(container.Podman, "Podman path", &a.settings.PodmanPath)
}

func (a *app) containerPathRow(engine, label string, value *string) {
	settingRow(label, "Executable or its folder; empty looks for it", func() {
		input := textInput(bindFunc(func() string { return *value }, func(v string) {
			*value = strings.TrimSpace(v)
			applyContainerPaths(a.settings)
			a.settingsChanged()
		}))
		// Empty follows what is found, so that is what the empty field shows.
		input.Placeholder(live(func() string {
			if path, ok := container.Detect(engine); ok {
				return path
			}
			return tr("Not found")
		})).Label(tr(label)).Style(s.Grow(1))
		recordedField(input.Element)
	})
	// Only a path that cannot be used needs saying.
	problem := func() string {
		entry := *value
		if entry == "" {
			return ""
		}
		_, err := container.CheckPath(engine, entry)
		switch {
		case err == nil:
			return ""
		case errors.Is(err, container.ErrPathEmptyFolder):
			return trf("This folder does not contain %s", engine)
		case errors.Is(err, container.ErrPathNotExecutable):
			return tr("The file is not executable")
		}
		return tr("Not found") + ": " + entry
	}
	ui.Show(live(func() bool { return problem() != "" }), func() {
		ui.Text(live(problem)).Style(s.TextColor(s.Palette.Warning), smallText(1), s.MaxWidth(560))
	}, nil)
}

// containerNotice is the list with nothing in it, and why.
func containerNotice(icon *ui.SVG, color s.Color, title, hint string, action ...func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(28)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(26), s.TextColor(color))
		ui.Text(title).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
		if hint == "" {
			return
		}
		ui.Text(hint).Selectable().Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(560))
		for _, add := range action {
			ui.Row().Style(s.Padding(6, 0, 0, 0)).Children(add)
		}
	})
}

// containerProblem is why the containers could not be listed, in a few words,
// and what to do, in place of an engine's long complaint.
func containerProblem(err error) (title, hint string) {
	text := strings.TrimSpace(err.Error())
	lower := strings.ToLower(text)
	podmanStopped := strings.Contains(lower, "cannot connect to podman")
	dockerStopped := strings.Contains(lower, "cannot connect to the docker daemon") || strings.Contains(lower, "failed to connect to the docker api")
	switch {
	case errors.Is(err, container.ErrNoEngine):
		return tr("Docker or Podman is not installed"), tr("Install either one to work in a container, then refresh.")
	// Both are installed and neither answers: name both ways to go on.
	case podmanStopped && dockerStopped:
		return tr("Docker and Podman are not running"), trf("Start Docker, or run %s, then refresh.", "podman machine start")
	case podmanStopped:
		return tr("Podman is not running"), trf("Run %s, then refresh.", "podman machine start")
	case dockerStopped:
		return tr("Docker is not running"), tr("Start Docker, then refresh.")
	case strings.Contains(lower, "permission denied") && strings.Contains(lower, "docker.sock"):
		return tr("No permission to use Docker"), tr("Add your account to the docker group, then sign in again.")
	}
	// An engine's last line says the most.
	return tr("Could not list containers"), text[strings.LastIndexByte(text, '\n')+1:]
}

// engineName is an engine as it writes itself.
func engineName(engine string) string {
	if engine == container.Podman {
		return "Podman"
	}
	return "Docker"
}
