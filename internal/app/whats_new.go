package app

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What's new tells of the features worth a try where the user is anyway: a card
// on Home after an update, and a dialog that keeps them all. It is not the
// release notes, and knows nothing of versions: a feature is added to the list
// in the commit that brings it, and each user is told of it once, in whatever
// release it reaches them.

// featureNews is one feature worth telling of.
type featureNews struct {
	// id is what the settings remember it by. It must never change.
	id          string
	title, text string
	icon        *ui.SVG
	// try takes the user there, nil when there is no one place to go.
	try func(a *app)
	// inRepository is set for what can only be tried in an open repository.
	inRepository bool
}

// recentNews is how many of the newest features the dialog calls new. Those
// after them move under its earlier highlights as features are added.
const recentNews = 10

// whatsNew has the features, new ones first. Home and the dialog put those that
// can be tried before the others, among the recent and the earlier ones alike.
// The dialog scrolls, so older ones can stay.
func whatsNew() []featureNews {
	return []featureNews{
		{id: "faster-refresh", title: "Big repositories refresh faster", text: "Checking a local repository for changes now starts Git far less often. You will notice it most in a large repository, or where security software checks every program. There is nothing to turn on.",
			icon: refreshIcon},
		{id: "failures-explained", title: "Failures say why, and what to do next", text: "When a pull, a push, a commit or a pull request fails, the notice says what stopped it. If the reason is not known, choose Report a problem: you look over the report first, and passwords and folder paths the app recognizes are taken out.",
			icon: warningIcon},
		{id: "hide-commit-lines", title: "A plainer list of commits", text: "The green and red squares beside each commit can now be hidden. Git then no longer counts the lines of every commit on screen, which helps in a large repository or over SSH.",
			icon: eyeOffIcon, try: func(a *app) { a.trySetting(settingsPageBehavior, "Show line changes beside commits") }},
		{id: "sub-agents", title: "See the agents your agent started", text: "An agent that another one starts with lazygitgo agent start is listed below it. Click it to see and use its terminal over the page, without leaving your tab. Number keys now go straight to a tab or a workspace.",
			icon: layersIcon, try: func(a *app) { a.tryTerminals() }},
		{id: "terminal-panel-more", title: "More beside your terminals", text: "The folder panel now has tags, the reflog and comparisons too. Drag workspaces into your own order, and choose whether the panel stays open when you switch between them.",
			icon: cardPanelIcon, try: func(a *app) { a.tryTerminals() }},
		{id: "terminal-theme-colors", title: "Terminal colors for every theme", text: "Each theme now brings terminal colors that suit it. In a theme of your own, you can set the color of the terminal's text too.",
			icon: themeIcon, try: func(a *app) { a.trySetting(settingsPageTerminal, "Terminal follows the app theme") }},
		{id: "commit-details-below", title: "Commit details below the list", text: "Give the commits the full width, with the message, the changes and every file in tabs below them. The button at the top right of the list switches, for the Graph, History, Branches and Worktrees.",
			icon: stackedPanesIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionGraph) }},
		{id: "files-at-commit", title: "The whole repository at any commit", text: "Open Files at this commit beside a commit's changes to browse and search every file as it was then, without checking anything out.",
			icon: folderOpenIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionHistory) }},
		{id: "highlight-authors", title: "Highlight the authors you follow", text: "Right-click a commit and choose Highlight author to show that person's name in a color on all of their commits. Each author can have their own.",
			icon: personIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionHistory) }},
		{id: "language-files", title: "See where each language is", text: "Click Languages on the Overview to see how much code of each language every folder and file has. Search them, and leave out the tests.",
			icon: languageIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionOverview) }},
		{id: "custom-commit-tags", title: "Commit tags of your own", text: "Give commit titles that start with MR!, or any other text, a tag with your own words and color. The tags of feat, fix, merge and the others can be changed too.",
			icon: tagsIcon, try: func(a *app) { a.trySetting(settingsPageBehavior, "Custom commit tags") }},
		{id: "pull-at-once", title: "Pull without the wait", text: "A pull now starts at once. The preview asked the remote first, which could stall a large repository, so it is off. To see what a pull brings before it runs, turn it on here.",
			icon: pullIcon, try: func(a *app) { a.trySetting(settingsPageBehavior, "Confirm before pulling") }},
		{id: "work-kept-on-discard", title: "Discarded work can come back", text: "Before a discard, a clean, a forced checkout or a restore writes over your files, a copy is saved. Undo it, or take the files back from the Safety Journal.",
			icon: undoIcon, inRepository: true, try: func(a *app) { a.closeWhatsNew(); a.openActivityRecovery() }},
		{id: "shells-survive", title: "Shells that outlive a lost connection", text: "On SSH hosts and in containers with Python 3, a shell goes on when the connection drops or the app quits, and lazygitGo connects to it again. A crash of the terminal does not end your shells either.",
			icon: terminalIcon, try: func(a *app) { a.tryTerminals() }},
		{id: "agent-images-remote", title: "Show pictures to agents on other machines", text: "Paste an image or drop a file on a terminal of an SSH host or a container. It is sent there, and its path is typed for you.",
			icon: terminalIcon, try: func(a *app) { a.tryTerminals() }},
		{id: "agent-sounds", title: "Choose how an agent calls you", text: "A bell, a frog, a water drop or a sound file of your own: one for an agent that needs you, another for one that is done.",
			icon: commandSuccessIcon, try: func(a *app) { a.trySetting(settingsPageTerminal, "When an agent needs you") }},
		{id: "background-effects", title: "Background effects", text: "Snow that piles up, rain, stars, an aurora and more behind the window.",
			icon: sparkIcon, try: func(a *app) { a.trySetting(settingsPageAppearance, "Background effect") }},
		{id: "cherry-and-leaves", title: "Cherry blossoms and falling leaves, redrawn", text: "Look straight ahead, or stand under the tree and look up as petals and maple leaves come down toward you, small far off and large close by. Set the wind, the amount and the side the tree stands on.",
			icon: sparkIcon, try: func(a *app) { a.trySetting(settingsPageAppearance, "Background effect") }},
		{id: "fly-through-space", title: "Fly through space", text: "The stars are now a deep, dark sky. Drift across it, or fly forward past dust and a passing meteoroid. Rain, snow, lanterns and fireworks have depth too.",
			icon: sparkIcon, try: func(a *app) { a.trySetting(settingsPageAppearance, "Background effect") }},
		{id: "terminal-prefix-key", title: "A prefix key and copy mode, as in tmux", text: "Split, move and open tabs from the keyboard, and select text with the keys of vi. Turn the prefix on in the settings and change the keys that follow it.",
			icon: keyboardIcon, try: func(a *app) { a.trySetting(settingsPageTerminal, "Prefix key") }},
		{id: "command-line-list", title: "All that the lazygitgo command can do", text: "Every command in one searchable list, by what it does. Click a line to copy it.",
			icon: terminalIcon, try: func(a *app) { a.closeWhatsNew(); a.openCommandLine() }},
		{id: "working-color", title: "Running work in your color", text: "The progress line and spinner follow the theme's accent, or a color you pick. Test shows it for a few seconds.",
			icon: themeIcon, try: func(a *app) { a.trySetting(settingsPageAppearance, "Working color") }},
		{id: "agent-terminals", title: "herdr-like terminal + lazygitGo", text: "Fast, built on libghostty, the core of Ghostty. Run your coding agents in workspaces, tabs and panes, and see who is working, done or needs you. Beside them, review changes, edit code and follow the graph, branches and worktrees. Terminals keep running after you close the app.",
			icon: terminalIcon, try: func(a *app) { a.tryTerminals() }},
		{id: "git-setup", title: "Git set up from Home", text: "Find or install Git, say who you are, sign in to GitHub and make an SSH key without a terminal. Authors found in your repositories become rules.",
			icon: gitIcon, try: func(a *app) { a.closeWhatsNew(); a.openGitReady(gitReadyGit) }},
		{id: "sky-weather", title: "A sky that follows your day", text: "From before dawn through sunset to the blue hour, by the sun of your city, turning gray before it rains and clearing up after. With a picture of your own, it changes the light on it.",
			icon: sunIcon, try: func(a *app) { a.trySetting(settingsPageAppearance, "Background effect") }},
		{id: "medieval-country", title: "A medieval country full of life", text: "Villagers go to market, herd sheep and drink by the fire, and guards chase off bandits. The story differs each time. Watch it full screen, and set its strength in light themes.",
			icon: sparkIcon, try: func(a *app) { a.trySetting(settingsPageAppearance, "Background effect") }},
		{id: "safety-journal-page", title: "The Safety Journal has its own page", text: "Operations, checkpoints and saved files stand in one timeline. See what would change, then take back single files or everything.",
			icon: softResetIcon, inRepository: true, try: func(a *app) { a.closeWhatsNew(); a.openActivityRecovery() }},
		{id: "split-commits", title: "Split your work into several commits", text: "Changed files are grouped by what belongs together. Look over the groups, move files between them, and make all the commits at once.",
			icon: commitIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionChanges) }},
		{id: "fold-functions", title: "Fold diffs by function", text: "A long diff becomes a list of the functions it changes. Click one to read its changes.",
			icon: diffFoldFunctionsIcon, inRepository: true, try: func(a *app) { a.trySetting(settingsPageBehavior, "Fold diffs by function") }},
		{id: "health-check", title: healthLabel, text: "See what takes space, what is left behind and what exists only here. Nothing is changed.",
			icon: checkCircleIcon, inRepository: true, try: func(a *app) { a.closeWhatsNew(); a.openHealth() }},
		{id: "task-ticks", title: "Tick tasks in pull requests and issues", text: "Click a check box in a description or in your own comment, and the server has it. If someone changed the text meanwhile, nothing is overwritten.",
			icon: checkCircleIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionPullRequests) }},
		{id: "issue-filters", title: "Find the issue you mean", text: "Filter issues by author, assignee, label, milestone, date and state. The filter for pull requests now has the state too.",
			icon: filterIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionIssues) }},
		{id: "compare-review", title: "Compare refs like a review", text: "Mark files as reviewed, see both versions of a picture, include your uncommitted changes, and hide commits the other side already has.",
			icon: compareIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionCompare) }},
		{id: "lighter-lists", title: "Big repositories feel lighter", text: "Pull requests and issues load as you scroll, Git blame reads a file's history once, and the pictures of a Markdown preview leave memory when you leave the Editor.",
			icon: pullRequestIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionPullRequests) }},
		{id: "search-while-checking", title: "Search while the index is checked", text: "The index button pulses green while a saved index is compared with your files. Type a search then, and it runs as soon as the index is ready.",
			icon: indexIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionCode); a.focusCodeSearch() }},
		{id: "recent-more", title: "Keep repositories out of sight on Home", text: "Move the ones you would rather not show to More, a folded row at the end of the recent list, from the menu of each or several at once.",
			icon: folderIcon},
		{id: "markdown-readme", title: "The Markdown renderer does much more", text: "READMEs look as they do on GitHub, with badges, GIFs and videos. Sort tables by a column, write formulas, and export a document with its local pictures as one HTML file.",
			icon: markdownPreviewIcon, try: func(a *app) { a.trySetting(settingsPageEditor, "Load web videos in Markdown") }},
		{id: "markdown-writing", title: "Write Markdown with more help", text: "Type [[ to link a file and @ to name a person or a day. Turn on spell checking in its settings to have misspelled words marked.",
			icon: fileCodeIcon, try: func(a *app) { a.trySetting(settingsPageEditor, "Check spelling in Markdown") }},
		{id: "system-notifications", title: "Know when it is done", text: "System notifications tell you when a long action ends, your review is requested or your checks finish. The Dock or taskbar shows progress.",
			icon: commandSuccessIcon, try: func(a *app) { a.trySetting(settingsPageBehavior, "System notifications") }},
		{id: "system-integration", title: "At hand from any program", text: "Show or hide lazygitGo with a global shortcut, open it when you log in, and pick up SSH work after the computer slept.",
			icon: keyboardIcon, try: func(a *app) { a.trySetting(settingsPageBehavior, windowShortcutLabel) }},
		{id: "git-lfs-management", title: "Large files with Git LFS", text: "Track, pull and push large files, prune old versions after a preview, and lock files that cannot be merged.",
			icon: fileArchiveIcon, inRepository: true, try: func(a *app) { a.closeWhatsNew(); a.openLFS() }},
		{id: "issue-fields", title: "Sort issues without leaving the app", text: "Change an issue's labels, assignees and milestone beside it, or set them on a new issue.",
			icon: tagsIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionIssues) }},
		{id: "deep-links", title: "Open repositories from links", text: "A lazygitgo:// link opens a repository, branch, commit, pull request or issue here. Copy one from the menu of a commit, branch or pull request.",
			icon: externalLinkIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionHistory) }},
		{id: "settings-transfer", title: "Take your settings to another computer", text: "Export themes, shortcuts, hooks and preferences to one file, without passwords or tokens. An import shows what changes and can be undone.",
			icon: exportIcon, try: func(a *app) { a.trySetting(settingsPageCache, "Export and import settings") }},
		{id: "custom-formatters", title: "Format with your own tools", text: "Prettier, Ruff or any other command, chosen by file type.",
			icon: fileCodeIcon, try: func(a *app) { a.trySetting(settingsPageEditor, "Formatters") }},
		{id: "custom-effects", title: "Write your own background effects", text: "Start from the app's own effects, such as Space or Sky lanterns, in an editor with highlighting, or have an AI write one from a prompt. Each is checked before it runs. The Home image can show in open tabs too.",
			icon: themeIcon, try: func(a *app) { a.trySetting(settingsPageAppearance, "Background effect") }},
		{id: "code-snippets", title: "Snippets and word completion", text: "Insert your own snippets and complete words from the file. Reopen closed tabs, and compare a file with the one on disk.",
			icon: fileBracesIcon, try: func(a *app) { a.trySetting(settingsPageEditor, "Code snippets") }},
		{id: "language-server-versions", title: "Choose language server versions", text: "Stay on the latest or pick another. TypeScript errors are easier to read, and Kotlin installs on Windows.",
			icon: languageServerOnlineIcon, try: func(a *app) { a.trySetting(settingsPageLSP, "Language servers") }},
		{id: "request-reviews", title: "Review pull requests from start to finish", text: "Collect comments, suggest changes and send one verdict. Create requests, forks included, and use their code in one click.",
			icon: pullRequestIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionPullRequests) }},
		{id: "flit-engine", title: "Flit, our own code search engine, is faster", text: "Chinese text and common words turn up in a fraction of a second, even in the Linux kernel. UTF-16 and GBK files too.",
			icon: searchIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionCode); a.focusCodeSearch() }},
		{id: "request-inbox", title: "Every pull request in one place", text: "Requests waiting for your review, yours and those assigned to you, from every repository in one list.",
			icon: inboxIcon, try: func(a *app) { a.closeWhatsNew(); a.openRequestInbox() }},
		{id: "request-worktree", title: "Pull requests in their own folder", text: "Open a request's code in a new worktree with one click. Your work stays as it is.",
			icon: worktreesIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionPullRequests) }},
		{id: "graph-drag", title: "Drag branches to merge or rebase", text: "In the Graph, drag a branch's row onto another branch's row, then confirm the merge or rebase.",
			icon: mergeIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionGraph) }},
		{id: "squash-merged", title: "Find squash-merged branches", text: "Branches whose changes are already in the default branch are marked, and can be deleted together.",
			icon: branchIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionBranches) }},
		{id: "hosted-repositories", title: "Your online repositories, in the app", text: "Clone from a list of your GitHub, GitLab or Gitea repositories, or put a local one online.",
			icon: downloadIcon, try: func(a *app) { a.tryClonePicker() }},
		{id: "commit-signatures", title: "Commit signatures", text: "A signed commit says whether its GPG or SSH signature holds, and whose it is.",
			icon: lockIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionHistory) }},
		{id: "commit-type-tags", title: "Commit types at a glance", text: "feat, fix, Merge and the like start a commit as a colored tag. Settings can turn it off.",
			icon: tagsIcon, try: func(a *app) { a.trySetting(settingsPageBehavior, "Show commit types as tags") }},
		{id: "request-writes", title: "Act on pull requests", text: "Comment, approve and merge, read CI logs and re-run failed checks without leaving the app.",
			icon: pullRequestIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionPullRequests) }},
		{id: "git-identities", title: "The right Git identity by itself", text: "Give a folder or a server its own name and email, and see before a commit when they do not fit.",
			icon: identityIcon, try: func(a *app) { a.trySetting(settingsPageIdentities, "Git identities") }},
		{id: "remembered-layout", title: "Opens as you left it", text: "Pane sizes and folds are always remembered. Open repositories and your place in each come back too, unless you turn this off.",
			icon: historyIcon, try: func(a *app) { a.trySetting(settingsPageBehavior, "Resume my workspace") }},
		{id: "containers", title: "Repositories in containers", text: "Open a folder inside Docker or Podman and work on it like a local one.",
			icon: remotesIcon, try: func(a *app) { a.openRemotePicker() }},
		{id: "remote-language-servers", title: "Code intelligence on remote hosts", text: "Completion, definitions, rename and diagnostics work in SSH and container repositories too.",
			icon: fileCodeIcon},
		{id: "absorb", title: "Absorb staged changes", text: "Puts staged fixes into the commits that wrote those lines, after a preview.",
			icon: stageIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionChanges) }},
		{id: "issues", title: "A page for issues", text: "Read, write and comment on issues beside the code.",
			icon: issueIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionIssues) }},
		{id: "worktree-setup", title: "Worktrees ready to work in", text: "A new worktree can bring your ignored files along and run a setup command.",
			icon: worktreesIcon, inRepository: true, try: func(a *app) { a.tryPage(sectionWorktrees) }},
	}
}

