package app

import (
	"fmt"
	"path/filepath"
)

// worktreeCommandSpecs lists the repository's other worktrees as commands, so
// one is a few letters away from anywhere: Enter opens it in a tab of its own,
// and Tab offers a terminal in it, a new worktree from it, or its path.
func worktreeCommandSpecs(a *app) []commandSpec {
	if a.jjMode() {
		return nil
	}
	var specs []commandSpec
	for _, worktree := range a.snapshot.Worktrees {
		if worktree.Current || worktree.Missing || len(specs) >= 40 {
			continue
		}
		worktree := worktree
		name := worktree.Name
		if name == "" {
			name = filepath.Base(worktree.Path)
		}
		detail := worktree.Path
		keywords := []string{"worktree", "workspace", "open", worktree.Path, worktree.Branch}
		var badges []commandBadge
		if worktree.Branch != "" {
			badges = append(badges, commandBadge{Text: worktree.Branch, Muted: true})
		}
		if worktree.Main {
			badges = append(badges, commandBadge{Text: "Main", Muted: true})
		}
		specs = append(specs, commandSpec{
			ID: commandID("worktrees/open/" + worktree.Path), Label: "Open worktree: " + name, Format: "Open worktree: %s", FormatArgs: []string{name},
			Detail: detail, Badges: badges, Keywords: keywords, Group: commandGroupWorktrees, Glyph: worktreesIcon, Resolve: repositoryState,
			Run: func(ctx commandContext) { ctx.App.openWorktree(worktree) },
			Actions: []commandAction{
				{Label: "Open a terminal in it", Run: func(ctx commandContext) { ctx.App.openWorktreeTerminal(worktree) }},
				{Label: "Start a new worktree from it", Run: func(ctx commandContext) { ctx.App.beginWorktreeFrom(worktree) }},
				{Label: "Copy its path", Run: func(ctx commandContext) { ctx.App.notifyCopied(ctx.App.services, "worktree path", worktree.Path) }},
			},
		})
	}
	return specs
}

// settingsPaletteSpecs answers the ',' mode: the settings whose name, hint or
// page matches, each leading to its page with the setting brought into view.
// With nothing typed it lists the pages.
func settingsPaletteSpecs(a *app, rest string) []commandSpec {
	var specs []commandSpec
	if rest == "" {
		seen := map[string]bool{}
		for _, option := range settingsSearchCatalog {
			title := settingsPageTitle(option.page)
			if seen[title] || a.jjMode() && jjHidesSetting(settingsSearchOption{page: option.page}) {
				continue
			}
			seen[title] = true
			page := option.page
			specs = append(specs, commandSpec{
				ID: commandID(fmt.Sprintf("settings/page/%d", page)), Label: title, Detail: "Open this settings page", NoFilter: true,
				Group: commandGroupApplication, Prefix: ',', Glyph: settingsPageGlyph(page), Resolve: appState,
				Run: func(ctx commandContext) { ctx.App.openSettingsSection(page) },
			})
		}
		return specs
	}
	for _, option := range settingsSearchMatches(rest, a.jjMode()) {
		option := option
		specs = append(specs, commandSpec{
			ID: commandID("settings/find/" + option.label), Label: option.label, Detail: option.hint,
			Badges: []commandBadge{{Text: settingsPageTitle(option.page), Muted: true}}, NoFilter: true,
			Group: commandGroupApplication, Prefix: ',', Glyph: settingsPageGlyph(option.page), Resolve: appState,
			Run: func(ctx commandContext) {
				ctx.App.openSettings()
				ctx.App.chooseSettingsSearchResult(option)
			},
		})
		if len(specs) >= 40 {
			break
		}
	}
	return specs
}
