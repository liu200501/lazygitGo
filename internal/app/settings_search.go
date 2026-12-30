package app

import (
	"reflect"
	"strings"

	s "github.com/egoist/mygo/style"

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
		return "Text & fonts"
	case settingsPageLayout:
		return "Layout & density"
	case settingsPageBehavior:
		return "Behavior"
	case settingsPageEditor, settingsPageCodeEditor:
		return "Editor"
	case settingsPageLSP:
		return "LSP"
	case settingsPageTerminal:
		return "Terminal"
	case settingsPageTerminalKero:
		return "Terminal (Kero)"
	case settingsPageWorkspace:
		return "Workspace"
	case settingsPageCache:
		return "Storage & cache"
	case settingsPageNetwork:
		return "Network"
	case settingsPageCommands:
		return "Commands"
	case settingsPageHooks:
		return "Hooks"
	case settingsPageIdentities:
		return "Git identities"
	case settingsPageSSHProfiles:
		return "SSH profiles"
	case settingsPageAbout:
		return "About"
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
	case settingsPageLayout:
		return layoutIcon
	case settingsPageBehavior:
		return commitIcon
	case settingsPageEditor, settingsPageCodeEditor:
		return fileCodeIcon
	case settingsPageLSP:
		return languageServerOnlineIcon
	case settingsPageTerminal:
		return terminalIcon
	case settingsPageTerminalKero:
		return terminalIcon
	case settingsPageWorkspace:
		return worktreesIcon
	case settingsPageCache:
		return trashIcon
	case settingsPageNetwork:
		return plugIcon
	case settingsPageCommands:
		return commandIcon
	case settingsPageHooks:
		return hookIcon
	case settingsPageIdentities:
		return identityIcon
	case settingsPageSSHProfiles:
		return remotesIcon
	case settingsPageAbout:
		return updateIcon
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
	{settingsPageAppearance, "Accent color", "Buttons and highlights"},
	{settingsPageAppearance, "Working color", "The progress line, spinner and text of running work"},
	{settingsPageAppearance, "Background effect", "An animated scene behind the window"},
	{settingsPageAppearance, "Effect in light themes", "The effects are made for dark themes"},
	{settingsPageAppearance, "Animate when unfocused", "Keep the effect moving while you work in another window"},
	{settingsPageAppearance, "Wind direction", "Which way the wind blows what falls"},
	{settingsPageAppearance, "Time on the ground", "How long what has fallen stays before it fades"},
	{settingsPageAppearance, "Snow depth", "How high the snow piles up, 0 for none"},
	{settingsPageAppearance, "Boats on the water", "How many there are, 0 for none; from two on, one is a ferry"},
	{settingsPageAppearance, "Fireworks display", "A festival with a finale, or an endless random sky"},
	{settingsPageAppearance, "Tree position", "Which side of the window the tree stands on"},
	{settingsPageAppearance, "Viewpoint", "Straight ahead, or up into the tree as it all falls toward you"},
	{settingsPageAppearance, "Wind strength", "How hard the wind blows at the tree and what falls from it, 0 for a still day"},
	{settingsPageAppearance, "Riverside", "Seen across a river that mirrors them, with lanterns on the far shore"},
	{settingsPageAppearance, "Effect speed", "How fast the scene moves"},
	{settingsPageAppearance, "Effect amount", "How much of it there is at once"},
	{settingsPageAppearance, "Lightning", "A soft light far off in the clouds now and then"},
	{settingsPageAppearance, "Star motion", "Drift across the window, or come toward you as you fly on through space"},
	{settingsPageAppearance, "Star speed", "How fast the stars move and twinkle"},
	{settingsPageAppearance, "Star direction", "Which way the stars drift"},
	{settingsPageAppearance, "Rain direction", "Which way the wind blows the rain"},
	{settingsPageAppearance, "Rain speed", "How fast the drops fall"},
	{settingsPageAppearance, "Rain amount", "From a few drops up to a downpour"},
	{settingsPageAppearance, "Rain bounce", "How high the drops splash"},
	{settingsPageAppearance, "Ripple size", "How far the rings spread"},
	{settingsPageAppearance, "Ripple height", "How open the rings look"},
	{settingsPageAppearance, "Ripple brightness", "How clearly the rings show"},
	{settingsPageAppearance, "Ripple depth", "How far the rings sink into the floor"},
	{settingsPageAppearance, "Ripple rings", "How many rings follow one another"},
	{settingsPageAppearance, "Home background", "Images behind the repository picker. Up to three are kept; click one to show it."},
	{settingsPageAppearance, "Home image in tabs", "The Home image behind open repositories too"},
	{settingsPageAppearance, "Background opacity", "How strongly the Home image shows"},

	{settingsPageTypography, "Interface font size", "Text size in controls and panes"},
	{settingsPageTypography, "Interface font", "System is the desktop's font"},
	{settingsPageLayout, "Interface spacing", "Padding inside and between controls"},
	{settingsPageTypography, "Buffer font size", "Text size in source files, conflicts, and blame"},
	{settingsPageTypography, "Diff font size", "Text size in diffs"},
	{settingsPageTypography, "Buffer font", "Code buffers; System is monospaced"},
	{settingsPageTypography, "Buffer font weight", "Thickness of the text, 400 is regular"},
	{settingsPageTypography, "Buffer line spacing", "Line height as a multiple of font size"},
	{settingsPageTypography, "Diff font", "Diffs; System is monospaced"},
	{settingsPageTypography, "Diff font weight", "Thickness of the text, 400 is regular"},
	{settingsPageTypography, "Diff line spacing", "Line height as a multiple of font size"},
	{settingsPageLayout, "Corner radius", "Button and panel rounding"},
	{settingsPageLayout, "Square corners", "Sharp corners on every control and panel, whatever the corner radius"},
	{settingsPageLayout, "Raised edges", "A light and a dark edge that make buttons and panels look raised"},
	{settingsPageLayout, "Button borders", "An outline around every icon button"},
	{settingsPageLayout, "Panel shadows", "A soft shadow under the panes"},
	{settingsPageLayout, "Panel gap", "Space between two panels, in pixels"},
	{settingsPageLayout, "List row height", "Height of each row in the Changes and Editor file lists"},
	{settingsPageLayout, "Author picture size", "Size of the author's picture on commits, branches, stashes, pull requests, issues and the user banner"},

	{settingsPageBehavior, "Conflict and hunk buttons", "Choose icons, icons with labels, or guided conflict resolution"},
	{settingsPageBehavior, "Show diffs side by side", "Diff reading"},
	{settingsPageBehavior, "Show tabs above diffs", "Diff reading"},
	{settingsPageBehavior, "Review commits and files before pushing", "Show what a push will send, with its diffs, instead of a plain confirmation"},
	{settingsPageBehavior, "Mark moved lines in diffs", "Diff reading"},
	{settingsPageBehavior, "Fold diffs by function", "Diff reading"},
	{settingsPageBehavior, "Show the line ending in the Editor", "Show whether a file's lines end in LF or CRLF in the Editor's header, where it can be converted. The palette's Convert line endings commands work either way."},
	{settingsPageBehavior, "Open the Graph on every branch", "The Graph shows all branches when it opens, not only the one checked out. History always shows the checked-out branch."},
	{settingsPageBehavior, "Show line changes beside commits", "Six squares at the end of a commit in the lists, green for added and red for deleted lines. Turn it off and Git no longer counts the lines of each commit on screen, which is less work in a large repository or over SSH."},
	{settingsPageBehavior, "Show every file of a commit", "A Files at this commit tab beside a commit's changes, with every file the repository had then. Turn it off to show only the diff."},
	{settingsPageBehavior, "Show commit types as tags", "The type a commit starts with, such as feat: or fix:, becomes a colored tag wherever commits are listed or opened. Turn it off to read commits as they were written."},
	{settingsPageBehavior, "Custom commit tags", "Tags by the start of a commit title: your own, and those of feat, fix and the like"},
	{settingsPageBehavior, "Highlight changed files and folders", "Color the names of uncommitted files, and the folders that hold them, in the Code file tree"},
	{settingsPageBehavior, "Read jj repositories with jj", "Changes and file lists"},
	{settingsPageBehavior, "Resume my workspace", "Reopen the repositories that were open when the app starts, and each one on its last page with its filters, selection and scroll position"},
	{settingsPageBehavior, "Open repositories at most", "How many repositories one window can hold in tabs. Tabs that are not on screen give their memory back and are read again when you return."},
	{settingsPageBehavior, "Recent repositories at most", "How many recent repositories are remembered. Pinned ones and those under More always stay. With a lower number, the oldest leave the list the next time you open a repository."},
	{settingsPageBehavior, "Recent repositories in view", "How many recent repositories Home shows before the list scrolls. Auto shows as many as the window has room for."},
	{settingsPageBehavior, "Show user banner", "Your Git name and email at the bottom of the workspace sidebar"},
	{settingsPageBehavior, "Show email in user banner", "Show your Git email under your name in the user banner"},
	{settingsPageBehavior, "Show recent repositories", "Show the recently opened list on Home"},
	{settingsPageBehavior, "Show email on Home", "Show your Git email beside the Git version at the bottom of Home"},
	{settingsPageBehavior, "Wrap long diff lines", "Diff reading"},
	{settingsPageBehavior, "Ignore untracked files", "Changes and file lists"},
	{settingsPageBehavior, "Fold folders that hold only one folder", "Changes and file lists"},
	{settingsPageBehavior, "Keep running in the tray when the window is closed", "Closing the window"},
	{settingsPageBehavior, "System notifications", "Long actions, review requests and checks"},
	{settingsPageBehavior, "Show system notifications", "Long actions, review requests and checks"},
	{settingsPageBehavior, "When a long action finishes", "System notifications"},
	{settingsPageBehavior, "When my review is requested", "System notifications"},
	{settingsPageBehavior, "When the checks of my requests finish", "System notifications"},
	{settingsPageBehavior, "Send a test notification", "System notifications"},
	{settingsPageBehavior, "Keep the computer awake during long work", "A clone, fetch, pull, push, file transfer or bisect test run is not cut short by sleep. The display may still turn off."},
	{settingsPageBehavior, loginStartLabel, "Start lazygitGo with the computer, ready in the tray"},
	{settingsPageBehavior, "Enable keyboard shortcuts", "Keyboard controls"},
	{settingsPageBehavior, windowShortcutLabel, "A global shortcut that brings the window to the front, or hides it"},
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
	{settingsPageEditor, "Show whitespace markers", "Draw dots for indentation spaces and arrows for tabs without selecting them"},
	{settingsPageEditor, "Whitespace", "Choose which spaces and tabs are visible"},
	{settingsPageEditor, "Wrap long lines", "Built-in editor preferences"},
	{settingsPageEditor, "Auto-close brackets and quotes", "Built-in editor preferences"},
	{settingsPageEditor, "Inlay hints", "Built-in editor preferences"},
	{settingsPageEditor, "Semantic highlighting", "Built-in editor preferences"},
	{settingsPageEditor, "Minimap", "Built-in editor preferences"},
	{settingsPageEditor, "Error Lens", "Built-in editor preferences"},
	{settingsPageEditor, "Sticky symbol header", "Built-in editor preferences"},
	{settingsPageEditor, "Format on save", "Formats a file you save with the shortcut, with its formatter command or language server. Auto-save does not format."},
	{settingsPageEditor, "Organize imports on save", "Sorts the imports of a file you save with the shortcut and removes unused ones, when its language server can."},
	{settingsPageEditor, "Column rulers", "Columns to draw a line at, as 80, 120. Empty for none."},
	{settingsPageEditor, "Complete words without a language server", "Suggests the words of the open files where no language server completes. Text and Markdown files wait for the completion shortcut."},
	{settingsPageEditor, "Change a tag's start and end together", "Renames the matching HTML or JSX tag as you type, when the file's language server can."},
	{settingsPageEditor, "Check spelling in Markdown", "Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them."},
	{settingsPageEditor, "Load web videos in Markdown", "Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it."},
	{settingsPageEditor, "Formatters", "Choose what formats which files, such as Prettier or Ruff. The first rule that matches a file is used; without one, its language server formats it."},
	{settingsPageEditor, "Code snippets", "Type a prefix and press Tab, or choose it in the completion list, to insert its text"},
	{settingsPageEditor, "Code search engine", "Flit, the built-in full-text index for repository files"},
	{settingsPageEditor, "Search exclusions", "Folders skipped by content search and by the search index"},
	{settingsPageEditor, "Skip dependencies and generated folders automatically", "Search exclusions"},
	{settingsPageEditor, "Excluded folder", "Add a folder to the search exclusions"},
	{settingsPageEditor, "Keyboard shortcuts", "Customize built-in editor key bindings"},

	{settingsPageTerminal, "Default terminal position", "Where new terminal docks open"},
	{settingsPageTerminal, "Default shell", "The program new local terminals start, such as fish, bash, zsh or PowerShell"},
	{settingsPageTerminal, "Start folder", "Where new terminals in the workspaces start"},
	{settingsPageTerminal, "Terminal follows the app theme", "Use the colors of the app theme instead of the dark terminal"},
	{settingsPageTerminal, "Fade the splits you are not in", "In a tab with splits, the terminals without the keyboard are paler"},
	{settingsPageTerminal, "Tabs of the folder panel", "Click to toggle; drag to reorder"},
	{settingsPageTerminal, "Keep the folder panel open between workspaces", "When you choose another workspace, the panel stays open and shows its folder. Otherwise each workspace remembers whether its panel was open. A pinned panel always stays."},
	{settingsPageTerminal, "CPU and memory in the folder panel", "Shows what lazygitGo uses at the bottom of the panel beside the terminals"},
	{settingsPageTerminal, "Copy on select", "Selecting text in a terminal copies it to the clipboard"},
	{settingsPageTerminal, "Copy or paste with a right click", "A right click copies the selection, or pastes when nothing is selected, instead of opening the menu"},
	{settingsPageTerminal, "Notify when something is copied", "Says so in the app when something was copied, in a terminal or anywhere else"},
	{settingsPageTerminal, "Keep terminals running in the background", "New terminals go on when you close their repository's tab, and when lazygitGo quits or updates. Open the repository again to return to them. On an SSH host or in a container this needs Python 3 there, and they also outlast a lost connection."},
	{settingsPageTerminal, "Restore terminals that have ended", "When you open a repository again, also after the computer restarted, its terminal tabs, splits, names and folders come back with new shells. What ran in them does not."},
	{settingsPageTerminal, "Start every workspace with the app", "The terminals of all workspaces start when lazygitGo opens. Turned off, only the workspace you have open starts, and each other one when you choose it. Terminals kept running in the background go on either way."},
	{settingsPageTerminal, "Start coding agents again", "An agent that ran in a restored terminal is started again. Claude Code, Codex, OpenCode, Pi and Grok go on with the same conversation, and others once you install the hook below."},
	{settingsPageTerminal, "Conversations of other agents", "Lets Copilot, Cursor, Droid, Qwen Code and others go on with their conversation too, and tells apart two OpenCode or Pi in one folder"},
	{settingsPageTerminal, "Restore the text of terminals", "After the computer restarted, a restored terminal begins with what the old one showed. The text is saved in files on this computer, passwords and keys on screen included."},
	{settingsPageTerminal, "Earlier terminals", "Copies of your tabs, splits and workspaces, for when some were closed by mistake"},
	{settingsPageTerminal, "Prefix key", "Press it, then one more key, as in tmux: c opens a tab, v and - split, h j k l move, [ is copy mode, ? lists all. The shell no longer gets the prefix unless you press it twice."},
	{settingsPageTerminal, "Terminal shortcuts", "Keys that work while the keyboard is in a terminal; the defaults are herdr's"},
	{settingsPageTerminal, "When an agent needs you", "A coding agent asks a question or for permission"},
	{settingsPageTerminal, "When an agent is done", "A coding agent has finished its work"},
	{settingsPageTerminal, "When a long command finishes", "A command in a local terminal that took over 10 seconds has ended while you were in another app"},
	{settingsPageTerminal, "When a program in a terminal asks to", "Notifications that programs send, also over SSH"},

	{settingsPageLSP, "Language servers", "Language Server Protocol detection, executable paths, and installation"},

	{settingsPageWorkspace, "Workspace sections", "The tabs the sidebar lists"},
	{settingsPageWorkspace, "Sidebar tabs", "Click to toggle; drag to reorder"},
	{settingsPageWorkspace, "Sidebar counts", "Choose which tabs show their item count"},
	{settingsPageWorkspace, "Toolbar buttons", "Choose which global actions stay visible"},
	{settingsPageWorkspace, "Header toolbar", "Repository, editor, and application actions"},
	{settingsPageWorkspace, "Status bar", "Command, pull request, terminal, and help actions"},
	{settingsPageWorkspace, "Repository start", "Choose the first page for newly opened repositories"},
	{settingsPageWorkspace, "Git LFS", "Where git finds git-lfs when it is not on the app's PATH"},
	{settingsPageWorkspace, "git-lfs path", "Executable or its folder; empty uses PATH"},
	{settingsPageWorkspace, "Containers", "Where Docker and Podman are when the app cannot find them"},
	{settingsPageWorkspace, "jj path", "Executable or its folder; empty looks for it"},
	{settingsPageWorkspace, "Docker path", "Executable or its folder; empty looks for it"},
	{settingsPageWorkspace, "Podman path", "Executable or its folder; empty looks for it"},
	{settingsPageWorkspace, "Start page", "The first page of a repository with no saved place to return to"},

	{settingsPageTerminalKero, "Terminal (Kero)", "Kero terminal appearance and behavior"},
	{settingsPageTerminalKero, "Terminal preview", "Live preview of the terminal font and theme"},
	{settingsPageTerminalKero, "Font", "Terminal font"},
	{settingsPageTerminalKero, "Font family", "Terminal font"},
	{settingsPageTerminalKero, "Font size", "Terminal font size"},
	{settingsPageTerminalKero, "Font weight", "Terminal font weight"},
	{settingsPageTerminalKero, "Cell width", "Terminal cell width"},
	{settingsPageTerminalKero, "Line height", "Terminal line height"},
	{settingsPageTerminalKero, "Ligatures", "Terminal font ligatures"},
	{settingsPageTerminalKero, "Font features", "Terminal font OpenType features"},
	{settingsPageTerminalKero, "Thicken", "Terminal font thicken"},
	{settingsPageTerminalKero, "Dim unfocused terminals", "Terminal dim unfocused"},
	{settingsPageTerminalKero, "Minimum contrast", "Terminal minimum contrast"},
	{settingsPageTerminalKero, "Cursor", "Terminal cursor"},
	{settingsPageTerminalKero, "Cursor shape", "Terminal cursor shape"},
	{settingsPageTerminalKero, "Blink", "Terminal cursor blink"},
	{settingsPageTerminalKero, "Input", "Terminal input"},
	{settingsPageTerminalKero, "Option as Alt", "Terminal option as alt"},
	{settingsPageTerminalKero, "Copy on select", "Terminal copy on select"},
	{settingsPageTerminalKero, "Right click action", "Terminal right click action"},
	{settingsPageTerminalKero, "Clipboard read", "Terminal clipboard read"},
	{settingsPageTerminalKero, "Scrolling", "Terminal scrolling"},
	{settingsPageTerminalKero, "Wheel scroll rows", "Terminal wheel scroll rows"},
	{settingsPageTerminalKero, "Trackpad scroll multiplier", "Terminal trackpad scroll multiplier"},
	{settingsPageTerminalKero, "Terminal theme", "Terminal theme"},
	{settingsPageTerminalKero, "Light theme", "Terminal light theme"},
	{settingsPageTerminalKero, "Dark theme", "Terminal dark theme"},

	{settingsPageCache, "Cache", "Flit code-search indexes and downloaded author avatars"},
	{settingsPageCache, "Manage repositories", "Choose a repository's search index to clear"},
	{settingsPageCache, "Refresh cache size", "Remeasure disk usage"},
	{settingsPageCache, "Clear cache", "Delete Flit indexes and cached avatars"},
	{settingsPageCache, "Flit search indexes", "Full-text Code Search disk usage"},
	{settingsPageCache, "Cached avatars", "Commit-author images"},
	{settingsPageCache, "Index size limit", "The most source content one repository may put into its search index"},
	{settingsPageCache, "Export and import settings", "One file with your themes, shortcuts, hooks, commands and preferences, for another computer"},

	{settingsPageNetwork, "Network", "Proxy settings for lazyGitGo and Git"},
	{settingsPageNetwork, "Software proxy", "HTTP, HTTPS or SOCKS5 proxy for lazyGitGo's own network requests and the commands it starts"},
	{settingsPageNetwork, "Git proxy", "Global Git proxy, written to Git's http.proxy and https.proxy configuration"},
	{settingsPageNetwork, "Apply", "Save the proxy setting"},
	{settingsPageNetwork, "Clear", "Remove the proxy setting"},

	{settingsPageCommands, "Custom commands", "Your own keys for shell commands in this repository"},
	{settingsPageCommands, "Name", "Shown in the commands menu and the shortcut list"},
	{settingsPageCommands, "Command", "Run with your shell in the repository root"},
	{settingsPageCommands, "Shortcut", "Optional key binding for a custom command"},
	{settingsPageHooks, "Run hooks", "Turn every hook off without losing them"},
	{settingsPageHooks, "Add hook", "Choose a check to add"},
	{settingsPageHooks, "Import hooks", "Add hooks from JSON that you paste"},
	{settingsPageHooks, "Reset hooks", "Go back to the built-in hooks"},
	{settingsPageHooks, "Test hooks", "Run the enabled hooks on the branch that is checked out"},

	{settingsPageIdentities, "Git identities", "Who your commits are from, by folder or by server"},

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

	{settingsPageAbout, "Updates", "Application updates"},
	{settingsPageAbout, "Version", "Current application version"},
	{settingsPageAbout, "Update status", "Check for a newer application version"},
	{settingsPageAbout, "Repository", "Project page on GitHub"},
	{settingsPageAbout, "Diagnostics", "Crash logs and version details in one text file, to read or attach to an issue. Nothing is sent."},
	{settingsPageAbout, "Great thanks to", "The open source projects lazygitGo is made with"},
	{settingsPageAbout, "Open source licenses", "The work of others in lazygitGo, with its licenses"},
	{settingsPageAbout, "Feedback", "Report a problem on GitHub"},
}