// whatsNewCardSize is how many features the card on Home shows.
const whatsNewCardSize = 3

// unseenNews are the features not among those seen, as many as the card shows.
func unseenNews(news []featureNews, seen []string) []featureNews {
	news = slices.DeleteFunc(news, func(feature featureNews) bool { return slices.Contains(seen, feature.id) })
	return news[:min(len(news), whatsNewCardSize)]
}

// whatsNewUnseen reports whether Home has news for this user.
func (a *app) whatsNewUnseen() bool {
	return (a.historyLoaded && len(a.recentRepositories) > 0 || a.recentPending()) && len(unseenNews(whatsNew(), a.settings.NewsSeen)) > 0
}

// whatsNewDone puts the card away until there is another feature to tell of.
// Those that did not fit on it are in the dialog, and are not brought up later.
func (a *app) whatsNewDone() {
	if len(unseenNews(whatsNew(), a.settings.NewsSeen)) == 0 {
		return
	}
	var ids []string
	for _, feature := range whatsNew() {
		ids = append(ids, feature.id)
	}
	a.settings.NewsSeen = ids
	a.saveSettings()
}

// skipNewsForNewUser marks the news as seen on the first run: everything is new
// to someone who has just installed the app.
func (a *app) skipNewsForNewUser() {
	if len(a.settings.NewsSeen) == 0 && len(a.recentRepositories) == 0 {
		a.whatsNewDone()
	}
}

