package app

import (
	s "github.com/egoist/mygo/style"
	"strings"

	"github.com/egoist/mygo/ui"
)

// settingsSearchOption is navigation metadata, not a second copy of a
// control. Labels and hints stay in the same catalogs as the visible settings.
type settingsSearchOption struct {
	page  int
	label string
	hint  string
}

func settingsPageTitle(page int) string {
	switch page {
	case settingsPageAppearance:
		return "Appearance"
	case settingsPageTypography:
		return "Typography"
	case settingsPageBehavior:
		return "Behavior"
	case settingsPageEditor, settingsPageCodeEditor:
		return "Editor"
	case settingsPageLSP:
		return "LSP"
	case settingsPageWorkspace:
		return "Workspace"
	case settingsPageCache:
		return "Cache"
	case settingsPageNetwork:
		return "Network"
	case settingsPageCommands:
		return "Commands"
	case settingsPageSSHProfiles:
		return "SSH profiles"
	case settingsPageUpdates:
		return "Updates"
	case settingsPageTerminal:
		return "Terminal (Kero)"
	default:
		return "Settings"
	}
}

func settingsPageGlyph(page int) *ui.SVG {
	switch page {
	case settingsPageAppearance:
		return themeIcon
	case settingsPageTypography:
		return fontIcon
	case settingsPageBehavior:
		return commitIcon
	case settingsPageEditor, settingsPageCodeEditor:
		return fileCodeIcon
	case settingsPageLSP:
		return terminalIcon
	case settingsPageWorkspace:
		return worktreesIcon
	case settingsPageCache:
		return trashIcon
	case settingsPageNetwork:
		return plugIcon
	case settingsPageCommands:
		return commandIcon
	case settingsPageSSHProfiles:
		return remotesIcon
	case settingsPageUpdates:
		return updateIcon
	case settingsPageTerminal:
		return terminalIcon
	default:
		return settingsIcon
	}
}