// settingsSearchKeywords are the other words people look a setting up by: what
// it is called elsewhere, or what it does. They are matched beside the label,
// the hint and the page, and never shown.
var settingsSearchKeywords = map[string]string{
	"Panel gap":                 "margin spacing space between cards islands gutter gap padding",
	"Corner radius":             "rounded round border radius curve roundness",
	"Square corners":            "sharp flat rounded radius straight",
	"Raised edges":              "bevel 3d edge highlight shadow classic",
	"Button borders":            "outline frame border",
	"Panel shadows":             "shadow drop elevation depth",
	"List row height":           "density compact row size lines",
	"Author picture size":       "avatar icon user photo author picture size small large",
	"Interface spacing":         "padding density margin gap",
	"Accent color":              "colour highlight primary brand",
	"Working color":             "colour progress bar line spinner loading busy running",
	"Theme":                     "dark light colour palette skin mode",
	"Interface font size":       "text zoom bigger smaller scale ui size",
	"Interface font":            "typeface family text",
	"Language":                  "locale translation i18n english chinese",
	"Home background":           "wallpaper image picture start page",
	"Show diffs side by side":   "split unified two columns layout",
	"Wrap long diff lines":      "word wrap soft wrap horizontal scroll",
	"Wrap long lines":           "word wrap soft wrap horizontal scroll",
	"Mark moved lines in diffs": "moved relocated lines",
	"Fold diffs by function":    "function method fold collapse outline",
	"Run hooks":                 "pre-commit pre-push git hooks checks",
	"Background fetch":          "auto fetch refresh remote polling",
	"Safety journal":            "undo recovery backup restore",
	"Keep running in the tray when the window is closed": "quit exit close minimize background",
	"System notifications":                               "desktop alert banner notify notification center",
	"When a long action finishes":                        "desktop alert notify clone fetch pull push done",
	"When my review is requested":                        "desktop alert notify pull merge request reviewer",
	"When the checks of my requests finish":              "desktop alert notify ci pipeline build status pull merge request",
	"Keep the computer awake during long work":           "sleep suspend power caffeinate idle",
	"Enable keyboard shortcuts":                          "keys hotkeys keybindings",
	loginStartLabel:                                      "startup autostart boot launch login items start at login",
	windowShortcutLabel:                                  "global shortcut hotkey system wide summon toggle window",
	"Fade the splits you are not in":                     "dim inactive pane focus veil opacity",
	"Copy on select":                                     "clipboard mouse selection terminal",
	"Copy or paste with a right click":                   "clipboard mouse terminal context menu",
	"Keep terminals running in the background":           "persist detach session survive quit",
	"Restore terminals that have ended":                  "restart reboot layout session persist",
	"Start every workspace with the app":                 "startup launch background restore memory lazy",
	"Start coding agents again":                          "agent conversation restore session",
	"Restore the text of terminals":                      "scrollback history screen replay output",
	"Prefix key":                                         "tmux herdr ctrl b leader copy mode vi",
	"Conversations of other agents":                      "hook plugin integration resume skill guide",
	"Earlier terminals":                                  "backup snapshot layout undo closed tabs recover",
	"When an agent needs you":                            "desktop alert notify terminal claude codex waiting blocked",
	"When an agent is done":                              "desktop alert notify terminal claude codex finished",
	"When a long command finishes":                       "desktop alert notify terminal build test",
	"When a program in a terminal asks to":               "desktop alert notify bell osc ssh",
	"Default terminal position":                          "dock bottom right left terminal panel",
	"Start page":                                         "landing first page section",
	"Language servers":                                   "lsp completion hover diagnostics",
	"Clear cache":                                        "delete free disk space storage",
	"Buffer font":                                        "code editor monospace typeface",
	"Column rulers":                                      "guides wrap margin line length 80 120",
	"Formatters":                                         "format prettier ruff black biome gofmt rustfmt clang-format tidy",
	"Custom commit tags":                                 "badge label prefix rule mapping merge MR feat fix conventional commits history graph color",
	"Code snippets":                                      "template abbreviation expand tab",
	"Complete words without a language server":           "autocomplete suggestions intellisense",
	"Diff font":                                          "monospace typeface",
	"Export and import settings":                         "backup restore migrate move transfer sync copy json file",
}