func (a *app) openWhatsNew() {
	a.whatsNewDone()
	a.whatsNewOpen = true
}

func (a *app) closeWhatsNew() { a.whatsNewOpen = false }

// trySetting opens settings at one of them, over the dialog if that is open.
func (a *app) trySetting(page int, label string) {
	seekSetting(label)
	a.openSettingsSection(page)
}

// tryClonePicker opens the clone form with its list of repositories, which only
// Home has.
func (a *app) tryClonePicker() {
	if a.state != stateEmpty && a.state != stateError {
		return
	}
	a.closeWhatsNew()
	a.openCloneForm()
	a.openClonePicker()
}

// tryTerminals goes to the Terminals page.
func (a *app) tryTerminals() {
	a.closeWhatsNew()
	if a.openTerminalsPage != nil {
		a.openTerminalsPage()
	}
}

// tryPage goes to a page of the repository, which the dialog would cover.
func (a *app) tryPage(section int) {
	a.closeWhatsNew()
	a.setWorkspaceTab(section)
}

// canTry reports whether the feature can be tried from here.
func (a *app) canTry(feature featureNews) bool {
	return feature.try != nil && (!feature.inRepository || a.state == stateReady)
}

// newsInOrder is what's new with the features that can be tried from here
// first, each part in the order of the list. The recent ones stay before the
// earlier ones.
func (a *app) newsInOrder() []featureNews {
	news := whatsNew()
	recent := min(recentNews, len(news))
	for _, part := range [][]featureNews{news[:recent], news[recent:]} {
		slices.SortStableFunc(part, func(x, y featureNews) int {
			switch open := a.canTry(x); {
			case open == a.canTry(y):
				return 0
			case open:
				return -1
			}
			return 1
		})
	}
	return news
}

