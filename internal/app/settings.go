package app

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// appSettings is what the settings modal edits and the app stores between
// launches, beside the recent repositories.
type appSettings struct {
	// Theme is a name from themeNames, "System" following the desktop's
	// light or dark appearance.
	Theme string `json:"theme"`
	// Accent is a name from accentNames or a custom #rrggbb color, painting
	// buttons and highlights in place of the palette's own; empty keeps it.
	Accent string `json:"accent"`
	// CustomThemes are the palettes saved from the theme editor; Theme names
	// one of them as "custom:<name>".
	CustomThemes []namedCustomTheme `json:"customThemes,omitempty"`
	// FontSize, Spacing and Radius are the theme metrics; 0 keeps the
	// palette's own value (except Radius, where 0 is a sharp corner).
	FontSize float64 `json:"fontSize"`
	// Font is the interface family. The Buffer settings independently control
	// diffs and code buffers; System means the platform's monospaced family.
	Font           string  `json:"font"`
	BufferFont     string  `json:"bufferFont"`
	BufferFontSize float64 `json:"bufferFontSize"`
	// DiffFontSize is the text size of diffs, set apart from the code
	// buffers'. A file saved before it existed has none, so it starts at the
	// buffer size and looks as it did.
	DiffFontSize float64 `json:"diffFontSize"`
	// DiffFont and DiffLineHeight are the family and line spacing of diffs;
	// like the size, a file from before them starts from the buffer's.
	DiffFont string `json:"diffFont"`
	// BufferFontWeight and DiffFontWeight are from 100 to 900 (400 regular).
	BufferFontWeight int     `json:"bufferFontWeight"`
	DiffFontWeight   int     `json:"diffFontWeight"`
	DiffLineHeight   float64 `json:"diffLineHeight"`
	BufferLineHeight float64 `json:"bufferLineHeight"`
	Spacing          float64 `json:"spacing"`
	Radius           float64 `json:"radius"`
	// DiffSplit opens every diff side by side, DiffWrap wraps long diff
	// lines instead of scrolling them sideways, and IgnoreUntracked leaves
	// untracked files out of the Changes list.
	DiffSplit bool `json:"diffSplit"`
	// DiffConnectorsOff turns off the bands that join the changed lines of a
	// side-by-side diff; they show unless it is set.
	DiffConnectorsOff bool `json:"diffConnectorsOff"`
	// BranchSort orders the Branches lists: empty keeps Git's order, "name"
	// sorts by name and "recent" by the newest tip first.
	BranchSort string `json:"branchSort,omitempty"`
	// ShowMovedLines marks lines that moved within a file with a "Moved to
	// line N" note under each end. It is off unless set: the notes add rows
	// to the diff and rarely help.
	ShowMovedLines bool `json:"showMovedLines"`
	DiffWrap       bool `json:"diffWrap"`
	// DiffWrapConfigured distinguishes an explicit off choice from profiles
	// written before wrapped diffs became the default.
	DiffWrapConfigured  bool `json:"diffWrapConfigured,omitempty"`
	CommitDetailsLayout int  `json:"commitDetailsLayout"`
	IgnoreUntracked     bool `json:"ignoreUntracked"`
	// ConflictActionStyle controls conflict and Changes hunk buttons and their
	// optional guidance. Older files and unknown values normalize to icons.
	ConflictActionStyle string `json:"conflictActionStyle"`
	// ConflictResolverOff returns a conflicted file to its plain markers
	// editor; the side-by-side resolver with per-conflict buttons shows
	// unless it is set.
	ConflictResolverOff bool `json:"conflictResolverOff"`
	// NoFoldSingleFolders shows every folder on a row of its own. A chain of
	// folders that each hold only one folder is drawn as one row unless it is set.
	NoFoldSingleFolders bool `json:"noFoldSingleFolders,omitempty"`
	// ShowLineEndings shows how the open file's lines end (LF, CRLF) in the
	// Editor's header, as a button that converts them. It is hidden unless set;
	// the commands in the palette convert them too.
	ShowLineEndings bool `json:"showLineEndings,omitempty"`
	// SimplePushConfirm asks a plain question before pushing instead of showing
	// the commits and files.
	SimplePushConfirm bool `json:"simplePushConfirm,omitempty"`
	// NoHighlightChanges leaves the names in the Code tree uncolored. Changed
	// files and the folders that hold them are highlighted unless it is set.
	NoHighlightChanges bool `json:"noHighlightChanges,omitempty"`
	// HideDiffTabs leaves out the strip of open files above a pane's diff,
	// for more room to read. Zen mode keeps it.
	HideDiffTabs bool `json:"hideDiffTabs,omitempty"`
	// GraphRowsCompact squeezes the Graph into one line a row, with the author
	// at its right; the roomy two-line rows with avatars and details show
	// unless it is set. (The older graphRowsRoomy key is ignored: it made the
	// compact rows the default.)
	GraphRowsCompact bool `json:"graphRowsCompact"`
	// GraphAllBranches opens the Graph on every branch rather than the one
	// checked out. History always follows the branch checked out.
	GraphAllBranches bool `json:"graphAllBranches,omitempty"`
	// GraphTopological groups commits by branch. By default the Graph
	// interleaves branches by commit date.
	GraphTopological bool `json:"graphTopological,omitempty"`
	// QuitOnClose makes the window's close button quit the app. The zero value
	// keeps the app running in the tray when there is one.
	QuitOnClose bool `json:"quitOnClose,omitempty"`
	// CommitInfoCollapsed folds the author, time and description of the commit
	// detail pane away, leaving more room for its files and diff.
	CommitInfoCollapsed bool `json:"commitInfoCollapsed,omitempty"`
	// RestoreTabs reopens the repositories that were open when the app last
	// closed. It is off until the user turns it on; pinned tabs are restored
	// across restarts either way.
	RestoreTabs bool `json:"restoreTabs,omitempty"`
	// CleanForkParentFolder is the default parent folder for a Clean fork's
	// local destination. Empty keeps the user's home folder.
	CleanForkParentFolder string `json:"cleanForkParentFolder,omitempty"`
	// ContributorsList shows the Overview's most active people as a list
	// rather than cards.
	ContributorsList bool `json:"contributorsList,omitempty"`
	// GroupBranches folds local branches sharing a name prefix, and
	// BranchConflictMarks flags the ones that would not merge cleanly.
	GroupBranches       bool `json:"groupBranches,omitempty"`
	BranchConflictMarks bool `json:"branchConflictMarks,omitempty"`
	// PinnedBranches are kept at the top of the local list, by repository.
	PinnedBranches map[string][]string `json:"pinnedBranches,omitempty"`
	// RestoreWorkspace remembers the reading position even for a tab opened by hand.
	RestoreWorkspace bool `json:"restoreWorkspace,omitempty"`
	// DisableShortcuts switches the window's keyboard shortcuts off. The
	// header icons keep working, so every action stays reachable.
	DisableShortcuts bool `json:"disableShortcuts"`
	// EnableSafetyJournal takes a recovery point before actions so they can be
	// undone. Its zero value keeps recovery points opt-in on fresh installs and
	// older settings files.
	EnableSafetyJournal bool `json:"enableSafetyJournal,omitempty"`
	// DisableShortcutToasts suppresses only shortcut acknowledgement notices.
	// The audit log and operation results remain visible.
	DisableShortcutToasts bool `json:"disableShortcutToasts,omitempty"`
	// ShortcutToastsConfigured distinguishes a deliberate toggle from an older
	// settings file written before the default-off behavior; older files stay off.
	ShortcutToastsConfigured bool `json:"shortcutToastsConfigured,omitempty"`
	// AutoFetchInterval is how often, in minutes, the window fetches every
	// remote while it is open and idle. Zero disables background fetching.
	AutoFetchInterval int `json:"autoFetchInterval"`
	// AutoFetchConfigured distinguishes a deliberate zero (off) from an older
	// settings file that predates the feature, where zero means use defaults.
	AutoFetchConfigured bool `json:"autoFetchConfigured,omitempty"`
	// FetchPrune prunes remote-tracking branches whose upstream is gone on
	// every fetch, manual and automatic alike.
	FetchPrune bool `json:"fetchPrune"`
	// DisableJJ makes colocated jj repositories open with Git only. Its zero
	// value keeps jj on, also for settings files written before the switch.
	DisableJJ bool `json:"disableJJ,omitempty"`
	// JJGitRepositories are the colocated jj repositories, by working-tree
	// root, that the user chose to open with Git.
	JJGitRepositories []string `json:"jjGitRepositories,omitempty"`
	// CustomCommands are user-defined shell commands bound to keys, run in
	// the repository root.
	CustomCommands []customCommandSetting `json:"customCommands,omitempty"`
	// Language is the code of the language the interface is drawn in, from
	// languageChoices; English is the default.
	Language string `json:"language"`
	// GitInitOfferHidden records that the user chose "Never show again" on the
	// notification offering to initialize Git in a plain folder. Closing the
	// notification normally never sets it.
	GitInitOfferHidden bool `json:"gitInitOfferHidden,omitempty"`
	// EditorCommand is the command the editor buttons run, with
	// {{filename}} where the file goes and {{line}} where the line does.
	// An empty value keeps the default editor.
	EditorCommand string `json:"editorCommand"`
	// ExternalEditors contains additional named commands offered by Settings
	// and the Editor header's direct-launch menu.
	ExternalEditors []editorPreset `json:"externalEditors,omitempty"`
	// Built-in editor presentation and language intelligence preferences.
	EditorPreferencesConfigured bool   `json:"editorPreferencesConfigured,omitempty"`
	EditorWordWrap              bool   `json:"editorWordWrap"`
	EditorLineNumbers           string `json:"editorLineNumbers,omitempty"`
	EditorWhitespace            string `json:"editorWhitespace,omitempty"`
	EditorAutoClose             bool   `json:"editorAutoClose"`
	EditorInlayHints            bool   `json:"editorInlayHints"`
	EditorSemanticHighlighting  bool   `json:"editorSemanticHighlighting"`
	EditorMinimap               bool   `json:"editorMinimap"`
	EditorStickyScroll          bool   `json:"editorStickyScroll"`
	// MarkdownPreview shows the live preview beside every Markdown file in the
	// code editor.
	MarkdownPreview bool `json:"markdownPreview,omitempty"`
	// MarkdownEditing opens the preview of every Markdown file as the
	// full-width Notion-style editor, once the user has entered it.
	MarkdownEditing bool `json:"markdownEditing,omitempty"`
	// MarkdownImages is what the user chose about the files dropped or pasted
	// into the Markdown editor: whether to copy them beside the document, and
	// where. Unset, they are copied into "assets".
	MarkdownImages *mdeditor.ImageSettings `json:"markdownImages,omitempty"`
	// MarkdownLineHeight is the height of the preview's lines in ems, 1.8
	// when unset.
	MarkdownLineHeight float32 `json:"markdownLineHeight,omitempty"`
	// MarkdownFontSize is the size of the preview's text, the theme's plus
	// one when unset.
	MarkdownFontSize float32 `json:"markdownFontSize,omitempty"`
	// MarkdownContentWidth is the width of the Markdown editor's text in
	// percent of its room, chosen with the slider in its status bar; unset,
	// the editor's default width.
	MarkdownContentWidth float32 `json:"markdownContentWidth,omitempty"`
	// TerminalFollowTheme colors the integrated terminal by the app's theme,
	// instead of the fixed dark scheme it has otherwise.
	TerminalFollowTheme bool `json:"terminalFollowTheme,omitempty"`
	// TerminalConfigured marks that the terminal settings below have been
	// filled from Kero's defaults; a file from before them starts from those
	// defaults once and keeps every later choice.
	TerminalConfigured bool `json:"terminalConfigured,omitempty"`
	// Terminal appearance and behavior, ported from Kero's terminal code.
	// The defaults are the values configured in Kero's own config file.
	TerminalFontFamily      string   `json:"terminalFontFamily,omitempty"`
	TerminalFontSize        float32  `json:"terminalFontSize,omitempty"`
	TerminalFontWeight      int      `json:"terminalFontWeight,omitempty"`
	TerminalCellWidth       float32  `json:"terminalCellWidth,omitempty"`
	TerminalLineHeight      float32  `json:"terminalLineHeight,omitempty"`
	TerminalLigatures       bool     `json:"terminalLigatures,omitempty"`
	TerminalFontFeatures    []string `json:"terminalFontFeatures,omitempty"`
	TerminalThicken         bool     `json:"terminalThicken,omitempty"`
	TerminalMinContrast     float32  `json:"terminalMinContrast,omitempty"`
	TerminalDimUnfocused    bool     `json:"terminalDimUnfocused,omitempty"`
	TerminalPaddingColor    string   `json:"terminalPaddingColor,omitempty"`
	TerminalCursor          string   `json:"terminalCursor,omitempty"`
	TerminalCursorBlink     bool     `json:"terminalCursorBlink,omitempty"`
	TerminalOptionAsAlt     bool     `json:"terminalOptionAsAlt,omitempty"`
	TerminalCopyOnSelect    bool     `json:"terminalCopyOnSelect,omitempty"`
	TerminalFontZoom        bool     `json:"terminalFontZoom,omitempty"`
	TerminalClipboard       string   `json:"terminalClipboard,omitempty"`
	TerminalRightClick      string   `json:"terminalRightClick,omitempty"`
	TerminalScrollPrecision float32  `json:"terminalScrollPrecision,omitempty"`
	TerminalScrollDiscrete  float32  `json:"terminalScrollDiscrete,omitempty"`
	TerminalScrollback      int      `json:"terminalScrollback,omitempty"`
	TerminalImageLimit      int      `json:"terminalImageLimit,omitempty"`
	TerminalLightTheme      string   `json:"terminalLightTheme,omitempty"`
	TerminalDarkTheme       string   `json:"terminalDarkTheme,omitempty"`
	// EditorKeyBindings replaces a command's default keyboard shortcuts
	// when its ID is present. An empty slice explicitly unassigns it.
	EditorKeyBindings map[string][]string `json:"editorKeyBindings,omitempty"`
	// KeyBindings replaces the keys of a Git or diff action, by the id the
	// keyboard command table gives it. An action that is absent keeps its
	// default key; an empty list leaves it without one.
	KeyBindings map[string][]string `json:"keyBindings,omitempty"`
	// DisabledKeys lists the ids of the Git, diff and window actions whose
	// shortcut is switched off, one by one. The action stays in the menus.
	DisabledKeys []string `json:"disabledKeys,omitempty"`
	// SearchExcludedDirectories contains folder names skipped by workspace
	// content search. Nil in an older settings file selects the
	// defaults; a saved empty slice deliberately disables every exclusion.
	SearchExcludedDirectories []string `json:"searchExcludedDirectories"`
	// CommitPatterns maps a repository root to the regular expression its commit
	// summaries are checked against. A summary that misses it is warned about,
	// never blocked. A repository without an entry has no check.
	CommitPatterns map[string]string `json:"commitPatterns,omitempty"`
	// SmartSearchSkipDisabled turns off the folders skipped automatically, other
	// people's code and generated files found by name or by content.
	SmartSearchSkipDisabled bool `json:"smartSearchSkipDisabled,omitempty"`
	// ZoektDisabledRepositories remembers which local roots use the complete
	// ripgrep/native search fallback instead of a full-text Zoekt index. An
	// absent or empty list keeps Zoekt enabled, including for older settings.
	ZoektDisabledRepositories []string `json:"zoektDisabledRepositories,omitempty"`
	// ZoektStoppedRepositories remembers the local roots whose indexing the user
	// stopped. Indexing stays stopped for them, across restarts, until the user
	// starts it again from the index button.
	ZoektStoppedRepositories []string `json:"zoektStoppedRepositories,omitempty"`
	// CodeSearchIndexLimitGiB is the most source content one repository may feed
	// into its Zoekt index; 0 takes the default.
	CodeSearchIndexLimitGiB int `json:"codeSearchIndexLimitGiB,omitempty"`
	// LanguageServers keeps per-language executable choices. An absent entry
	// means the built-in default: enabled and discovered on PATH.
	LanguageServers map[string]languageServerSettings `json:"languageServers,omitempty"`
	// HomeBackgroundPath is the image behind the repository picker. Empty
	// keeps the theme's plain gradient; the image itself stays where the
	// user chose it rather than being copied into the settings file.
	HomeBackgroundPath string `json:"homeBackgroundPath"`
	// HomeBackgroundDisabled hides the image without forgetting its path or
	// opacity. False keeps images from older settings files enabled.
	HomeBackgroundDisabled bool `json:"homeBackgroundDisabled"`
	// HomeBackgroundOpacity is the image's strength, from 5% to 100%. Zero
	// in an older file takes the original subtle default.
	HomeBackgroundOpacity float64 `json:"homeBackgroundOpacity"`
	// HomePanelOpacity is how solid the launcher's cards are while a Home
	// image shows, from 10% to 100%. Zero in an older file means fully solid,
	// the look before the preference existed.
	HomePanelOpacity float64 `json:"homePanelOpacity"`
	// HomeRecentHidden hides the recent-repositories list on Home so a chosen
	// image shows unobstructed. False, the zero value, keeps the list.
	HomeRecentHidden bool `json:"homeRecentHidden"`
	// VisibleSections names the workspace sections the sidebar lists, by the
	// ids of workspaceSectionIDs. A file without the choice, or one naming no
	// known section, starts from defaultVisibleSections.
	VisibleSections []string `json:"visibleSections"`
	// CountSections names the sidebar tabs that show their item count. Nil,
	// including in older settings files, starts from defaultCountSections; an
	// empty list shows no counts, so it is not omitted when saved.
	CountSections []string `json:"countSections"`
	// SectionOrder includes hidden pages so toggling a page retains its position.
	SectionOrder []string `json:"sectionOrder"`
	// OpenRepositoriesOnOverview controls the initial Git-repository landing
	// page. OverviewStartConfigured distinguishes a fresh install from legacy
	// settings whose false zero value must retain their original landing page.
	OpenRepositoriesOnOverview bool `json:"openRepositoriesOnOverview"`
	OverviewStartConfigured    bool `json:"overviewStartConfigured,omitempty"`
	// StartSection is the id of the page a newly opened repository starts on.
	// Empty follows OpenRepositoriesOnOverview, as older settings files do.
	StartSection string `json:"startSection,omitempty"`
	// OverviewPlacementMigrated marks that an existing profile has been given the
	// Overview section once: shown, and first in the sidebar. After that the
	// user's own choices to hide or move it are kept.
	OverviewPlacementMigrated bool `json:"overviewPlacementMigrated,omitempty"`
	// PullRequestsPlacementMigrated shows the cross-provider review page once
	// when upgrading an existing profile, while preserving later user choices.
	PullRequestsPlacementMigrated bool `json:"pullRequestsPlacementMigrated,omitempty"`
	// ActionsPlacementMigrated shows the GitHub Actions page once when
	// upgrading an existing profile, while preserving later user choices.
	ActionsPlacementMigrated bool `json:"actionsPlacementMigrated,omitempty"`
	// ReleasesPlacementMigrated shows the GitHub Releases page once when
	// upgrading an existing profile, while preserving later user choices.
	ReleasesPlacementMigrated bool `json:"releasesPlacementMigrated,omitempty"`
	// SoftwareProxy is the HTTP, HTTPS or SOCKS5 proxy for the app's own
	// network requests and the child commands it starts. Empty follows the
	// process environment.
	SoftwareProxy string `json:"softwareProxy,omitempty"`
	// GitProxy mirrors the proxy saved to Git's global http.proxy and
	// https.proxy configuration through Settings.
	GitProxy string `json:"gitProxy,omitempty"`
	// TerminalDock is the default edge for a new terminal dock. Toolbar moves
	// remain local to their repository tab and do not rewrite this preference.
	TerminalDock string `json:"terminalDock"`
	// HiddenHeaderActions and HiddenStatusActions hide individual global
	// buttons. Nil, including in older settings files, shows every action.
	HiddenHeaderActions []string `json:"hiddenHeaderActions,omitempty"`
	HiddenStatusActions []string `json:"hiddenStatusActions,omitempty"`
	// PinnedCommands, RecentCommands and ShellHistory are the command
	// palette's pinned and recently run commands (by ID) and the shell lines
	// run with its ! mode, newest first.
	PinnedCommands []string `json:"pinnedCommands,omitempty"`
	RecentCommands []string `json:"recentCommands,omitempty"`
	ShellHistory   []string `json:"shellHistory,omitempty"`
	// CommandUses counts how often each palette command ran, so the commands
	// used most rise in the list.
	CommandUses map[string]int `json:"commandUses,omitempty"`
	// RemoteWebURLs stores browser-page overrides by repository root and then
	// remote name, allowing origin, upstream, and arbitrary hosts to differ.
	RemoteWebURLs map[string]map[string]string `json:"remoteWebUrls,omitempty"`
	// SSHProfiles contains connection settings only. Passwords and private-key
	// passphrases live under SecretRef accounts in the system keychain instead.
	SSHProfiles []sshworkspace.Profile `json:"sshProfiles,omitempty"`
	// HostingAccounts are named global profiles. Only non-secret connection
	// fields live here; tokens remain in the system keychain under profile IDs.
	HostingAccounts []hostingAccount `json:"hostingAccounts,omitempty"`
	// HostingToolPaths are comma-separated gh/glab locations (programs or
	// folders) for when the app cannot find them on PATH.
	HostingToolPaths string `json:"hostingToolPaths,omitempty"`
	// HostingBindings maps a repository root to the profile it selected and its
	// project-specific fields. Repositories choosing one profile share its host
	// settings and credentials without sharing its Project or issue URLs.
	HostingBindings map[string]hostingBinding `json:"hostingBindings,omitempty"`
	// RequestSearches are the pinned and recent pull request searches of each
	// repository.
	RequestSearches map[string][]savedRequestSearch `json:"requestSearches,omitempty"`
	// HiddenRequestParts lists the parts of a pull/merge request the user
	// turned off in the Pull Requests page. Empty shows everything.
	HiddenRequestParts []string `json:"hiddenRequestParts,omitempty"`
}