// settingsChangedFields are the stored fields behind a setting, for finding
// the ones that differ from the defaults.
var settingsChangedFields = map[string][]string{
	"Language": {"Language"}, "Theme": {"Theme"}, "Accent color": {"Accent"}, "Working color": {"WorkingColor"},
	"Home background": {"HomeBackgroundPath", "HomeBackgroundPaths", "HomeBackgroundDisabled"}, "Background opacity": {"HomeBackgroundOpacity"}, "Home image in tabs": {"HomeBackgroundInTabs"},
	"Show recent repositories": {"HomeRecentHidden"},
	"Interface font size":      {"FontSize"}, "Interface font": {"Font"}, "Interface spacing": {"Spacing"},
	"Buffer font size": {"BufferFontSize"}, "Buffer font": {"BufferFont"}, "Buffer font weight": {"BufferFontWeight"},
	"Buffer line spacing": {"BufferLineHeight"}, "Diff font size": {"DiffFontSize"}, "Diff font": {"DiffFont"},
	"Diff font weight": {"DiffFontWeight"}, "Diff line spacing": {"DiffLineHeight"},
	"Corner radius": {"Radius"}, "Square corners": {"SquareCorners"}, "Raised edges": {"Bevel"},
	"Button borders": {"ButtonBorders"}, "Panel shadows": {"Shadows"}, "Panel gap": {"IslandGap"},
	"List row height":         {"ListRowHeight"},
	"Author picture size":     {"AvatarSize"},
	"Show diffs side by side": {"DiffSplit"}, "Wrap long diff lines": {"DiffWrap"}, "Show tabs above diffs": {"HideDiffTabs"},
	"Fold diffs by function":    {"DiffFoldFunctions"},
	"Mark moved lines in diffs": {"ShowMovedLines"}, "Ignore untracked files": {"IgnoreUntracked"},
	"Fold folders that hold only one folder": {"NoFoldSingleFolders"},
	"Enable keyboard shortcuts":              {"DisableShortcuts"}, "Keep running in the tray when the window is closed": {"QuitOnClose"},
	windowShortcutLabel:         {"GlobalShortcut"},
	"Background fetch interval": {"AutoFetchInterval"}, "Prune stale remote-tracking branches on fetch": {"FetchPrune"},
	"Show system notifications": {"DesktopNotificationsOff"}, "When a long action finishes": {"NotifyOperationsOff"},
	"When my review is requested": {"NotifyReviewsOff"}, "When the checks of my requests finish": {"NotifyChecksOff"},
	"Keep the computer awake during long work": {"KeepAwakeOff"},
	"Review commits and files before pushing":  {"SimplePushConfirm"},
	"Confirm before pulling":                   {"PullWithoutAsking"}, "Confirm before pushing": {"PushWithoutAsking"},
	"Show the line ending in the Editor": {"ShowLineEndings"}, "Open the Graph on every branch": {"GraphAllBranches"},
	"Show commit types as tags":           {"HideCommitTypeTags"},
	"Show line changes beside commits":    {"HideCommitLines"},
	"Show every file of a commit":         {"HideCommitTree"},
	"Custom commit tags":                  {"CommitTagRules"},
	"Highlight changed files and folders": {"NoHighlightChanges"},
	"Resume my workspace":                 {"RestoreWorkspace"},
	"Open repositories at most":           {"RepositoryLimit"},
	"Recent repositories at most":         {"RecentLimit"},
	"Recent repositories in view":         {"RecentVisible"},
	"Show user banner":                    {"HideUserBanner"}, "Show email in user banner": {"HideUserBannerEmail"},
	"Show email on Home":     {"HideHomeEmail"},
	"Shortcut notifications": {"DisableShortcutToasts"}, "Run hooks": {"HooksOff"},
	"Editor command": {"EditorCommand"}, "Line numbers": {"EditorLineNumbers"}, "Whitespace": {"EditorWhitespace"}, "Show whitespace markers": {"EditorWhitespace"},
	"Wrap long lines": {"EditorWordWrap"}, "Auto-close brackets and quotes": {"EditorAutoClose"},
	"Inlay hints": {"EditorInlayHints"}, "Semantic highlighting": {"EditorSemanticHighlighting"},
	"Column rulers": {"EditorRulers"}, "Complete words without a language server": {"EditorWordCompletionOff"}, "Code snippets": {"EditorSnippets"}, "Formatters": {"EditorFormatters"}, "Change a tag's start and end together": {"EditorLinkedEditingOff"},
	"Check spelling in Markdown": {"MarkdownSpelling"}, "Load web videos in Markdown": {"MarkdownWebMediaOff"},
	"Format on save": {"EditorFormatOnSave"}, "Organize imports on save": {"EditorOrganizeImportsOnSave"},
	"Minimap": {"EditorMinimap"}, "Sticky symbol header": {"EditorStickyScroll"},
	"Error Lens": {"EditorErrorLens"}, "Severities": {"EditorErrorLensSeverities"}, "Problems in the status bar": {"EditorErrorLensStatusBar"}, "Problems in the file explorer": {"EditorErrorLensHideInExplorer"},
	"Default shell":                                 {"TerminalShell"},
	"Start folder":                                  {"TerminalStartFolder"},
	"Fade the splits you are not in":                {"TerminalFadeSplits"},
	"Tabs of the folder panel":                      {"CardTabOrder", "CardTabsHidden"},
	"Keep the folder panel open between workspaces": {"CardStaysOpen"},
	"CPU and memory in the folder panel":            {"CardUsageHidden"},
	"Copy on select":                                {"TerminalCopyOnSelect"}, "Copy or paste with a right click": {"TerminalRightClickPaste"},
	"Restore terminals that have ended": {"RestoreTerminals"}, "Start every workspace with the app": {"OpenSpaceOnly"}, "Start coding agents again": {"ResumeAgentsOff"}, "Restore the text of terminals": {"TerminalHistory"}, "Prefix key": {"TerminalPrefix"}, "Other coding agents": {"AgentPrograms"}, "Play sounds": {"AgentSoundsOff"}, "Also while you look at the terminal": {"AgentSoundsWatched"}, "An agent needs you": {"AgentWaitingSound", "AgentWaitingSoundFile"}, "An agent finished": {"AgentDoneSound", "AgentDoneSoundFile"}, "Notify when something is copied": {"CopyToastsOff"}, "Terminal transparency": {"TerminalTransparency"},
	"Terminal font size": {"TerminalFontSize"}, "Terminal font": {"TerminalFont"}, "Terminal font weight": {"TerminalFontWeight"}, "Terminal line spacing": {"TerminalLineHeight"},
	"When an agent needs you": {"NotifyAgentWaitingOff"}, "When an agent is done": {"NotifyAgentDoneOff"},
	"When a long command finishes": {"NotifyTerminalCommandsOff"}, "When a program in a terminal asks to": {"NotifyTerminalProgramsOff"},
	"Keep terminals running in the background": {"KeepTerminals"}, "Terminal follows the app theme": {"TerminalFollowTheme"}, "Start page": {"StartSection"},
}

