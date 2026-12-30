package app

import (
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// customCommandExample is a ready-made command offered on the commands page.
// Nothing is added until the user picks it, and what is added is an ordinary
// command they can edit or remove.
type customCommandExample struct {
	name, about, command string
	contexts             []string
}

// openRemoteBranchCommand opens the branch's page on the remote in the browser,
// with the opener the system has.
func openRemoteBranchCommand() string {
	opener := "xdg-open"
	switch runtime.GOOS {
	case "darwin":
		opener = "open"
	case "windows":
		opener = "start"
	}
	return opener + ` "$(git remote get-url {{remote}} | sed 's/\.git$//')/tree/{{branch}}"`
}

func customCommandExamples() []customCommandExample {
	return []customCommandExample{
		{"Delete merged branches", "Removes the local branches already merged into the current one, except main and master.",
			`git branch --merged | grep -v '\*\|main\|master' | xargs -r git branch -d`, []string{"branches"}},
		{"Rebase onto origin/main", "Fetches, then replays the current branch on top of origin/main.",
			`git fetch origin && git rebase origin/main`, []string{"everywhere"}},
		{"Undo last commit, keep changes", "Takes the last commit back and leaves its changes staged.",
			`git reset --soft HEAD~1`, []string{"history"}},
		{"Fetch and prune", "Fetches every remote and forgets the branches deleted there.",
			`git fetch --all --prune`, []string{"everywhere"}},
		{"Push and set upstream", "Pushes the chosen branch and makes it track the remote.",
			`git push -u origin {{branch}}`, []string{"branches"}},
		{"Cherry-pick this commit", "Applies the chosen commit onto the current branch.",
			`git cherry-pick {{commit}}`, []string{"history"}},
		{"Open branch on the remote", "Opens the branch's page on the hosting site in the browser.",
			openRemoteBranchCommand(), []string{"branches"}},
		{"History of this file", "Shows every change to the chosen file, following renames.",
			`git log --follow -p -- {{file}}`, []string{"changes"}},
		{"Stash everything as a backup", "Saves changes, including untracked files, in a stash named backup.",
			`git stash push -u -m "backup"`, []string{"changes"}},
		{"Repository size and cleanup", "Shows what the repository takes on disk, then collects the garbage.",
			`git count-objects -vH && git gc --prune=now`, []string{"everywhere"}},
		{"Largest files in history", "Lists the twenty biggest files ever committed.",
			`git rev-list --objects --all | git cat-file --batch-check='%(objecttype) %(objectname) %(objectsize) %(rest)' | awk '$1=="blob"{print $3, $4}' | sort -rn | head -20`, []string{"everywhere"}},
	}
}

// customCommandExampleAdded says the command is already in the list, by its name or its text.
func (a *app) customCommandExampleAdded(e customCommandExample) bool {
	return slices.ContainsFunc(a.settings.CustomCommands, func(c customCommandSetting) bool {
		return strings.EqualFold(strings.TrimSpace(c.Name), tr(e.name)) || strings.TrimSpace(c.Command) == e.command
	})
}

func (a *app) addCustomCommandExample(e customCommandExample) {
	if a.customCommandExampleAdded(e) {
		return
	}
	a.settings.CustomCommands = normalizeCustomCommands(append(slices.Clone(a.settings.CustomCommands),
		customCommandSetting{Name: tr(e.name), Command: e.command, Contexts: e.contexts}))
	a.settingsChanged()
}

// customCommandExamplesPanel lists the examples under the page's header, each
// with a button that adds it.
func (a *app) customCommandExamplesPanel() {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Show(live(func() bool { return a.settingsUI.customCommandExamplesOpen }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(6), s.Background(s.Palette.Surface.Alpha(0.5)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text(tr("Examples")).Style(s.FontWeight(s.Bold), s.Padding(4, 6))
			for _, e := range customCommandExamples() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Padding(6, 6)).Children(func() {
					ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(tr(e.name)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
						ui.Text(tr(e.about)).Style(muted, smallText(1))
						ui.Text(e.command).Tooltip(e.command).Style(muted, smallText(2), s.SingleLine(true))
					})
					dialogSecondaryButton(tr("Add")).Disabled(liveBool(func() bool { return a.customCommandExampleAdded(e) })).
						OnClick(handler(func() { a.addCustomCommandExample(e) }))
				})
			}
		})
	})
}