type languageServerSettings struct {
	Disabled       bool     `json:"disabled,omitempty"`
	Path           string   `json:"path,omitempty"`
	Arguments      []string `json:"arguments,omitempty"`
	ProbeArguments []string `json:"probeArguments,omitempty"`
	// Formatter is an optional user-installed command for Format Document and
	// Format Selection. It reads source from stdin and prints the replacement.
	Formatter string `json:"formatter,omitempty"`
	// PythonEnvironment is the virtual environment a Python server runs in:
	// a folder, absolute or relative to the workspace. Empty uses the
	// workspace's .venv when there is one.
	PythonEnvironment string `json:"pythonEnvironment,omitempty"`
	// Managed identifies an isolated copy installed and owned by lazygitGo. It is
	// deliberately explicit: a path under the tools directory alone never
	// grants permission to remove user files.
	Managed *managedLanguageServerSettings `json:"managed,omitempty"`
	// Custom is present only for user-defined servers. Keeping the definition
	// with its launch settings preserves the profile while it is disabled.
	Custom *customLanguageServerDefinition `json:"custom,omitempty"`
}

type managedLanguageServerSettings struct {
	Root    string `json:"root"`
	Version string `json:"version,omitempty"`
}

// settingsFile is the name of the settings inside MyGo's user data directory,
// beside the recent repositories.
const settingsFile = "settings.json"