// settingsSearchCatalog lists the stable preferences across all pages. Form
// rows generated from saved profiles or custom commands are represented by
// their field names; their concrete values are never copied into this index.
var settingsSearchCatalog = []settingsSearchOption{
	{settingsPageAppearance, "Language", "Language of the interface"},
	{settingsPageAppearance, "Theme", "Palettes for the whole window"},
	{settingsPageAppearance, "Customize theme", "Build your own theme with a color picker"},
	{settingsPageAppearance, "Recent repositories", "Show the recently opened list on Home"},
	{settingsPageAppearance, "Accent color", "Buttons and highlights"},
	{settingsPageAppearance, "Home background", "An image behind the repository picker"},
	{settingsPageAppearance, "Background opacity", "How strongly the Home image shows"},

	{settingsPageTypography, "Interface font size", "Text size in controls and panes"},
	{settingsPageTypography, "Interface font", "System is the desktop's font"},
	{settingsPageTypography, "Interface spacing", "Padding inside and between controls"},
	{settingsPageTypography, "Buffer font size", "Text size in source files, conflicts, and blame"},
	{settingsPageTypography, "Diff font size", "Text size in diffs"},
	{settingsPageTypography, "Buffer font", "Code buffers; System is monospaced"},
	{settingsPageTypography, "Buffer font weight", "Thickness of the text, 400 is regular"},
	{settingsPageTypography, "Buffer line spacing", "Line height as a multiple of font size"},
	{settingsPageTypography, "Diff font", "Diffs; System is monospaced"},
	{settingsPageTypography, "Diff font weight", "Thickness of the text, 400 is regular"},
	{settingsPageTypography, "Diff line spacing", "Line height as a multiple of font size"},
	{settingsPageTypography, "Corner radius", "Button and panel rounding"},

	{settingsPageBehavior, "Conflict and hunk buttons", "Choose icons, icons with labels, or guided conflict resolution"},
	{settingsPageBehavior, "Show diffs side by side", "Diff reading"},
	{settingsPageBehavior, "Show tabs above diffs", "Diff reading"},
	{settingsPageBehavior, "Review commits and files before pushing", "Show what a push will send, with its diffs, instead of a plain confirmation"},
	{settingsPageBehavior, "Mark moved lines in diffs", "Diff reading"},
	{settingsPageBehavior, "Show the line ending in the Editor", "Show whether a file's lines end in LF or CRLF in the Editor's header, where it can be converted. The palette's Convert line endings commands work either way."},
	{settingsPageBehavior, "Open the Graph on every branch", "The Graph shows all branches when it opens, not only the one checked out. History always shows the checked-out branch."},
	{settingsPageBehavior, "Highlight changed files and folders", "Color the names of uncommitted files, and the folders that hold them, in the Code file tree"},
	{settingsPageBehavior, "Reopen my repositories when the app starts", "Remember the open repository tabs, and open them all again the next time the app starts"},
	{settingsPageBehavior, "Read jj repositories with jj", "Changes and file lists"},
	{settingsPageBehavior, "Resume my workspace", "Reopen each repository on its last page with its filters, selection and scroll position"},
	{settingsPageBehavior, "Wrap long diff lines", "Diff reading"},
	{settingsPageBehavior, "Ignore untracked files", "Changes and file lists"},
	{settingsPageBehavior, "Fold folders that hold only one folder", "Changes and file lists"},
	{settingsPageBehavior, "Keep running in the tray when the window is closed", "Closing the window"},
	{settingsPageBehavior, "Enable keyboard shortcuts", "Keyboard controls"},
	{settingsPageBehavior, "Safety journal", "Save a recovery point before actions so they can be undone"},
	{settingsPageBehavior, "Shortcut notifications", "Show shortcut acknowledgements while keeping Command Log and operation notifications visible."},
	{settingsPageBehavior, "Background fetch", "Fetches every remote while the window is open"},
	{settingsPageBehavior, "Fetch remotes in the background", "Background fetch"},
	{settingsPageBehavior, "Background fetch interval", "Choose a preset or enter a custom interval in minutes"},
	{settingsPageBehavior, "Prune stale remote-tracking branches on fetch", "Fetch pruning"},

	{settingsPageEditor, "Editor command", "Fills in {{filename}} and {{line}}"},
	{settingsPageEditor, "Presets", "Choose the editor buttons' destination"},
	{settingsPageEditor, "Add editor", "Add a custom external editor"},
	{settingsPageEditor, "Line numbers", "Absolute, relative, or hidden"},
	{settingsPageEditor, "Whitespace", "Choose which spaces and tabs are visible"},
	{settingsPageEditor, "Wrap long lines", "Built-in editor preferences"},
	{settingsPageEditor, "Auto-close brackets and quotes", "Built-in editor preferences"},
	{settingsPageEditor, "Inlay hints", "Built-in editor preferences"},
	{settingsPageEditor, "Semantic highlighting", "Built-in editor preferences"},
	{settingsPageEditor, "Minimap", "Built-in editor preferences"},
	{settingsPageEditor, "Sticky symbol header", "Built-in editor preferences"},
	{settingsPageEditor, "Use Zoekt code search", "Build a local full-text index for repository files"},
	{settingsPageEditor, "Search exclusions", "Folders skipped by content search and by the search index"},
	{settingsPageEditor, "Skip dependencies and generated folders automatically", "Search exclusions"},
	{settingsPageEditor, "Excluded folder", "Add a folder to the search exclusions"},
	{settingsPageEditor, "Keyboard shortcuts", "Customize built-in editor key bindings"},

	{settingsPageLSP, "Language servers", "Language Server Protocol detection, executable paths, and installation"},

	{settingsPageWorkspace, "Workspace sections", "The tabs the sidebar lists"},
	{settingsPageWorkspace, "Sidebar tabs", "Click to toggle; drag to reorder"},
	{settingsPageWorkspace, "Sidebar counts", "Choose which tabs show their item count"},
	{settingsPageWorkspace, "Toolbar buttons", "Choose which global actions stay visible"},
	{settingsPageWorkspace, "Header toolbar", "Repository, editor, and application actions"},
	{settingsPageWorkspace, "Status bar", "Command, pull request, terminal, and help actions"},
	{settingsPageWorkspace, "Default terminal position", "Where new terminal docks open"},
	{settingsPageWorkspace, "Terminal follows the app theme", "Use the colors of the app theme instead of the dark terminal"},
	{settingsPageWorkspace, "Repository start", "Choose the first page for newly opened repositories"},
	{settingsPageWorkspace, "Start page", "The first page of a repository you open"},

	{settingsPageTerminal, "Terminal (Kero)", "Kero terminal appearance and behavior"},
	{settingsPageTerminal, "Terminal preview", "Live preview of the terminal font and theme"},
	{settingsPageTerminal, "Font", "Terminal font"},
	{settingsPageTerminal, "Font family", "Terminal font"},
	{settingsPageTerminal, "Font size", "Terminal font size"},
	{settingsPageTerminal, "Font weight", "Terminal font weight"},
	{settingsPageTerminal, "Cell width", "Terminal cell width"},
	{settingsPageTerminal, "Line height", "Terminal line height"},
	{settingsPageTerminal, "Ligatures", "Terminal font ligatures"},
	{settingsPageTerminal, "Font features", "Terminal font OpenType features"},
	{settingsPageTerminal, "Thicken", "Terminal font thicken"},
	{settingsPageTerminal, "Dim unfocused terminals", "Terminal dim unfocused"},
	{settingsPageTerminal, "Minimum contrast", "Terminal minimum contrast"},
	{settingsPageTerminal, "Cursor", "Terminal cursor"},
	{settingsPageTerminal, "Cursor shape", "Terminal cursor shape"},
	{settingsPageTerminal, "Blink", "Terminal cursor blink"},
	{settingsPageTerminal, "Input", "Terminal input"},
	{settingsPageTerminal, "Option as Alt", "Terminal option as alt"},
	{settingsPageTerminal, "Copy on select", "Terminal copy on select"},
	{settingsPageTerminal, "Right click action", "Terminal right click action"},
	{settingsPageTerminal, "Clipboard read", "Terminal clipboard read"},
	{settingsPageTerminal, "Scrolling", "Terminal scrolling"},
	{settingsPageTerminal, "Wheel scroll rows", "Terminal wheel scroll rows"},
	{settingsPageTerminal, "Trackpad scroll multiplier", "Terminal trackpad scroll multiplier"},
	{settingsPageTerminal, "Terminal theme", "Terminal theme"},
	{settingsPageTerminal, "Light theme", "Terminal light theme"},
	{settingsPageTerminal, "Dark theme", "Terminal dark theme"},

	{settingsPageCache, "Cache", "Zoekt code-search indexes and downloaded author avatars"},
	{settingsPageCache, "Manage repositories", "Choose a repository's search index to clear"},
	{settingsPageCache, "Refresh cache size", "Remeasure disk usage"},
	{settingsPageCache, "Clear cache", "Delete Zoekt indexes and cached avatars"},
	{settingsPageCache, "Zoekt search indexes", "Full-text Code Search disk usage"},
	{settingsPageCache, "Cached avatars", "Commit-author images"},
	{settingsPageCache, "Index size limit", "The most source content one repository may put into its search index"},

	{settingsPageNetwork, "Network", "Proxy settings for lazyGitGo and Git"},
	{settingsPageNetwork, "Software proxy", "HTTP, HTTPS or SOCKS5 proxy for lazyGitGo's own network requests and the commands it starts"},
	{settingsPageNetwork, "Git proxy", "Global Git proxy, written to Git's http.proxy and https.proxy configuration"},
	{settingsPageNetwork, "Apply", "Save the proxy setting"},
	{settingsPageNetwork, "Clear", "Remove the proxy setting"},

	{settingsPageCommands, "Custom commands", "Your own keys for shell commands in this repository"},
	{settingsPageCommands, "Name", "Shown in the commands menu and the shortcut list"},
	{settingsPageCommands, "Command", "Run with your shell in the repository root"},
	{settingsPageCommands, "Shortcut", "Optional key binding for a custom command"},

	{settingsPageSSHProfiles, "SSH profiles", "Remote Git workspaces, without credentials in settings"},
	{settingsPageSSHProfiles, "Profile name", "A label for this connection"},
	{settingsPageSSHProfiles, "Host", "DNS name or IP address, without a port"},
	{settingsPageSSHProfiles, "Username", "Remote login name"},
	{settingsPageSSHProfiles, "Port", "SSH defaults to 22"},
	{settingsPageSSHProfiles, "Authentication", "Agent, private key, or password"},
	{settingsPageSSHProfiles, "Private key", "A path on this machine"},
	{settingsPageSSHProfiles, "Key passphrase", "Leave blank to keep the saved passphrase"},
	{settingsPageSSHProfiles, "Password", "Leave blank to keep the saved password"},
	{settingsPageSSHProfiles, "Default remote folder", "Absolute, ~, or ~/folder"},

	{settingsPageUpdates, "Updates", "Application updates"},
	{settingsPageUpdates, "Version", "Current application version"},
	{settingsPageUpdates, "Update status", "Check for a newer application version"},
	{settingsPageUpdates, "Repository", "Project page on GitHub"},
}

