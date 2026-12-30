package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The command-line tools of the Git hosting dialog. Each row says which program
// runs now and opens a dialog of its own to choose another. A path the user
// gave wins over the one found.

// toolSource says where a tool in use comes from.
type toolSource int

const (
	toolFound   toolSource = iota // found by the app
	toolChosen                    // the user's own path
	toolBroken                    // the user's path cannot be used
	toolMissing                   // nothing to run
)

type toolStatus struct {
	source toolSource
	lines  []string // what runs, one line for each program
}

// hostingToolStatus is that of gh or glab.
func (a *app) hostingToolStatus(program string) toolStatus {
	if entry := a.hostingToolEntry(program); entry != "" {
		path, err := repository.CheckHostingToolPath(program, entry)
		if err != nil {
			return toolStatus{toolBroken, []string{entry + " · " + hostingToolPathProblem(program, err)}}
		}
		return toolStatus{toolChosen, []string{path}}
	}
	if path, err := repository.ResolveHostingProgramWith(program, nil); err == nil {
		return toolStatus{toolFound, []string{path}}
	}
	return toolStatus{toolMissing, []string{tr("Not found")}}
}

func (a *app) gitLFSToolStatus() toolStatus {
	text, ok := gitLFSPathStatus(a.settings.GitLFSPath)
	switch chosen := strings.TrimSpace(a.settings.GitLFSPath) != ""; {
	case chosen && ok:
		return toolStatus{toolChosen, []string{text}}
	case chosen:
		return toolStatus{toolBroken, []string{a.settings.GitLFSPath + " · " + text}}
	case ok:
		return toolStatus{toolFound, []string{text}}
	}
	return toolStatus{toolMissing, []string{tr("Not found")}}
}

func (a *app) jjToolStatus() toolStatus {
	entry := a.settings.JJPath
	if entry != "" {
		if path, err := repository.CheckJJPath(entry); err == nil {
			return toolStatus{toolChosen, []string{path}}
		}
		return toolStatus{toolBroken, []string{entry + " · " + tr("Cannot be used")}}
	}
	if path, ok := repository.DetectJJ(); ok {
		return toolStatus{toolFound, []string{path}}
	}
	return toolStatus{toolMissing, []string{tr("Not found")}}
}

// refreshToolPath takes in the PATH the system has now. It is a variable for tests.
var refreshToolPath = repository.RefreshToolPath

// refreshPath is what a new terminal takes in of it.
var refreshPath = repository.RefreshPath

// toolStatuses are those of gh, glab, git-lfs and jj.
func (a *app) toolStatuses() [4]toolStatus {
	return [4]toolStatus{a.hostingToolStatus("gh"), a.hostingToolStatus("glab"), a.gitLFSToolStatus(), a.jjToolStatus()}
}

func (t toolStatus) usable() bool { return t.source == toolFound || t.source == toolChosen }

// refreshTools looks for the tools again, as one may have been installed since the
// app started. say tells the user what came of it.
func (a *app) refreshTools(say bool) {
	g := &a.gitReady
	if g.toolsReading {
		return
	}
	g.toolsReading = true
	before := a.toolStatuses()
	refresh := refreshToolPath
	go func() {
		defer a.recoverBackground()
		refresh()
		a.update(func() {
			g := &a.gitReady
			g.toolsReading = false
			g.toolsSeen++
			after, usable := a.toolStatuses(), 0
			for _, tool := range after {
				if tool.usable() {
					usable++
				}
			}
			if !before[0].usable() && after[0].usable() || !before[1].usable() && after[1].usable() {
				// Pull requests may have failed for want of it.
				a.notifyHostingAccessChanged()
				if a.changeRequests.loaded || a.workspaceTab == sectionPullRequests || a.newRequest.open {
					a.reloadChangeRequestsAfterAccessChange()
				}
			}
			if !before[2].usable() && after[2].usable() {
				a.gitToolsChanged()
			}
			if say {
				a.notify("success", "Command-line tools checked again", trf("%d of %d found", usable, len(after)))
			}
		})
	}()
}

// hostingToolRows is the framed list of tools below the configurations.
func (a *app) hostingToolRows() {
	g := &a.gitReady
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			setupHeading(tr("Command-line tools"), tr("Your own path wins over the one the app finds."))
		})
		busy := func() bool { return g.toolsReading }
		busyIconButton("Look for the tools again", "Look for the tools again, after installing one. No restart is needed.", refreshIcon, busy, busy,
			func() { a.refreshTools(true) })
	})
	type chosen struct {
		hosting, lfs, jj string
		seen             int
	}
	ui.DynamicOn(live(func() chosen {
		return chosen{a.settings.HostingToolPaths, a.settings.GitLFSPath, a.settings.JJPath, g.toolsSeen}
	}), func(chosen) {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
			tools := a.toolStatuses()
			hostingToolRow(trf("Set %s path", "gh"), "GitHub CLI (gh)", githubIcon, tools[0], func() { a.openHostingToolPath("gh") })
			hostingToolRow(trf("Set %s path", "glab"), "GitLab CLI (glab)", gitlabIcon, tools[1], func() { a.openHostingToolPath("glab") })
			hostingToolRow("Set git-lfs path", "git-lfs", folderIcon, tools[2], a.openGitLFSPath)
			hostingToolRow("Set jj path", "Jujutsu (jj)", branchIcon, tools[3], a.openJJPath)
		})
	})
}

func hostingToolRow(label, name string, icon *ui.SVG, status toolStatus, open func()) {
	badge, color := "Auto", s.Palette.TextMuted
	switch status.source {
	case toolChosen:
		badge, color = "Custom", s.Palette.Accent
	case toolBroken:
		badge, color = "Cannot be used", s.Palette.Danger
	case toolMissing:
		badge, color = "Not found", s.Palette.Warning
	}
	row := navButtonBase().Label(tr(label)).OnClick(handler(open))
	row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(12), s.Padding(8, 10),
		cornerRadius(7), s.Hover(s.Background(s.Palette.SurfaceHover)))
	row.Children(func() {
		ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.12)), cornerRadius(8)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Semibold), s.SingleLine(true))
			for _, line := range status.lines {
				ui.Text(line).Tooltip(line).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			}
		})
		ui.Box().Style(s.NoShrink(true), s.Padding(2, 8), cornerRadius(9), s.Background(color.Alpha(0.14))).Children(func() {
			ui.Text(tr(badge)).Style(s.TextColor(color), smallText(2), s.SingleLine(true))
		})
		ui.Icon(chevronRightIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
	})
}