// defaultTheme is the palette a fresh install starts on and the fallback for
// a stored name no theme answers to.
const defaultTheme = "Nord"

const defaultHomeBackgroundOpacity = 0.24

const defaultHomePanelOpacity = 1.0

const (
	defaultBufferFontSize   = 14.0
	defaultBufferLineHeight = 1.5
	defaultFontWeight       = 400
)

// defaultSettings starts on the Nord palette, the appearance the app
// ships with; the settings modal tunes the theme and its metrics from there.
func defaultSettings() appSettings {
	base := themeChoices[defaultTheme].build()
	return appSettings{
		Theme:                       defaultTheme,
		Accent:                      "",
		FontSize:                    float64(base.FontSize),
		Font:                        "System",
		BufferFont:                  "System",
		BufferFontSize:              defaultBufferFontSize,
		DiffFontSize:                defaultBufferFontSize,
		DiffFont:                    "System",
		BufferFontWeight:            defaultFontWeight,
		DiffFontWeight:              defaultFontWeight,
		DiffLineHeight:              defaultBufferLineHeight,
		BufferLineHeight:            defaultBufferLineHeight,
		Spacing:                     float64(base.Spacing),
		Radius:                      float64(base.Radius),
		DiffWrap:                    true,
		DiffWrapConfigured:          true,
		Language:                    defaultLanguage,
		EditorCommand:               defaultEditorCommand,
		EditorPreferencesConfigured: true,
		EditorWordWrap:              true,
		EditorLineNumbers:           "on",
		EditorWhitespace:            "selection",
		EditorAutoClose:             true,
		EditorInlayHints:            true,
		EditorSemanticHighlighting:  true,
		EditorMinimap:               true,
		EditorStickyScroll:          true,
		DisableShortcutToasts:       true,
		ShortcutToastsConfigured:    true,
		AutoFetchInterval:           5,
		AutoFetchConfigured:         true,
		SearchExcludedDirectories:   defaultWorkspaceSearchExcludedDirectories(),
		HomeBackgroundOpacity:       defaultHomeBackgroundOpacity,
		HomePanelOpacity:            defaultHomePanelOpacity,
		VisibleSections:             slices.Clone(defaultVisibleSections),
		CountSections:               slices.Clone(defaultCountSections),
		SectionOrder:                defaultSectionOrder(),
		OpenRepositoriesOnOverview:  true,
		OverviewStartConfigured:     true,
		OverviewPlacementMigrated:   true,
		TerminalDock:                terminalDockBottom,
		TerminalConfigured:          true,
		TerminalFontFamily:          defaultTerminalFontFamily,
		TerminalFontSize:            defaultTerminalFontSize,
		TerminalFontWeight:          defaultTerminalFontWeight,
		TerminalCellWidth:           defaultTerminalCellWidth,
		TerminalLineHeight:          defaultTerminalLineHeight,
		TerminalLigatures:           true,
		TerminalMinContrast:         defaultTerminalMinContrast,
		TerminalDimUnfocused:        true,
		TerminalPaddingColor:        defaultTerminalPaddingColor,
		TerminalCursor:              defaultTerminalCursor,
		TerminalCursorBlink:         true,
		TerminalCopyOnSelect:        true,
		TerminalFontZoom:            true,
		TerminalClipboard:           defaultTerminalClipboard,
		TerminalRightClick:          defaultTerminalRightClick,
		TerminalScrollPrecision:     defaultTerminalScrollPrecision,
		TerminalScrollDiscrete:      defaultTerminalScrollDiscrete,
		TerminalScrollback:          defaultTerminalScrollback,
		TerminalImageLimit:          defaultTerminalImageLimit,
		TerminalLightTheme:          defaultTerminalLightTheme,
		TerminalDarkTheme:           defaultTerminalDarkTheme,
		ConflictActionStyle:         conflictActionStyleIcons,

		PullRequestsPlacementMigrated: true,
		ActionsPlacementMigrated:      true,
		ReleasesPlacementMigrated:     true,
	}
}