// settingsSearchMatches matches every word against both source and
// localized strings, without touching or constructing any settings page.
func settingsSearchMatches(query string) []settingsSearchOption {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(words) == 0 {
		return nil
	}
	matches := make([]settingsSearchOption, 0, len(settingsSearchCatalog))
	for _, option := range settingsSearchCatalog {
		page := settingsPageTitle(option.page)
		haystack := strings.ToLower(strings.Join([]string{
			option.label, option.hint, page,
			tr(option.label), tr(option.hint), tr(page),
		}, " "))
		matched := true
		for _, word := range words {
			if !strings.Contains(haystack, word) {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, option)
		}
	}
	return matches
}

func (a *app) chooseSettingsSearchResult(option settingsSearchOption) {
	a.stopEditorShortcutRecording()
	a.settingsUI.page = option.page
	if option.page == settingsPageTypography {
		// The page shows one group at a time: the one the setting is in.
		switch {
		case strings.HasPrefix(option.label, "Buffer"):
			a.typographyTabSignal().Set(typographyTabCode)
		case strings.HasPrefix(option.label, "Diff"):
			a.typographyTabSignal().Set(typographyTabDiff)
		default:
			a.typographyTabSignal().Set(typographyTabInterface)
		}
	}
	a.settingsUI.revealShortcuts = false
	seekSetting(option.label)
	a.settingsUI.searchQuery = ""
}

