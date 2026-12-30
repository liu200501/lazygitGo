package app

import (
	"github.com/egoist/mygo/ui"
	// settingsUIState owns transient Settings controls and the decoded Home
	// background. Persisted appSettings and settingsLoaded remain separate.
)

type settingsUIState struct {
	// navCollapsed folds the page list to its icons.
	navCollapsed bool
	// navWidth is the dragged width of the page list while it is open.
	navWidth                  float32
	open                      bool
	shellTest                 shellTestState
	page                      int
	typographyTab             *ui.Signal[int]
	revealShortcuts           bool
	conflictActionStyleChoice int
	hunkWordingChoice         int
	autoFetchChoice           int
	indexLimitChoice          string
	searchQuery               string
	// modifiedOpen shows the card of settings that differ from the defaults.
	modifiedOpen bool
	// terminalKeysOpen shows the dialog with the terminals' shortcuts.
	terminalKeysOpen bool
	// prefixKeysOpen shows the dialog with the keys after the prefix.
	prefixKeysOpen bool
	// terminalBackupsOpen shows the dialog with the earlier terminals.
	terminalBackupsOpen bool
	// integrations is the dialog with the agents that can note their conversation.
	integrations integrationsState
	// licensesOpen shows the licenses of the work of others in the app.
	licensesOpen bool
	// licensesShown has the names of those whose license is unfolded.
	licensesShown map[string]bool
	searchInput   ui.Element

	customEditorFormOpen    bool
	customEditorFormName    string
	customEditorFormCommand string
	customEditorFormError   string

	customCommandFormOpen     bool
	customCommandExamplesOpen bool
	customCommandFormEdit     int
	customCommandFormName     string
	customCommandFormCommand  string
	customCommandFormKey      string
	customCommandFormConfirm  bool
	customCommandFormContexts []string
	customCommandFormError    string

	hookForm      hookFormState
	snippetForm   editorSnippetForm
	formatterForm editorFormatterForm
	commitTagForm commitTagRuleForm
	// commitTagsOpen shows the list of the tags.
	commitTagsOpen bool
	// commitTagsChange counts the changes that the list is drawn again for.
	commitTagsChange int
	transfer         settingsTransferState

	searchExcludedDirectoryDraft string
	terminalFontFeaturesDraft    string
	terminalFontFeaturesEditing  bool

	// Network settings drafts and feedback. The proxy fields are applied
	// explicitly, so typing never changes the running proxy mid-address.
	softwareProxyDraft   string
	softwareProxyMessage string
	softwareProxyFailed  bool
	gitProxyDraft        string
	gitProxyMessage      string
	gitProxyFailed       bool
	gitProxyDetected     bool
	gitProxyDetectedFrom string
	gitProxyDetectedVal  string
	gitProxyToken        uint64
	gitProxyChecking     bool

	// The theme editor is its own dialog over the window (and over Settings).
	themeEditorOpen bool
	// themeEditorIndex is the saved theme being edited, or -1 for a new one
	// that is saved on its first edit (themeEditorDraft holds it until then).
	themeEditorIndex     int
	themeEditorDraft     namedCustomTheme
	themeEditorPrevious  string
	themeEditorCreated   bool
	themeEditorName      string
	themeEditorNameErr   string
	themeEditorNameFocus focusRequest
	themeEditorRenaming  bool
	themeEditorStart     string
	themeEditorMode      int
	themeEditorJSON      themeJSONDraft

	homeBackground             *ui.Bitmap
	homeBackgroundPath         string
	homeBackgroundPending      string
	homeBackgroundFailed       string
	homeBackgroundGeneration   uint64
	homeBackgroundSelectionSeq uint64
	// homeThumbs are small copies of the kept Home images, by path, while the
	// Appearance page shows them. One that is being read, or cannot be, is nil.
	homeThumbs map[string]*ui.Bitmap
}

func (s *settingsUIState) closeCustomEditorForm() {
	s.customEditorFormOpen = false
	s.customEditorFormName = ""
	s.customEditorFormCommand = ""
	s.customEditorFormError = ""
}

// close keeps the selected page and custom-command draft, matching the
// existing modal behavior, while retiring controls scoped to this opening.
func (s *settingsUIState) close() {
	s.open = false
	s.revealShortcuts = false
	seekSetting("")
	s.searchQuery = ""
	s.gitProxyToken++
	s.gitProxyChecking = false
	s.integrations.open = false
	s.prefixKeysOpen = false
	s.modifiedOpen, s.terminalKeysOpen, s.terminalBackupsOpen, s.licensesOpen = false, false, false, false
	s.homeThumbs = nil
	s.transfer = settingsTransferState{seq: s.transfer.seq + 1}
	s.formatterForm, s.snippetForm = editorFormatterForm{}, editorSnippetForm{}
	s.commitTagForm, s.commitTagsOpen = commitTagRuleForm{}, false
	s.closeCustomEditorForm()
}

func (s *settingsUIState) closeCustomCommandForm() {
	s.customCommandFormOpen = false
	s.customCommandFormError = ""
}

// invalidateHomeBackground rejects every unfinished picker and decoder. The
// persisted image path is intentionally independent of this transient reset.
func (s *settingsUIState) invalidateHomeBackground() {
	s.homeBackgroundSelectionSeq++
	s.homeBackgroundGeneration++
	s.homeBackgroundPending = ""
	s.homeBackgroundFailed = ""
}

func (s *settingsUIState) clearHomeBackground() {
	s.invalidateHomeBackground()
	s.homeBackground = nil
	s.homeBackgroundPath = ""
}