// normalizeSettings fills what a damaged or older file leaves empty and
// rejects values no theme can use, so the app starts with something sane.
func normalizeSettings(s appSettings) appSettings {
	if !s.DiffWrapConfigured {
		// Profiles from before wrapping was the default have no explicit choice.
		// Migrate them once; later saves preserve an intentional off setting.
		s.DiffWrap = true
		s.DiffWrapConfigured = true
	}
	if !s.ShortcutToastsConfigured {
		// An older settings file predates the default-off behavior, so the
		// fresh or legacy file starts with acknowledgements off; the first
		// save writes the configured marker together with the preference.
		s.DisableShortcutToasts = true
		s.ShortcutToastsConfigured = true
	}
	s.CleanForkParentFolder = strings.TrimSpace(s.CleanForkParentFolder)
	s.CustomThemes = normalizeCustomThemes(s.CustomThemes)
	if renamed, ok := retiredLightThemes[s.Theme]; ok {
		s.Theme = renamed
	}
	if _, ok := themeChoices[s.Theme]; !ok && customThemeIndex(s.CustomThemes, s.Theme) < 0 {
		s.Theme = defaultTheme
	}
	if _, ok := accentChoices[s.Accent]; !ok {
		if color, custom := parseCustomAccent(s.Accent); custom {
			s.Accent = formatCustomAccent(color)
		} else {
			s.Accent = ""
		}
	}
	if s.FontSize < 9 || s.FontSize > 26 {
		s.FontSize = defaultSettings().FontSize
	}
	if strings.TrimSpace(s.Font) == "" {
		s.Font = "System"
	}
	if strings.TrimSpace(s.BufferFont) == "" {
		s.BufferFont = "System"
	}
	if s.BufferFontSize < 9 || s.BufferFontSize > 26 {
		s.BufferFontSize = defaultBufferFontSize
	}
	if s.DiffFontSize < 9 || s.DiffFontSize > 26 {
		s.DiffFontSize = s.BufferFontSize
	}
	if s.BufferLineHeight < 1 || s.BufferLineHeight > 2.5 {
		s.BufferLineHeight = defaultBufferLineHeight
	}
	s.BufferFontWeight = normalizeFontWeight(s.BufferFontWeight, defaultFontWeight)
	s.DiffFontWeight = normalizeFontWeight(s.DiffFontWeight, s.BufferFontWeight)
	if strings.TrimSpace(s.DiffFont) == "" {
		s.DiffFont = s.BufferFont
	}
	if s.DiffLineHeight < 1 || s.DiffLineHeight > 2.5 {
		s.DiffLineHeight = s.BufferLineHeight
	}
	if s.CommitDetailsLayout != commitDetailsLeftRight && s.CommitDetailsLayout != commitDetailsTopBottom {
		s.CommitDetailsLayout = commitDetailsLeftRight
	}
	if s.Spacing < 2 || s.Spacing > 10 {
		s.Spacing = defaultSettings().Spacing
	}
	if s.Radius < 0 || s.Radius > 20 {
		s.Radius = defaultSettings().Radius
	}
	s.Language = normalizeLanguage(s.Language)
	s.EditorCommand = effectiveEditorCommand(s.EditorCommand)
	if !s.EditorPreferencesConfigured {
		s = effectiveBuiltInEditorPreferences(s)
		s.EditorPreferencesConfigured = true
	}
	if s.EditorLineNumbers != "on" && s.EditorLineNumbers != "relative" && s.EditorLineNumbers != "off" {
		s.EditorLineNumbers = "on"
	}
	if s.EditorWhitespace != "selection" && s.EditorWhitespace != "none" && s.EditorWhitespace != "all" && s.EditorWhitespace != "trailing" && s.EditorWhitespace != "boundary" {
		s.EditorWhitespace = "selection"
	}
	s.ExternalEditors = normalizeExternalEditors(s.ExternalEditors)
	if s.SearchExcludedDirectories == nil {
		s.SearchExcludedDirectories = defaultWorkspaceSearchExcludedDirectories()
	} else {
		s.SearchExcludedDirectories = normalizeWorkspaceSearchExcludedDirectories(s.SearchExcludedDirectories)
	}
	s.ZoektDisabledRepositories = normalizeZoektDisabledRepositories(s.ZoektDisabledRepositories)
	s.ZoektStoppedRepositories = normalizeZoektDisabledRepositories(s.ZoektStoppedRepositories)
	if !slices.Contains(codeSearchIndexLimitChoicesGiB, s.CodeSearchIndexLimitGiB) {
		s.CodeSearchIndexLimitGiB = 0
	}
	s.LanguageServers = normalizeLanguageServerSettings(s.LanguageServers)
	if !s.AutoFetchConfigured {
		if s.AutoFetchInterval == 0 {
			s.AutoFetchInterval = defaultSettings().AutoFetchInterval
		}
		s.AutoFetchConfigured = true
	}
	if s.AutoFetchInterval < 0 || s.AutoFetchInterval > 24*60 {
		s.AutoFetchInterval = defaultSettings().AutoFetchInterval
	}
	s.CustomCommands = normalizeCustomCommands(s.CustomCommands)
	s.HomeBackgroundOpacity = normalizeHomeBackgroundOpacity(s.HomeBackgroundOpacity)
	s.HomePanelOpacity = normalizeHomePanelOpacity(s.HomePanelOpacity)
	s.VisibleSections = normalizeVisibleSections(s.VisibleSections)
	s.CountSections = normalizeCountSections(s.CountSections)
	s.SectionOrder = normalizeSectionOrder(s.SectionOrder)
	if !s.OverviewStartConfigured {
		// Legacy files had no Overview preference. Keep their existing landing
		// page while writing an explicit migration marker on the next save.
		s.OpenRepositoriesOnOverview = false
		s.OverviewStartConfigured = true
	}
	if !s.OverviewPlacementMigrated {
		// Profiles from before Overview existed list the sections they showed and
		// their order, with Overview absent or last. Show it, first, once.
		if len(s.VisibleSections) > 0 && !slices.Contains(s.VisibleSections, "overview") {
			s.VisibleSections = append(slices.Clone(s.VisibleSections), "overview")
		}
		if len(s.SectionOrder) > 0 {
			s.SectionOrder = append([]string{"overview"}, slices.DeleteFunc(slices.Clone(s.SectionOrder),
				func(id string) bool { return id == "overview" })...)
		}
		// Existing profiles also land on Overview, once; they can change it back.
		s.OpenRepositoriesOnOverview = true
		s.OverviewPlacementMigrated = true
	}
	if !s.PullRequestsPlacementMigrated {
		if len(s.VisibleSections) > 0 && !slices.Contains(s.VisibleSections, "pull-requests") {
			s.VisibleSections = append(slices.Clone(s.VisibleSections), "pull-requests")
		}
		s.PullRequestsPlacementMigrated = true
	}
	if !s.ActionsPlacementMigrated {
		if len(s.VisibleSections) > 0 && !slices.Contains(s.VisibleSections, "actions") {
			s.VisibleSections = append(slices.Clone(s.VisibleSections), "actions")
		}
		if len(s.SectionOrder) > 0 && !slices.Contains(s.SectionOrder, "actions") {
			s.SectionOrder = append(slices.Clone(s.SectionOrder), "actions")
		}
		s.ActionsPlacementMigrated = true
	}
	if !s.ReleasesPlacementMigrated {
		if len(s.VisibleSections) > 0 && !slices.Contains(s.VisibleSections, "releases") {
			s.VisibleSections = append(slices.Clone(s.VisibleSections), "releases")
		}
		if len(s.SectionOrder) > 0 && !slices.Contains(s.SectionOrder, "releases") {
			s.SectionOrder = append(slices.Clone(s.SectionOrder), "releases")
		}
		s.ReleasesPlacementMigrated = true
	}
	s.SoftwareProxy = strings.TrimSpace(s.SoftwareProxy)
	s.GitProxy = strings.TrimSpace(s.GitProxy)
	if !slices.Contains(workspaceSectionIDs, s.StartSection) {
		s.StartSection = ""
	}
	s.TerminalDock = normalizeTerminalDock(s.TerminalDock)
	s = normalizeTerminalSettings(s)
	s.ConflictActionStyle = normalizeConflictActionStyle(s.ConflictActionStyle)
	s.HiddenHeaderActions = normalizeHiddenToolbarActions(s.HiddenHeaderActions, headerToolbarActions)
	s.HiddenStatusActions = normalizeHiddenToolbarActions(s.HiddenStatusActions, statusToolbarActions)
	s.PinnedCommands = normalizeCommandList(s.PinnedCommands, 50)
	s.RecentCommands = normalizeCommandList(s.RecentCommands, 20)
	s.ShellHistory = normalizeCommandList(s.ShellHistory, 50)
	s.RemoteWebURLs = normalizeRemoteWebURLs(s.RemoteWebURLs)
	s.SSHProfiles = normalizeSSHProfiles(s.SSHProfiles)
	s.HostingAccounts = normalizeHostingAccounts(s.HostingAccounts)
	s.HostingBindings = normalizeHostingBindings(s.HostingBindings)
	return s
}