// settingsSearchInput lives in the dialog header so it never takes vertical
// room from the category rail or pushes its title into the next row.
func (a *app) settingsSearchInput() {
	// The common search field: its magnifier and clear action sit inside it.
	ui.Row().Style(s.Width(285), s.MinWidth(0), s.Align(s.Center)).Children(func() {
		field := ui.SearchField(bind(&a.settingsUI.searchQuery)).Placeholder(tr("Find an option by name or description"))
		a.settingsUI.searchInput = recordedField(field.Element).Label(tr("Search settings")).Style(s.Grow(1), s.MinWidth(0))
	})
}

func (a *app) settingsSearchResults() {
	ui.DynamicOn(live(func() string { return strings.TrimSpace(a.settingsUI.searchQuery) }), func(query string) {
		matches := settingsSearchMatches(query)
		if len(matches) == 0 {
			listSearchEmpty("No settings match your search")
			return
		}
		rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
		muted := s.TextColor(s.Palette.TextMuted)
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(2, 8, 8, 2), s.NoShrink(true)).Children(func() {
				for _, option := range matches {
					page := settingsPageTitle(option.page)
					button := navButtonBase().Label(tr(option.label) + " — " + tr(page)).
						OnClick(handler(func() { a.chooseSettingsSearchResult(option) }))
					button.Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(12), s.Padding(10, 12), s.NoShrink(true),
						rounded, s.Hover(s.Background(s.Palette.SurfaceHover)))
					if option.hint != "" {
						button.Tooltip(tr(option.hint))
					}
					button.Children(func() {
						ui.Box().Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center),
							rounded, s.Background(s.Palette.Accent.Alpha(0.1))).Children(func() {
							ui.Icon(settingsPageGlyph(option.page)).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(tr(option.label)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
							if option.hint != "" {
								ui.Text(tr(option.hint)).Style(muted, smallText(1), s.SingleLine(true))
							}
						})
						ui.Text(tr(page)).Style(muted, smallText(1), s.SingleLine(true))
						ui.Icon(chevronRightIcon).Style(s.FontSize(14), muted)
					})
				}
			})
		})
	})
}