// homeNewsRows is how many features fit beside the recent repositories in a
// window of that height, so that the news never makes Home scroll. The link at
// the foot lists them all.
func homeNewsRows(height float32) int {
	switch {
	case height >= 850:
		return 3
	case height >= 800:
		return 2
	case height >= 750:
		return 1
	}
	return 0
}

// whatsNewCard is the card on Home, under the ways to open a repository.
func (a *app) whatsNewCard(split bool, topInset float32) {
	window := ui.Current()
	ui.DynamicOn(live(func() int {
		if !a.whatsNewUnseen() {
			return 0
		}
		if !split {
			return len(whatsNew())
		}
		return homeNewsRows(window.Size().Get().Height - topInset)
	}), func(rows int) {
		if rows == 0 {
			return
		}
		card := recordGroup(ui.Column().Key("whats-new")).Label(tr("What's new")).Style(s.Width(s.Fill), s.Gap(4), s.Padding(10, 8, 8),
			a.homeFill(homeSurface), s.BorderWidth(1), homeEdge(), cornerRadius(8))
		if !split {
			card.Style(s.MaxWidth(650), s.AlignSelf(s.Center))
		}
		// The rows come in once, not again when the window is resized.
		entering := a.newsIntro == (newsMotion{}) && modalMotionEnabled
		if entering {
			a.newsIntro.laps = newsLaps
		}
		a.newsCardMotion(card)
		card.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 2, 8)).Children(func() {
				a.newsSparkle()
				ui.Text(tr("What's new")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
				link := navButtonBase().Style(homeButtonHover(s.Palette.SurfaceHover), s.Padding(2, 6), cornerRadius(5))
				link.Children(func() {
					ui.Text(tr("See all")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}).OnClick(handler(a.openWhatsNew))
				rowIconButton("Close what's new", "Close. It stays at the foot of Home.", closeIcon, a.whatsNewDone)
			})
			unseen := unseenNews(a.newsInOrder(), ui.Untrack(func() []string { return a.settings.NewsSeen }))
			for i, feature := range unseen[:min(rows, len(unseen))] {
				line := ui.Column().Style(s.Width(s.Fill))
				if entering {
					line.Style(s.Enter(s.Of(s.Opacity(0), s.Translate(-14, 0))), ui.Animate(&ui.Transition{
						Animation: ui.Animation{Duration: newsRowIn, Delay: time.Duration(i+1) * newsRowStep, Ease: ui.EaseOut},
						Opacity:   true, Pose: true,
					}))
				}
				line.Children(func() { a.featureNewsRow(feature, split) })
			}
		})
	})
}