func normalizeLanguageServerSettings(servers map[string]languageServerSettings) map[string]languageServerSettings {
	if len(servers) == 0 {
		return nil
	}
	normalized := make(map[string]languageServerSettings, len(servers))
	for language, server := range servers {
		language = strings.ToLower(strings.TrimSpace(language))
		if language == "" {
			continue
		}
		server.Path = strings.TrimSpace(server.Path)
		server.Formatter = strings.TrimSpace(server.Formatter)
		arguments := make([]string, 0, len(server.Arguments))
		for _, argument := range server.Arguments {
			if argument = strings.TrimSpace(argument); argument != "" {
				arguments = append(arguments, argument)
			}
		}
		if len(arguments) == 0 {
			arguments = nil
		}
		server.Arguments = arguments
		probeArguments := make([]string, 0, len(server.ProbeArguments))
		for _, argument := range server.ProbeArguments {
			if argument = strings.TrimSpace(argument); argument != "" {
				probeArguments = append(probeArguments, argument)
			}
		}
		if len(probeArguments) == 0 {
			probeArguments = nil
		}
		server.ProbeArguments = probeArguments
		if server.Custom != nil {
			server.Custom.Name = strings.TrimSpace(server.Custom.Name)
			server.Custom.Description = strings.TrimSpace(server.Custom.Description)
			server.Custom.DownloadURL = strings.TrimSpace(server.Custom.DownloadURL)
			extensions := make(map[string]string, len(server.Custom.Extensions))
			for extension, id := range server.Custom.Extensions {
				extension, id = strings.ToLower(strings.TrimSpace(extension)), strings.ToLower(strings.TrimSpace(id))
				if strings.HasPrefix(extension, ".") && len(extension) > 1 && id != "" {
					extensions[extension] = id
				}
			}
			server.Custom.Extensions = extensions
			if server.Custom.Name == "" || server.Path == "" || len(extensions) == 0 || !validCustomLanguageServerDownload(server.Custom.DownloadURL) {
				continue
			}
		}
		profile, knownProfile := languageServerProfileByID(language)
		server.Managed = normalizeManagedLanguageServerSettings(language, profile, knownProfile, server)
		if server.Custom == nil && !server.Disabled && server.Path == "" && len(server.Arguments) == 0 &&
			server.Formatter == "" && (!knownProfile || profile.EnabledByDefault) {
			continue
		}
		normalized[language] = server
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func normalizeManagedLanguageServerSettings(id string, profile languageServerProfile, known bool,
	server languageServerSettings) *managedLanguageServerSettings {
	if server.Managed == nil {
		return nil
	}
	managed := *server.Managed
	managed.Root = strings.TrimSpace(managed.Root)
	managed.Version = shorten(strings.TrimSpace(managed.Version), 160)
	// Invalid or forged ownership is treated as an external launch setting.
	// Keeping the executable configuration is safer than discarding it, and
	// crucially gives the uninstall worker no deletion authority.
	if !known || profile.Custom || server.Custom != nil || !validManagedLanguageServerRoot(id, managed.Root) ||
		!languageServerSettingsReferenceRoot(server, managed.Root) {
		return nil
	}
	return &managed
}

func validManagedLanguageServerRoot(id, root string) bool {
	if root == "" || !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return false
	}
	return filepath.Base(root) == id && filepath.Base(filepath.Dir(root)) == "lsp" &&
		filepath.Base(filepath.Dir(filepath.Dir(root))) == "tools"
}

func languageServerSettingsReferenceRoot(server languageServerSettings, root string) bool {
	programs := languageServerExecutableCandidates(server.Path, "")
	for _, program := range programs {
		if program != "" && pathWithin(root, program) {
			return true
		}
	}
	for _, arguments := range [][]string{server.Arguments, server.ProbeArguments} {
		for _, argument := range arguments {
			if pathWithin(root, argument) {
				return true
			}
		}
	}
	return false
}

// normalizeHomeBackgroundOpacity accepts only useful visible strengths. Zero
// is not offered by the slider, so it also identifies files from before this
// preference existed; NaN is rejected explicitly because comparisons miss it.
func normalizeHomeBackgroundOpacity(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0.05 || value > 1 {
		return defaultHomeBackgroundOpacity
	}
	return value
}

// normalizeHomePanelOpacity keeps the slider's range; anything else, including
// the zero of an older file, is the original fully solid panel.
func normalizeHomePanelOpacity(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0.1 || value > 1 {
		return defaultHomePanelOpacity
	}
	return value
}

// normalizeVisibleSections keeps the known section ids once each, in tab
// order. A file without the choice, or one that would hide every section,
// starts from the default set: the workspace must always have a pane.
func normalizeVisibleSections(visible []string) []string {
	show := make(map[string]bool, len(visible))
	for _, id := range visible {
		show[id] = true
	}
	kept := make([]string, 0, len(visible))
	for _, id := range workspaceSectionIDs {
		if show[id] {
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		return slices.Clone(defaultVisibleSections)
	}
	return kept
}

// normalizeSectionOrder preserves the user's order and appends missing pages,
// including pages introduced by a newer app version.
func normalizeSectionOrder(order []string) []string {
	if len(order) == 0 {
		return defaultSectionOrder()
	}
	kept := make([]string, 0, len(workspaceSectionIDs))
	for _, id := range order {
		if slices.Contains(workspaceSectionIDs, id) && !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	for _, id := range workspaceSectionIDs {
		if !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	return kept
}

func settingsStorePath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, settingsFile)
}

// loadAppSettings reads the settings stored in dir. A missing or damaged
// file gives the defaults rather than an error.
func loadAppSettings(dir string) appSettings {
	path := settingsStorePath(dir)
	if path == "" {
		return defaultSettings()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultSettings()
	}
	var s appSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return defaultSettings()
	}
	return normalizeSettings(s)
}

// saveAppSettings writes the settings to dir atomically, as the history is
// written, so a crash mid-write leaves the last good file.
func saveAppSettings(dir string, s appSettings) error {
	// Keep the persisted enum canonical even when a caller edits the struct
	// directly; loading applies the same normalization for older files.
	s.ConflictActionStyle = normalizeConflictActionStyle(s.ConflictActionStyle)
	path := settingsStorePath(dir)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// loadSettings reads the stored settings once the data directory is known,
// and applies the toggles they carry to the running app.
func (a *app) loadSettings() {
	if a.settingsLoaded {
		return
	}
	dir := a.dataDir()
	if dir == "" {
		return
	}
	a.settings = normalizeSettings(loadAppSettings(dir))
	a.settingsLoaded = true
	_ = applySoftwareProxy(a.settings.SoftwareProxy)
	applyHostingToolPaths(a.settings)
	repository.SetJJEnabled(!a.settings.DisableJJ)
	repository.SetJJGitRepositories(a.settings.JJGitRepositories)
	setCodeSearchIndexLimitGiB(a.settings.CodeSearchIndexLimitGiB)
	currentLanguage = normalizeLanguage(a.settings.Language)
	quitOnClose = a.settings.QuitOnClose
	a.diffSplit = a.settings.DiffSplit
	a.diffWrap = a.settings.DiffWrap
	a.commitDetailsLayout = a.settings.CommitDetailsLayout
	a.ignoreUntracked = a.settings.IgnoreUntracked
	a.ensureVisibleSection()
	a.applyTerminalSettings()
}

// saveSettings stores the settings. A failure is silent: the app keeps the
// choices for this run and simply starts with the old file next time.
func (a *app) saveSettings() {
	a.settingsLoaded = true
	_ = saveAppSettings(a.dataDir(), a.settings)
}

// applySettingsChange mirrors the toggles a settings change carries into the
// running app and stores the new file.
func (a *app) applySettingsChange() {
	_ = applySoftwareProxy(a.settings.SoftwareProxy)
	repository.SetSafetyJournalEnabled(a.settings.EnableSafetyJournal)
	repository.SetJJEnabled(!a.settings.DisableJJ)
	repository.SetJJGitRepositories(a.settings.JJGitRepositories)
	applyHostingToolPaths(a.settings)
	a.diffSplit = a.settings.DiffSplit
	a.diffWrap = a.settings.DiffWrap
	a.commitDetailsLayout = a.settings.CommitDetailsLayout
	a.ignoreUntracked = a.settings.IgnoreUntracked
	diffMovedLines.Store(a.settings.ShowMovedLines)
	if singleFolderFoldingOff.Swap(a.settings.NoFoldSingleFolders) != a.settings.NoFoldSingleFolders {
		// The rows built under the old choice are not the ones to show.
		a.fileTreeRowsMemo = nil
		a.changeRowsMemo = changeRowsMemo{}
	}
	a.ensureVisibleSection()
	currentLanguage = normalizeLanguage(a.settings.Language)
	quitOnClose = a.settings.QuitOnClose
	refreshTrayMenu()
	a.applyDiffOptions()
	a.saveSettings()
}

// themeChoice is one entry of the theme menu: the name the settings store,
// and the palette it builds over a light or dark base.
type themeChoice struct {
	// build returns a fresh palette, so a frame's metrics never leak into
	// the next one.
	build func() *ui.Theme
}

// themeNames keeps System first, then the light palettes, then the dark ones.
// Within each, the familiar GitHub and VS Code looks come first, and a family
// stays together, its variants side by side, so one is found beside the others.
var themeNames = []string{
	"System",
	// Light.
	"GitHub Light",
	"Light Modern",
	"High Contrast Light",
	"Snow",
	"Paper",
	"Cream",
	"Sage",
	"Mint",
	"Sky",
	"Lavender",
	"Typewriter",
	// Dark.
	"GitHub Dark",
	"Dark Modern",
	"High Contrast",
	"One Dark",
	"Dracula",
	"Nord",
	"Tokyo Night",
	"Tokyo Night Storm",
	"Catppuccin Mocha",
	"Catppuccin Macchiato",
	"Catppuccin Frappé",
	"Gruvbox Dark",
	"Ayu Mirage",
	"Rosé Pine",
	"Kanagawa Wave",
	"Fleeting Dark",
	"Fleeting Night",
	"Typewriter Dark",
}

// retiredLightThemes maps themes that were replaced to their closest
// successor, so a saved choice keeps a similar look.
var retiredLightThemes = map[string]string{
	"Solarized Dark":   "Nord",
	"Everforest Dark":  "Gruvbox Dark",
	"One Light":        "Snow",
	"Ayu Light":        "Snow",
	"Catppuccin Latte": "Sky",
	"Solarized Light":  "Cream",
	"Gruvbox Light":    "Cream",
	"Rosé Pine Dawn":   "Lavender",
}

var themeChoices = map[string]themeChoice{
	"System": {build: systemLightTheme},
	// Fleeting Dark and Fleeting Night follow the Fleeting theme for Zed: a cool
	// blue-slate page with a blue accent, and a Dracula-like page with a soft violet accent.
	"Fleeting Dark": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#1e232c", surface: "#242a33", surfaceHover: "#2d343f",
			surfacePressed: "#373f4c", border: "#3a4150", text: "#f8f8f2",
			textMuted: "#8a909c", accent: "#6fb7e8", accentHover: "#88c5ee",
			accentPressed: "#559fd0", accentText: "#1e232c", danger: "#f44747",
			warning: "#e5c07b", success: "#98c379",
			selection: style.RGBA(111, 183, 232, 0.28), focus: style.RGBA(111, 183, 232, 0.6),
		})
	}},
	"Fleeting Night": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#282a36", surface: "#313345", surfaceHover: "#3b3e52",
			surfacePressed: "#44475a", border: "#4d5066", text: "#f6f6f4",
			textMuted: "#8b8fa3", accent: "#b69be6", accentHover: "#c6aeee",
			accentPressed: "#9a80d0", accentText: "#282a36", danger: "#ff5555",
			warning: "#ffc07c", success: "#50fa7b",
			selection: style.RGBA(182, 155, 230, 0.28), focus: style.RGBA(182, 155, 230, 0.6),
		})
	}},
	"Tokyo Night": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#1a1b26", surface: "#24283b", surfaceHover: "#2f3549",
			surfacePressed: "#3b4261", border: "#414868", text: "#c0caf5",
			textMuted: "#787c99", accent: "#8aa4dc", accentHover: "#9db3e6",
			accentPressed: "#7089c0", accentText: "#1a1b26", danger: "#f7768e",
			warning: "#e0af68", success: "#9ece6a",
			selection: style.RGBA(138, 164, 220, 0.3), focus: style.RGBA(138, 164, 220, 0.6),
		})
	}},
	// Tokyo Night Storm: the Tokyo Night palette on its lighter, bluer slate page.
	"Tokyo Night Storm": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#24283b", surface: "#2f334d", surfaceHover: "#3a3f5c",
			surfacePressed: "#454b6b", border: "#414868", text: "#c0caf5",
			textMuted: "#8a93bd", accent: "#8aa4dc", accentHover: "#9db3e6",
			accentPressed: "#7089c0", accentText: "#24283b", danger: "#f7768e",
			warning: "#e0af68", success: "#9ece6a",
			selection: style.RGBA(138, 164, 220, 0.3), focus: style.RGBA(138, 164, 220, 0.6),
		})
	}},
	// VS Code's Dark Modern, the default dark theme since 2023: a near-black
	// #1f1f1f editor, #cccccc text and the #0078d4 blue VS Code uses for focus
	// and buttons.
	"Dark Modern": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#1f1f1f", surface: "#262626", surfaceHover: "#313131",
			surfacePressed: "#3c3c3c", border: "#3c3c3c", text: "#cccccc",
			textMuted: "#9d9d9d", accent: "#7ba3d6", accentHover: "#8fb3e0",
			accentPressed: "#628cc0", accentText: "#1f1f1f", danger: "#f85149",
			warning: "#cca700", success: "#2ea043",
			selection: style.RGBA(123, 163, 214, 0.32), focus: style.RGBA(123, 163, 214, 0.75),
		})
	}},
	"Dracula": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#282a36", surface: "#343746", surfaceHover: "#424450",
			surfacePressed: "#4d5065", border: "#44475a", text: "#f8f8f2",
			textMuted: "#8b8fa8", accent: "#b79ce6", accentHover: "#c5b0ec",
			accentPressed: "#9f82d0", accentText: "#282a36", danger: "#ff5555",
			warning: "#ffb86c", success: "#50fa7b",
			selection: style.RGBA(183, 156, 230, 0.35), focus: style.RGBA(183, 156, 230, 0.6),
		})
	}},
	"Gruvbox Dark": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#282828", surface: "#3c3836", surfaceHover: "#504945",
			surfacePressed: "#665c54", border: "#504945", text: "#ebdbb2",
			textMuted: "#a89984", accent: "#d8a657", accentHover: "#e3b872",
			accentPressed: "#b98a3e", accentText: "#282828", danger: "#fb4934",
			warning: "#fe8019", success: "#b8bb26",
			selection: style.RGBA(216, 166, 87, 0.3), focus: style.RGBA(216, 166, 87, 0.55),
		})
	}},
	"GitHub Dark": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#0d1117", surface: "#161b22", surfaceHover: "#21262d",
			surfacePressed: "#30363d", border: "#30363d", text: "#e6edf3",
			textMuted: "#8b949e", accent: "#7aa2dc", accentHover: "#8fb3e6",
			accentPressed: "#6288c0", accentText: "#0d1117", danger: "#f85149",
			warning: "#d29922", success: "#3fb950",
			selection: style.RGBA(122, 162, 220, 0.35), focus: style.RGBA(122, 162, 220, 0.6),
		})
	}},
	"Nord": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#2e3440", surface: "#3b4252", surfaceHover: "#434c5e",
			surfacePressed: "#4c566a", border: "#434c5e", text: "#eceff4",
			textMuted: "#a3aab8", accent: "#88c0d0", accentHover: "#9fd3e0",
			accentPressed: "#6ba8b8", accentText: "#2e3440", danger: "#bf616a",
			warning: "#ebcb8b", success: "#a3be8c",
			selection: style.RGBA(136, 192, 208, 0.3), focus: style.RGBA(136, 192, 208, 0.55),
		})
	}},
	"One Dark": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#282c34", surface: "#31353f", surfaceHover: "#3a3f4b",
			surfacePressed: "#444a57", border: "#3e4451", text: "#abb2bf",
			textMuted: "#7f848e", accent: "#7aa7d6", accentHover: "#8fb8e0",
			accentPressed: "#628dbc", accentText: "#282c34", danger: "#e06c75",
			warning: "#e5c07b", success: "#98c379",
			selection: style.RGBA(122, 167, 214, 0.3), focus: style.RGBA(122, 167, 214, 0.55),
		})
	}},
	"Catppuccin Frappé": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#303446", surface: "#414559", surfaceHover: "#51576d",
			surfacePressed: "#626880", border: "#51576d", text: "#c6d0f5",
			textMuted: "#a5adce", accent: "#8caaee", accentHover: "#a0b9f2",
			accentPressed: "#708bca", accentText: "#303446", danger: "#e78284",
			warning: "#e5c890", success: "#a6d189",
			selection: style.RGBA(140, 170, 238, 0.30), focus: style.RGBA(140, 170, 238, 0.58),
		})
	}},
	"Catppuccin Macchiato": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#24273a", surface: "#363a4f", surfaceHover: "#494d64",
			surfacePressed: "#5b6078", border: "#494d64", text: "#cad3f5",
			textMuted: "#a5adcb", accent: "#8aadf4", accentHover: "#9dbbf7",
			accentPressed: "#6d8fce", accentText: "#24273a", danger: "#ed8796",
			warning: "#eed49f", success: "#a6da95",
			selection: style.RGBA(138, 173, 244, 0.30), focus: style.RGBA(138, 173, 244, 0.58),
		})
	}},
	"Catppuccin Mocha": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#1e1e2e", surface: "#313244", surfaceHover: "#45475a",
			surfacePressed: "#585b70", border: "#45475a", text: "#cdd6f4",
			textMuted: "#a6adc8", accent: "#89b4fa", accentHover: "#9cc2ff",
			accentPressed: "#6c94d8", accentText: "#1e1e2e", danger: "#f38ba8",
			warning: "#fab387", success: "#a6e3a1",
			selection: style.RGBA(137, 180, 250, 0.32), focus: style.RGBA(137, 180, 250, 0.6),
		})
	}},
	"Rosé Pine": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#191724", surface: "#1f1d2e", surfaceHover: "#26233a",
			surfacePressed: "#403d52", border: "#403d52", text: "#e0def4",
			textMuted: "#908caa", accent: "#c4a7e7", accentHover: "#d2b8ed",
			accentPressed: "#a78bc8", accentText: "#191724", danger: "#eb6f92",
			warning: "#f6c177", success: "#95b1ac",
			selection: style.RGBA(196, 167, 231, 0.30), focus: style.RGBA(196, 167, 231, 0.58),
		})
	}},
	"Kanagawa Wave": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#1f1f28", surface: "#2a2a37", surfaceHover: "#363646",
			surfacePressed: "#54546d", border: "#54546d", text: "#dcd7ba",
			textMuted: "#938aa9", accent: "#7e9cd8", accentHover: "#9cacca",
			accentPressed: "#637eaf", accentText: "#16161d", danger: "#e46876",
			warning: "#dca561", success: "#98bb6c",
			selection: style.RGBA(45, 79, 103, 0.75), focus: style.RGBA(126, 156, 216, 0.55),
		})
	}},
	// Typewriter Dark: the Typewriter paper turned to a warm, dark brown page with
	// soft cream ink and a muted sand accent.
	"Typewriter Dark": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#2b2620", surface: "#35302a", surfaceHover: "#403a33",
			surfacePressed: "#4b443b", border: "#4f473d", text: "#d9cfbd",
			textMuted: "#a0957f", accent: "#a98f68", accentHover: "#b79c75",
			accentPressed: "#8f7854", accentText: "#2b2620", danger: "#d9826e",
			warning: "#d4a95a", success: "#9bb27a",
			selection: style.RGBA(169, 143, 104, 0.26), focus: style.RGBA(169, 143, 104, 0.55),
		})
	}},
	"Ayu Mirage": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#1f2430", surface: "#242936", surfaceHover: "#343d4b",
			surfacePressed: "#3d4757", border: "#46505c", text: "#cccac2",
			textMuted: "#707a8c", accent: "#dcb978", accentHover: "#e6c78e",
			accentPressed: "#bf9d5e", accentText: "#1f2430", danger: "#f28779",
			warning: "#ffad66", success: "#bae67e",
			selection: style.RGBA(220, 185, 120, 0.24), focus: style.RGBA(220, 185, 120, 0.50),
		})
	}},
	// GitHub Light is github.com's light theme as its stylesheet serves it
	// (Primer's "light"): the page, panel and control grays, the text and muted
	// text, and Primer's own red, amber and green. Its #0969da link blue is
	// softened to a paler #4a7fc1 for the accent, as the other themes soften
	// theirs, so buttons and highlights do not shout against the white page.
	"GitHub Light": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#ffffff", surface: "#f6f8fa", surfaceHover: "#eff2f5",
			surfacePressed: "#e6eaef", border: "#d1d9e0", text: "#1f2328",
			textMuted: "#59636e", accent: "#4a7fc1", accentHover: "#3f72b0",
			accentPressed: "#345f93", accentText: "#ffffff", danger: "#d1242f",
			warning: "#9a6700", success: "#1a7f37",
			selection: style.RGBA(74, 127, 193, 0.2), focus: style.RGBA(74, 127, 193, 0.55),
		})
	}},
	// Snow: clean white page, neutral gray text and a plain blue accent.
	"Snow": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#ffffff", surface: "#f5f5f5", surfaceHover: "#ebebeb",
			surfacePressed: "#e0e0e0", border: "#d4d4d4", text: "#333333",
			textMuted: "#666666", accent: "#4a6fa5", accentHover: "#3f6094",
			accentPressed: "#34507c", accentText: "#ffffff", danger: "#d32f2f",
			warning: "#b26a00", success: "#2e7d32",
			selection: style.RGBA(74, 111, 165, 0.2), focus: style.RGBA(74, 111, 165, 0.55),
		})
	}},
	// Paper: warm newsprint paper, near-black ink and an ink-blue accent.
	"Paper": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#f4f1ea", surface: "#ebe6da", surfaceHover: "#e1dbcc",
			surfacePressed: "#d5ceba", border: "#c9c1ab", text: "#222222",
			textMuted: "#5f594c", accent: "#3f5f7a", accentHover: "#365269",
			accentPressed: "#2b4256", accentText: "#ffffff", danger: "#c62828",
			warning: "#8a5a00", success: "#2e7d32",
			selection: style.RGBA(63, 95, 122, 0.2), focus: style.RGBA(63, 95, 122, 0.55),
		})
	}},
	// VS Code's Light Modern, its default light theme: a white editor, #3b3b3b
	// text and VS Code's panel grays, with its #005fb8 button blue softened.
	"Light Modern": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#ffffff", surface: "#f3f3f3", surfaceHover: "#e8e8e8",
			surfacePressed: "#dcdcdc", border: "#d4d4d4", text: "#3b3b3b",
			textMuted: "#616161", accent: "#4a78b0", accentHover: "#3f6a9e",
			accentPressed: "#335884", accentText: "#ffffff", danger: "#cd3131",
			warning: "#bf8803", success: "#107c10",
			selection: style.RGBA(74, 120, 176, 0.2), focus: style.RGBA(74, 120, 176, 0.55),
		})
	}},
	// Sage: white page, slate text and a muted sage green.
	"Sage": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#ffffff", surface: "#f1f6f4", surfaceHover: "#e4eeea",
			surfacePressed: "#d6e4de", border: "#c9d9d2", text: "#2c3e50",
			textMuted: "#5a6b7b", accent: "#437a5c", accentHover: "#3a6b50",
			accentPressed: "#2f5640", accentText: "#ffffff", danger: "#c62828",
			warning: "#9a6700", success: "#1f7a52",
			selection: style.RGBA(67, 122, 92, 0.2), focus: style.RGBA(67, 122, 92, 0.55),
		})
	}},
	// Sky: cool blue-gray page with navy text and a lapis blue accent.
	"Sky": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#f3f6fb", surface: "#e6ecf6", surfaceHover: "#d9e2f0",
			surfacePressed: "#cad6e8", border: "#bccadf", text: "#1f2a44",
			textMuted: "#55627e", accent: "#5471a8", accentHover: "#48639a",
			accentPressed: "#3a5180", accentText: "#ffffff", danger: "#c62828",
			warning: "#9a6700", success: "#2e7d32",
			selection: style.RGBA(84, 113, 168, 0.2), focus: style.RGBA(84, 113, 168, 0.55),
		})
	}},
	// Cream: cream page, brown-black text and an amber accent.
	"Cream": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#fffbea", surface: "#f6efcf", surfaceHover: "#eee5bd",
			surfacePressed: "#e3d7a4", border: "#d8cc9a", text: "#3a3320",
			textMuted: "#6e6544", accent: "#8f6a2e", accentHover: "#7d5c27",
			accentPressed: "#664b1f", accentText: "#ffffff", danger: "#b3261e",
			warning: "#8a6100", success: "#3f7a1f",
			selection: style.RGBA(143, 106, 46, 0.2), focus: style.RGBA(143, 106, 46, 0.55),
		})
	}},
	// Mint: soft green-white page with deep green-black text and a teal accent.
	"Mint": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#f2f8f5", surface: "#e2efe9", surfaceHover: "#d3e6dd",
			surfacePressed: "#c3dccf", border: "#b4d0c2", text: "#1d2b26",
			textMuted: "#4f6660", accent: "#437a73", accentHover: "#3a6b65",
			accentPressed: "#2f5651", accentText: "#ffffff", danger: "#c62828",
			warning: "#9a6700", success: "#2e7d32",
			selection: style.RGBA(67, 122, 115, 0.2), focus: style.RGBA(67, 122, 115, 0.55),
		})
	}},
	// Lavender: pale lavender page with dark violet text and a purple accent.
	"Lavender": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#faf7ff", surface: "#efe8fb", surfaceHover: "#e5dcf7",
			surfacePressed: "#d8ccf0", border: "#cbbde6", text: "#2b2340",
			textMuted: "#625a7a", accent: "#7a62ab", accentHover: "#6b559a",
			accentPressed: "#574679", accentText: "#ffffff", danger: "#c62828",
			warning: "#9a6700", success: "#2e7d32",
			selection: style.RGBA(122, 98, 171, 0.2), focus: style.RGBA(122, 98, 171, 0.55),
		})
	}},
	// Typewriter: aged cream paper, soft typewriter-ink brown text and a muted
	// sepia accent.
	"Typewriter": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#f1ebdd", surface: "#e6dfcc", surfaceHover: "#dcd4bf",
			surfacePressed: "#cfc6ae", border: "#c4bba2", text: "#3a322a",
			textMuted: "#6f6454", accent: "#83735a", accentHover: "#766750",
			accentPressed: "#62553f", accentText: "#ffffff", danger: "#a8432f",
			warning: "#8a6100", success: "#4f7a3a",
			selection: style.RGBA(131, 115, 90, 0.2), focus: style.RGBA(131, 115, 90, 0.55),
		})
	}},
	// VS Code's Light High Contrast roles: white editor and input surfaces,
	// dark foreground, navy contrast borders, and blue interactive accents.
	"High Contrast Light": {build: func() *ui.Theme {
		return palette(ui.LightTheme(), paletteColors{
			background: "#ffffff", surface: "#ffffff", surfaceHover: "#dcdcdc",
			surfacePressed: "#c8c8c8", border: "#0f4a85", text: "#292929",
			textMuted: "#515151", accent: "#3f6f9f", accentHover: "#345f8b",
			accentPressed: "#284c70", accentText: "#ffffff", danger: "#b5200d",
			warning: "#795e26", success: "#096d48",
			selection: style.RGBA(15, 74, 133, 0.22), focus: style.RGBA(0, 107, 189, 1),
		})
	}},
	// VS Code's Dark High Contrast roles: black editor and input surfaces,
	// white foreground, cyan contrast borders, and blue interactive accents.
	"High Contrast": {build: func() *ui.Theme {
		return palette(ui.DarkTheme(), paletteColors{
			background: "#000000", surface: "#000000", surfaceHover: "#2b2b2b",
			surfacePressed: "#404040", border: "#6fc3df", text: "#ffffff",
			textMuted: "#b3b3b3", accent: "#7fb4d6", accentHover: "#96c3e0",
			accentPressed: "#639cc0", accentText: "#000000", danger: "#f48771",
			warning: "#ffff00", success: "#7ca668",
			selection: style.RGBA(111, 195, 223, 0.38), focus: style.RGBA(111, 195, 223, 1),
		})
	}},
}