// settingsChangedLabels are the settings whose stored values differ from the
// defaults, by label.
func settingsChangedLabels(current appSettings) map[string]bool {
	now, base := reflect.ValueOf(current), reflect.ValueOf(defaultSettings())
	changed := map[string]bool{}
	for label, fields := range settingsChangedFields {
		for _, name := range fields {
			a, b := now.FieldByName(name), base.FieldByName(name)
			if a.IsValid() && b.IsValid() && !reflect.DeepEqual(a.Interface(), b.Interface()) {
				changed[label] = true
				break
			}
		}
	}
	return changed
}

// settingsSearchMatches matches every word against both source and
// localized strings, without touching or constructing any settings page.
func settingsSearchMatches(query string, jj bool) []settingsSearchOption {
	return settingsSearchMatchesChanged(query, jj, nil)
}

// settingsSearchMatchesChanged is settingsSearchMatches limited to the
// settings in changed, when it is not nil; an empty query then lists them all.
func settingsSearchMatchesChanged(query string, jj bool, changed map[string]bool) []settingsSearchOption {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(words) == 0 && changed == nil {
		return nil
	}
	matches := make([]settingsSearchOption, 0, len(settingsSearchCatalog))
	for _, option := range settingsSearchCatalog {
		if jj && jjHidesSetting(option) {
			continue
		}
		if changed != nil && !changed[option.label] {
			continue
		}
		page := settingsPageTitle(option.page)
		haystack := strings.ToLower(strings.Join([]string{
			option.label, option.hint, page, settingsSearchKeywords[option.label],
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
	ui.Row().Style(s.Width(400), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
		chip := compactTextButton(navButton(tr("Modified"))).Label(tr("Modified settings")).
			Tooltip(tr("List the settings that differ from the defaults")).
			OnClick(handler(func() { a.settingsUI.modifiedOpen = true }))
		chip.Style(s.NoShrink(true), s.Height(settingsControlHeight), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
		field := searchField(bind(&a.settingsUI.searchQuery)).Placeholder(tr("Find an option by name or description"))
		a.settingsUI.searchInput = recordedField(field.Element).Label(tr("Search settings")).Style(s.Grow(1), s.MinWidth(0), s.Height(settingsControlHeight))
	})
}

func (a *app) settingsSearchResults() {
	ui.DynamicOn(live(func() string { return strings.TrimSpace(a.settingsUI.searchQuery) }), func(query string) {
		matches := settingsSearchMatchesChanged(query, a.jjMode(), nil)
		if len(matches) == 0 {
			listSearchEmpty("No settings match your search")
			return
		}
		settingsOptionList(matches, a.chooseSettingsSearchResult)
	})
}

// settingsOptionList is the scrolling list of settings a search, or the
// Modified card, shows; choosing one runs choose.
func settingsOptionList(matches []settingsSearchOption, choose func(settingsSearchOption)) {
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	muted := s.TextColor(s.Palette.TextMuted)
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(2, 8, 8, 2), s.NoShrink(true)).Children(func() {
			for _, option := range matches {
				page := settingsPageTitle(option.page)
				button := navButtonBase().Label(tr(option.label) + " — " + tr(page)).
					OnClick(handler(func() { choose(option) }))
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
}

// jjHidesSetting reports whether a setting is of no use in a jj repository.
func jjHidesSetting(option settingsSearchOption) bool {
	if option.page == settingsPageHooks {
		return true
	}
	switch option.label {
	case "Review commits and files before pushing", "Ignore untracked files",
		"Prune stale remote-tracking branches on fetch", "Git LFS", "git-lfs path":
		return true
	}
	return false
}