// featureNewsRow is one feature: a button that takes the user there, or plain
// text where there is nothing to open. A brief one keeps its text to one line.
func (a *app) featureNewsRow(feature featureNews, brief bool) {
	ui.DynamicOn(live(func() bool { return a.canTry(feature) }), func(open bool) {
		row := ui.Row()
		if open {
			row = navButtonBase().Label(trf("Try %s", tr(feature.title))).Style(homeButtonHover(s.Palette.SurfaceHover)).
				OnClick(handler(func() { feature.try(a) }))
		}
		row.Key(feature.title).Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(6, 8), cornerRadius(6)).Children(func() {
			ui.Icon(feature.icon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				title := ui.Text(tr(feature.title)).Style(s.FontSize(13), s.TextAlign(s.Start))
				text := ui.Text(tr(feature.text)).Style(s.FontSize(11), s.TextAlign(s.Start), s.TextColor(s.Palette.TextMuted))
				if brief {
					title.Style(s.SingleLine(true), s.Ellipsis("…"))
					text.Style(s.SingleLine(true), s.Ellipsis("…"))
					row.Tooltip(tr(feature.text))
				}
			})
			if open {
				ui.Text(tr("Try it")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), s.NoShrink(true), s.TextColor(s.Palette.Accent))
			}
		})
	})
}