// paletteColors are the colors one palette overrides on a base theme; the
// metrics (spacing, radius, font) come from the settings afterwards.
type paletteColors struct {
	background, surface, surfaceHover, surfacePressed, border string
	text, textMuted                                           string
	accent, accentHover, accentPressed, accentText            string
	danger, warning, success                                  string
	selection, focus                                          style.Color
}

// systemLightTheme is the light appearance the System choice follows. The
// toolkit's own light theme is pure white with faint borders, which leaves a
// card, its controls and its dividers nearly the same color. This one keeps
// the same blue accent on a soft gray-white face, with surfaces, borders and
// muted text a step stronger so panes and controls read apart.
func systemLightTheme() *ui.Theme {
	return palette(ui.LightTheme(), paletteColors{
		background: "#f5f6f8", surface: "#e9ebf0", surfaceHover: "#dfe2e9",
		surfacePressed: "#d3d7e0", border: "#c4cad6", text: "#16181d",
		textMuted: "#566070", accent: "#4a6fb0", accentHover: "#3f60a0",
		accentPressed: "#34508a", accentText: "#ffffff", danger: "#c62828",
		warning: "#b45309", success: "#15803d",
		selection: style.RGBA(74, 111, 176, 0.22), focus: style.RGBA(74, 111, 176, 0.55),
	})
}