// whatsNewModal lists every feature still told of.
func (a *app) whatsNewModal() {
	modalOverlay(func() bool { return a.whatsNewOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("whats-new/close", "Escape", tr("Close a dialog or cancel the current step")), a.closeWhatsNew)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("What's new")).Style(s.Width(520), s.MaxWidth(s.Percent(94)),
				s.MaxHeight(s.Percent(60)), s.Padding(18), s.Gap(12), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(4))
			panel.OnPressOutside(handler(a.closeWhatsNew))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(sparkIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Text(tr("What's new")).Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close what's new", "Escape", closeIcon, nil, a.closeWhatsNew)
				})
				ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(2),
						themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
						for i, feature := range a.newsInOrder() {
							if i == recentNews {
								ui.Text(tr("Earlier highlights")).Role(ui.RoleHeading).Style(s.FontSize(13), s.FontWeight(s.Bold),
									s.TextColor(s.Palette.TextMuted), s.Padding(16, 8, 6))
							}
							a.featureNewsRow(feature, false)
						}
					})
				})
				ui.Row().Style(s.Justify(s.End)).Children(func() {
					page := projectRepositoryURL + "/releases"
					webPageButton(dialogSecondaryButton, githubIcon, tr("All release notes"), page).OnClick(handler(func() { currentServices().OpenURL(page) }))
				})
			})
		})
	})
}