func palette(base *ui.Theme, c paletteColors) *ui.Theme {
	base.Background = style.Hex(c.background)
	base.Surface = style.Hex(c.surface)
	base.SurfaceHover = style.Hex(c.surfaceHover)
	base.SurfacePressed = style.Hex(c.surfacePressed)
	base.Border = style.Hex(c.border)
	base.Text = style.Hex(c.text)
	base.TextMuted = style.Hex(c.textMuted)
	base.Accent = style.Hex(c.accent)
	base.AccentHover = style.Hex(c.accentHover)
	base.AccentPressed = style.Hex(c.accentPressed)
	base.AccentText = style.Hex(c.accentText)
	base.Danger = style.Hex(c.danger)
	base.Warning = style.Hex(c.warning)
	base.Success = style.Hex(c.success)
	base.Selection = c.selection
	base.Focus = c.focus
	return base
}

// accentNames are the accent colors the settings offer, in the order the row
// draws them: around the color wheel, from blue to slate. The palette's own
// accent is the setting's empty value and is not among them.
var accentNames = []string{
	"Blue", "Sky", "Cyan", "Teal", "Emerald", "Green", "Lime", "Yellow",
	"Amber", "Orange", "Red", "Rose", "Pink", "Violet", "Lavender", "Indigo",
	"Slate",
}

// accentChoices are the colors behind accentNames: muted, low-chroma tones
// that read as a soft wash rather than a neon one, while still holding their
// own as text and icons on a dark or a light page.
var accentChoices = map[string]style.Color{
	"Blue":     style.Hex("#6b8fd6"),
	"Sky":      style.Hex("#6690b5"),
	"Cyan":     style.Hex("#5d95a3"),
	"Teal":     style.Hex("#5a9792"),
	"Emerald":  style.Hex("#5d9a86"),
	"Green":    style.Hex("#6b9a78"),
	"Lime":     style.Hex("#83954b"),
	"Yellow":   style.Hex("#9c8f3f"),
	"Amber":    style.Hex("#a68b45"),
	"Orange":   style.Hex("#bf7c50"),
	"Red":      style.Hex("#c56f6f"),
	"Rose":     style.Hex("#c26f7f"),
	"Pink":     style.Hex("#bf74a4"),
	"Violet":   style.Hex("#987bc4"),
	"Lavender": style.Hex("#8f78bd"),
	"Indigo":   style.Hex("#7d82cf"),
	"Slate":    style.Hex("#7d8aa0"),
}

// parseCustomAccent accepts only the opaque six-digit hex form saved by the
// picker. Settings files are untrusted input, so malformed values never reach
// ui.Hex, which intentionally panics on programmer errors.
func parseCustomAccent(value string) (style.Color, bool) {
	if len(value) != 7 || value[0] != '#' {
		return style.Color{}, false
	}
	rgb, err := strconv.ParseUint(value[1:], 16, 24)
	if err != nil {
		return style.Color{}, false
	}
	return style.RGB(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb)), true
}

func formatCustomAccent(color style.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
}

func accentColor(value string) (style.Color, bool) {
	if color, ok := accentChoices[value]; ok {
		return color, true
	}
	return parseCustomAccent(value)
}

// accentText is the text drawn on an accent fill. Arbitrary picker colors need
// a contrast comparison, rather than a hue-specific threshold, to remain legible.
func accentText(color style.Color) style.Color {
	linear := func(channel uint8) float64 {
		value := float64(channel) / 255
		if value <= 0.04045 {
			return value / 12.92
		}
		return math.Pow((value+0.055)/1.055, 2.4)
	}
	luminance := 0.2126*linear(color.R) + 0.7152*linear(color.G) + 0.0722*linear(color.B)
	if luminance < 0.179 {
		return style.Hex("#ffffff")
	}
	return style.Hex("#15171f")
}

// applyAccent paints a palette with the chosen accent color: the button
// fill, its hover and press, the text on it, and the selection and focus
// washes that follow the accent elsewhere.
func applyAccent(t *ui.Theme, color style.Color) {
	white, black := style.RGB(255, 255, 255), style.RGB(0, 0, 0)
	color = style.RGB(color.R, color.G, color.B)
	t.Accent = color
	t.AccentText = accentText(color)
	if t.Dark {
		t.AccentHover = color.Mix(white, 0.16)
		t.AccentPressed = color.Mix(black, 0.20)
		t.Selection = color.Alpha(0.30)
	} else {
		// A light page keeps the accent readable by darkening it under the
		// pointer rather than washing it out.
		t.AccentHover = color.Mix(black, 0.10)
		t.AccentPressed = color.Mix(black, 0.22)
		t.Selection = color.Alpha(0.22)
	}
	t.Focus = color.Alpha(0.6)
}

// themeCache memoizes the constructed themes: a frame asks for its theme on
// every paint, and rebuilding the base palette allocates a struct and about
// twenty colors each time. The key covers every field that can influence the
// result, and callers treat the theme as read-only.
var themeCacheMu sync.Mutex
var themeCache = map[string]*ui.Theme{}

// themeSignature keys the theme cache by the metrics and colors a frame may
// differ on. The buffer font is deliberately absent: it does not reach the
// window theme.
func themeSignature(s appSettings) string {
	custom := ""
	if i := customThemeIndex(s.CustomThemes, s.Theme); i >= 0 {
		custom = customThemeSignature(s.CustomThemes[i].customThemeSetting)
	}
	return s.Theme + "|" + custom + "|" +
		strconv.FormatFloat(s.FontSize, 'f', -1, 64) + "|" +
		s.Font + "|" +
		strconv.FormatFloat(s.Spacing, 'f', -1, 64) + "|" +
		strconv.FormatFloat(s.Radius, 'f', -1, 64) + "|" +
		s.Accent
}

func themeForSettingsCached(s appSettings, systemDark bool) *ui.Theme {
	key := themeSignature(s)
	if systemDark {
		key += "|dark"
	} else {
		key += "|light"
	}
	themeCacheMu.Lock()
	cached, ok := themeCache[key]
	themeCacheMu.Unlock()
	if ok {
		return cached
	}
	built := themeForSettings(s, systemDark)
	themeCacheMu.Lock()
	if len(themeCache) >= 16 {
		themeCache = map[string]*ui.Theme{}
	}
	themeCache[key] = built
	themeCacheMu.Unlock()
	return built
}

// themeForSettings builds the theme of a frame: the chosen palette, or, for
// System, the light or dark base matching the desktop's appearance, with the
// settings' metrics and accent layered on it.
func themeForSettings(s appSettings, systemDark bool) *ui.Theme {
	var t *ui.Theme
	choice, ok := themeChoices[s.Theme]
	if i := customThemeIndex(s.CustomThemes, s.Theme); i >= 0 {
		t = buildCustomTheme(s.CustomThemes[i].customThemeSetting)
	} else if !ok || s.Theme == "System" {
		t = systemLightTheme()
		if systemDark {
			t = ui.DarkTheme()
		}
	} else {
		t = choice.build()
	}
	if s.FontSize > 0 {
		t.FontSize = float32(s.FontSize)
	}
	if f := strings.TrimSpace(s.Font); f != "" && f != "System" {
		t.Font = f
	}
	if s.Spacing > 0 {
		t.Spacing = float32(s.Spacing)
	}
	t.Radius = float32(s.Radius)
	if color, ok := accentColor(s.Accent); ok {
		applyAccent(t, color)
	}
	// Preserve selected rows and the active navigation when another app owns
	// the keyboard. MyGo otherwise replaces the accent with a neutral gray.
	t.InactiveAccent = t.Accent
	return t
}

// fontChoices lists every family the text stack can use. Keep the saved
// family when it is no longer installed so opening Settings does not silently
// change it to another font.
func fontChoices(selected string) []string {
	return fontChoicesFrom(ui.FontFamilies(), selected)
}

func fontChoicesFrom(families []ui.FontFamily, selected string) []string {
	choices := make([]string, 1, len(families)+2)
	choices[0] = "System"
	selected = strings.TrimSpace(selected)
	if selected != "" && selected != "System" {
		choices = append(choices, selected)
	}
	for _, family := range families {
		if name := strings.TrimSpace(family.Name); name != "" {
			choices = append(choices, name)
		}
	}
	sort.SliceStable(choices[1:], func(i, j int) bool {
		return strings.ToLower(choices[i+1]) < strings.ToLower(choices[j+1])
	})
	return slices.Compact(choices)
}

// normalizeCommandList drops blanks and duplicates, keeps the first (newest)
// occurrence and caps the list.
func normalizeCommandList(values []string, limit int) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, min(len(values), limit))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
		if len(out) == limit {
			break
		}
	}
	return out
}

// normalizeFontWeight keeps a weight on the steps from 100 to 900; one that is
// missing or out of range takes the fallback.
func normalizeFontWeight(weight, fallback int) int {
	if weight < 100 || weight > 900 {
		return fallback
	}
	return (weight + 50) / 100 * 100
}
