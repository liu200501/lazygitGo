package app

import (
	"errors"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// filenamePlaceholder and linePlaceholder are what an editor command writes
// where it wants the file and the line. A command that names no file has the
// path appended to it, so `code --wait` still opens the file it was asked to.
const (
	filenamePlaceholder = "{{filename}}"
	linePlaceholder     = "{{line}}"
)

// editorPreset is one editor Settings offers, with the command its own
// installer puts on the PATH; choosing it stores the command, so the setting
// stays one plain string the user can edit as they like.
type editorPreset struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

// editorPresets are the editors Settings offers, in the order they
// draw them. They follow the commands their own installers write: VS Code's
// `code`, Zed's `zed` and Neovim's `nvim`.
var editorPresets = []editorPreset{
	{Name: builtInEditorCommand, Command: builtInEditorCommand},
	{Name: "VS Code", Command: vsCodeEditorCommand},
	{Name: "Zed", Command: "zed " + filenamePlaceholder},
	{Name: "Neovim", Command: "nvim +" + linePlaceholder + " " + filenamePlaceholder},
}

// Built-in uses lazygitGo's Code page. The external command remains a plain
// setting so existing VS Code, Zed, Neovim, and custom configurations keep working.
const (
	builtInEditorCommand = "Built-in"
	vsCodeEditorCommand  = "code --wait " + filenamePlaceholder
	defaultEditorCommand = builtInEditorCommand
)

var (
	// errEditorMissing is what the launcher reports when the editor's
	// command is not on the PATH, so the app can tell the user to install
	// it rather than pass on the shell's own wording.
	errEditorMissing = errors.New("the editor's command is not on the PATH")
	// errEditorQuote is an editor command whose quoting never closes.
	errEditorQuote = errors.New("the editor command has an unclosed quote")
	// errEditorCommandEmpty is an editor command with nothing in it.
	errEditorCommandEmpty = errors.New("no editor command is set")
)

// editorGOOS selects platform-specific editor discovery; tests replace it to
// reproduce a Finder-launched macOS app's environment on another host.
var editorGOOS = runtime.GOOS

// runEditorTemplate starts the configured editor for path, at line (0 when
// the file is opened whole). It is a seam so a test can check the command and
// arguments without launching an editor.
var runEditorTemplate = func(command, path string, line int) error {
	args, err := editorCommandArgs(command, path, line)
	if err != nil {
		return err
	}
	cmd := exec.Command(resolveEditorProgram(args[0]), args[1:]...)
	if terminalEditorProgram(args[0]) {
		args[0] = resolveEditorProgram(args[0])
		cmd, err = terminalEditorCommand(editorGOOS, args, path, exec.LookPath)
		if err != nil {
			return err
		}
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return errEditorMissing
		}
		return err
	}
	// The command hands the file to the editor and returns; it is waited
	// for on its own so it leaves no zombie behind.
	go func() {
		defer recoverBackgroundLog()
		_ = cmd.Wait()
	}()
	return nil
}

// resolveEditorProgram keeps PATH as the first choice. Finder does not give a
// macOS app every PATH entry from the user's shell, so installed editors also
// get their app-bundle or Homebrew executables as fallbacks. Explicit paths and
// every other platform stay exactly as configured.
func resolveEditorProgram(program string) string {
	if editorGOOS != "darwin" || strings.ContainsAny(program, `/\`) {
		return program
	}
	if _, err := exec.LookPath(program); err == nil {
		return program
	}
	var candidates []string
	if program == "code" {
		const bundleCLI = "Visual Studio Code.app/Contents/Resources/app/bin/code"
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			candidates = append(candidates, filepath.Join(home, "Applications", bundleCLI))
		}
		candidates = append(candidates, filepath.Join("/Applications", bundleCLI))
	} else if terminalEditorProgram(program) {
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"} {
			candidates = append(candidates, filepath.Join(dir, program))
		}
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return candidate
		}
	}
	return program
}

// editorCommandArgs fills the placeholders of an editor command and splits it
// into the program and its arguments. The command is split before the path is
// filled in, so a path with spaces stays one argument without being quoted.
func editorCommandArgs(command, path string, line int) ([]string, error) {
	args, err := splitEditorCommand(command)
	if err != nil {
		return nil, err
	}
	if len(args) == 0 {
		return nil, errEditorCommandEmpty
	}
	if line <= 0 {
		line = 1
	}
	if distro, linux, ok := repository.WSLLocation(path); ok && (args[0] == "code" || args[0] == "code-insiders") && !slices.Contains(args, "--remote") {
		args = slices.Insert(args, 1, "--remote", "wsl+"+distro)
		path = linux
	}
	named := false
	for i, arg := range args {
		if strings.Contains(arg, filenamePlaceholder) {
			named = true
		}
		arg = strings.ReplaceAll(arg, filenamePlaceholder, path)
		arg = strings.ReplaceAll(arg, linePlaceholder, strconv.Itoa(line))
		args[i] = arg
	}
	if !named {
		args = append(args, path)
	}
	return args, nil
}

// splitEditorCommand splits a command line on spaces, keeping runs the user
// quoted together, so an argument may hold a space of its own.
func splitEditorCommand(command string) ([]string, error) {
	var args []string
	var current strings.Builder
	var quote rune
	started := false
	flush := func() {
		if started {
			args = append(args, current.String())
			current.Reset()
			started = false
		}
	}
	for _, r := range command {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			started = true
		case r == ' ' || r == '\t' || r == '\n':
			flush()
		default:
			current.WriteRune(r)
			started = true
		}
	}
	if quote != 0 {
		return nil, errEditorQuote
	}
	flush()
	return args, nil
}

// editorProgram names the program an editor command runs, to tell the user
// which command a missing binary is.
func editorProgram(command string) string {
	args, err := splitEditorCommand(command)
	if err != nil || len(args) == 0 {
		return strings.TrimSpace(command)
	}
	return args[0]
}

// allEditorPresets combines the built-in choices with the user's saved external
// editors. Custom names never alter the editor command's documented placeholders.
func (a *app) allEditorPresets() []editorPreset {
	presets := make([]editorPreset, 0, len(editorPresets)+len(a.settings.ExternalEditors))
	for _, preset := range editorPresets {
		if !slices.Contains(a.settings.RemovedEditorPresets, preset.Name) {
			presets = append(presets, preset)
		}
	}
	return append(presets, a.settings.ExternalEditors...)
}

// externalEditors are the presets that open files outside this app: all but
// the built-in one. Menus offering another editor list these.
func (a *app) externalEditors() []editorPreset {
	return slices.DeleteFunc(a.allEditorPresets(), func(preset editorPreset) bool {
		return preset.Command == builtInEditorCommand
	})
}

// removeEditorPreset deletes an external editor. Deleting the chosen one goes
// back to the built-in editor.
func (a *app) removeEditorPreset(preset editorPreset) {
	if preset.Command == builtInEditorCommand {
		return
	}
	custom := len(a.settings.ExternalEditors)
	a.settings.ExternalEditors = slices.DeleteFunc(slices.Clone(a.settings.ExternalEditors), func(e editorPreset) bool {
		return e.Name == preset.Name
	})
	if len(a.settings.ExternalEditors) == custom {
		a.settings.RemovedEditorPresets = append(slices.Clone(a.settings.RemovedEditorPresets), preset.Name)
	}
	if effectiveEditorCommand(a.settings.EditorCommand) == preset.Command {
		a.settings.EditorCommand = builtInEditorCommand
	}
	a.settingsChanged()
}

// normalizeExternalEditors discards unusable or ambiguous persisted entries.
// Names are unique across all presets so every menu action remains unambiguous.
func normalizeExternalEditors(editors []editorPreset, removed ...string) []editorPreset {
	if len(editors) == 0 {
		return nil
	}
	names := make(map[string]bool, len(editorPresets)+len(editors))
	for _, preset := range editorPresets {
		// A deleted preset's name is free for an editor of the user's own.
		if !slices.Contains(removed, preset.Name) {
			names[strings.ToLower(preset.Name)] = true
		}
	}
	normalized := make([]editorPreset, 0, len(editors))
	for _, editor := range editors {
		editor.Name = strings.TrimSpace(editor.Name)
		editor.Command = strings.TrimSpace(editor.Command)
		key := strings.ToLower(editor.Name)
		if !validExternalEditor(editor) || names[key] {
			continue
		}
		names[key] = true
		normalized = append(normalized, editor)
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func validExternalEditor(editor editorPreset) bool {
	if editor.Name == "" || editor.Command == "" ||
		strings.ContainsAny(editor.Name, "\r\n\x00") || strings.ContainsAny(editor.Command, "\r\n\x00") ||
		strings.EqualFold(editor.Command, builtInEditorCommand) {
		return false
	}
	_, err := splitEditorCommand(editor.Command)
	return err == nil
}

// effectiveEditorCommand is the command the app launches: the setting, or the
// default when it is empty.
func effectiveEditorCommand(command string) string {
	if trimmed := strings.TrimSpace(command); trimmed != "" {
		return trimmed
	}
	return defaultEditorCommand
}

// launchEditor runs the configured editor command for path, at line.
func (a *app) launchEditor(path string, line int) {
	a.launchEditorCommand(effectiveEditorCommand(a.settings.EditorCommand), path, line)
}

// launchEditorCommand opens one explicit command without changing the saved
// editor preference, and says what to do when the machine cannot launch it.
func (a *app) launchEditorCommand(command, path string, line int) {
	if command == builtInEditorCommand {
		a.openBuiltInEditor(path, line)
		return
	}
	// An SSH path belongs to the remote host, not to a locally installed editor.
	// Keep this guard beside the process boundary as well as hiding the actions.
	if a.location.IsRemote() {
		return
	}
	if err := runEditorTemplate(command, path, line); err != nil {
		description := safeError(err)
		switch {
		case errors.Is(err, errEditorMissing):
			description = trf("%s was not found on the PATH. Install it, or choose another editor command in Settings.",
				editorProgram(command))
		case errors.Is(err, errEditorQuote), errors.Is(err, errEditorCommandEmpty):
			description = tr("Set an editor command in Settings, with {{filename}} where the file should go.")
		}
		a.notify("error", tr("Could not open the editor"), description)
	}
}

// folderOfFile is the repository a file is in, or else the file's own folder.
func folderOfFile(path string) string {
	own := filepath.Dir(path)
	for dir := own; ; {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			return own
		}
		dir = up
	}
}

// openBuiltInEditor opens Code for the current repository and, when path names
// a file in it, reveals that file in the explorer. From Home, the repository is
// opened first; Code is already its destination when loading finishes.
func (a *app) openBuiltInEditor(path string, line int) {
	if a.onCard != nil {
		a.onCard.takeFocus = true
	} else if a.term.onPage && a.cardOf != nil && a.cardOf().openFile(a, path, line) {
		return
	}
	if a.term.free {
		if a.openEditorFile != nil {
			root := folderOfFile(path)
			if relative, err := filepath.Rel(root, path); err == nil {
				a.openEditorFile(root, filepath.ToSlash(relative))
			}
		}
		return
	}
	if a.term.holder {
		if relative, err := filepath.Rel(a.snapshot.Root, path); err == nil && a.openEditorFile != nil {
			a.openEditorFile(a.snapshot.Root, filepath.ToSlash(relative))
		}
		return
	}
	if a.onCard == nil {
		a.leaveTerminalsPage()
	}
	if a.snapshot.Root == "" {
		if !a.sectionVisible(sectionCode) {
			a.setSectionVisible(sectionCode, true)
			a.saveSettings()
		}
		a.workspaceTab = sectionCode
		a.openRecent(path)
		return
	}
	var relative string
	var ok bool
	if a.location.IsRemote() {
		if a.location.Valid() && a.location.Root == a.snapshot.Root {
			relative, ok = codeEditorRemoteRelativePath(a.snapshot.Root, path)
		}
	} else {
		relative, ok = codeEditorRelativePath(a.snapshot.Root, path)
	}
	if !ok {
		a.notify("error", tr("Could not open the file"), tr("The built-in editor can only open files in this repository."))
		return
	}
	if !a.sectionVisible(sectionCode) {
		a.setSectionVisible(sectionCode, true)
		a.saveSettings()
	}
	a.setWorkspaceTab(sectionCode)
	if relative == "" {
		return
	}
	if a.location.IsRemote() {
		a.openCodeDocumentLocation(relative, "", false, line, 0, false)
	} else {
		a.openCodeFile(relative, line)
	}
	a.revealCodeFile(relative)
}

// editorFileLstat is a test seam for keeping local-only filesystem validation
// out of the SSH document-opening path.
var editorFileLstat = os.Lstat

// openGitFileInBuiltInEditor validates a working-tree path at action time.
// Git row state may be stale, and a historical file is not necessarily still
// present, so every failure is reported without switching the Code workspace.
func (a *app) openGitFileInBuiltInEditor(root, relative string) {
	a.openGitFileInBuiltInEditorAt(root, relative, 0)
}

// openGitFileInBuiltInEditorAt also goes to a line, 0 for none.
func (a *app) openGitFileInBuiltInEditorAt(root, relative string, line int) {
	fail := func(description string) {
		a.notify("error", tr("Could not open the file"), description)
	}
	if root == "" || a.snapshot.Root != root {
		fail(tr("The editor is showing another repository. Reopen the file's repository and try again."))
		return
	}
	if !validCodeRelativePath(relative) {
		fail(tr("The built-in editor can only open files in this repository."))
		return
	}
	if a.location.IsRemote() {
		// The remote reader performs its own Lstat; a remote POSIX path must
		// never be checked on the local filesystem.
		filename, err := remoteWorkspacePath(root, relative)
		if err != nil {
			fail(tr("The built-in editor can only open files in this repository."))
			return
		}
		a.openBuiltInEditor(filename, line)
		return
	}
	filename := filepath.Join(root, filepath.FromSlash(relative))
	info, err := editorFileLstat(filename)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fail(tr("The file has been deleted or no longer exists."))
		} else {
			fail(safeError(err))
		}
		return
	}
	// Match the Explorer's file contract. In particular this rejects folders,
	// submodule gitlinks, device files, and links that could leave the repo.
	if !info.Mode().IsRegular() {
		fail(tr("Only regular files in this repository can be opened in the built-in editor."))
		return
	}
	a.openBuiltInEditor(filename, line)
}

func codeEditorRelativePath(root, name string) (string, bool) {
	root, rootErr := filepath.Abs(root)
	name, nameErr := filepath.Abs(name)
	if rootErr != nil || nameErr != nil {
		return "", false
	}
	relative, err := filepath.Rel(root, name)
	if err != nil {
		return "", false
	}
	if relative == "." {
		return "", true
	}
	relative = filepath.ToSlash(relative)
	if !validCodeRelativePath(relative) {
		return "", false
	}
	return relative, true
}

func codeEditorRemoteRelativePath(root, name string) (string, bool) {
	if root == "" || !pathpkg.IsAbs(root) || !pathpkg.IsAbs(name) {
		return "", false
	}
	root, name = pathpkg.Clean(root), pathpkg.Clean(name)
	if name == root {
		return "", true
	}
	prefix := strings.TrimSuffix(root, "/") + "/"
	if !strings.HasPrefix(name, prefix) {
		return "", false
	}
	relative := strings.TrimPrefix(name, prefix)
	if _, err := remoteWorkspacePath(root, relative); err != nil {
		return "", false
	}
	return relative, true
}

// editorLaunchButton opens the path immediately with the configured command.
// Editor selection belongs in Settings, not in the launch action.
func (a *app) editorLaunchButton(label, tooltip, path string, line int) {
	button := compactIconButton(navButton("")).Label(tr(label))
	button.Children(func() { ui.Icon(fileCodeIcon).Style(s.FontSize(14)) })
	richTooltip(button, richTip{Title: tr(tooltip), Body: tr("Configure your editor in Settings → Editor.")})
	button.OnClick(handler(func() { a.launchEditor(path, line) }))
}

// editorButton opens the repository in the chosen editor, where its files are
// edited before they are staged here.
func (a *app) editorButton() {
	ui.DynamicOn(live(func() string {
		if a.snapshot.Root == "" || a.location.IsRemote() && effectiveEditorCommand(a.settings.EditorCommand) != builtInEditorCommand {
			return ""
		}
		return a.snapshot.Root
	}), func(root string) {
		if root != "" {
			a.editorLaunchButton("Open in editor", "Open this repository in your editor", root, 0)
		}
	})
}

func (a *app) repositoryExternalEditorButton() {
	ui.Show(live(func() bool { return a.snapshot.Root != "" && !a.location.IsRemote() }), func() {
		button := navButtonBase().Style(iconButtonSize(), iconFrame(), classicBevel(true), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
			s.Hover(s.Background(s.Palette.SurfaceHover))).
			Label(tr("Open repository in external editor")).
			Tooltip(tr("Open this repository in VS Code, Zed, or another editor"))
		button.Children(func() {
			ui.Icon(externalLinkIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Text))
		})
		button.PopoverMenuButton(safeEvent(a.repositoryExternalEditorMenu))
		keepStopArrows(button)
	})
}

// repositoryExternalEditorMenu offers direct workspace launches independently
// of the configured editor. Picking an IDE here is an action, not a preference.
func (a *app) repositoryExternalEditorMenu(m *ui.Menu) {
	if a.snapshot.Root == "" || a.location.IsRemote() {
		return
	}
	workspacePath := a.snapshot.Root
	if folder, ok := normalizedCodeSearchFolder(a.code.searchFolder); ok && folder != "" {
		workspacePath = filepath.Join(workspacePath, filepath.FromSlash(folder))
	}
	a.externalEditorItems(m, func(command string) {
		a.launchEditorCommand(command, workspacePath, 0)
	})
}

// externalEditorItems lists the external editors of Settings, running open
// with the command of the one picked, then offers to change the list.
func (a *app) externalEditorItems(m *ui.Menu, open func(command string)) {
	editors := a.externalEditors()
	for _, editor := range editors {
		m.Item(editor.Name).OnClick(handler(func() { open(editor.Command) }))
	}
	if len(editors) > 0 {
		m.Separator()
	}
	// TODO(mygo 1.0): this handler changes a.settingsUI.page, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(tr("Customize editor")).OnClick(handler(func() {
		a.settingsUI.page = settingsPageEditor
		a.openSettings()
	}))
}

// openInEditorItems offers a repository file to the built-in editor and to each
// external one. Every file's context menu has both.
func (a *app) openInEditorItems(m *ui.Menu, path string) {
	root := a.snapshot.Root
	m.Item(tr("Open in built-in editor")).OnClick(handler(func() { a.openGitFileInBuiltInEditor(root, path) }))
	if card := a.onCard; card != nil {
		m.Item(tr("Open in its own tab")).OnClick(handler(func() {
			if a.workspaceTab == sectionCode {
				a.openGitFileInBuiltInEditor(root, path)
			}
			card.shell.openCardTab()
		}))
	}
	a.openInExternalEditorMenu(m, path, 0)
}

// openInExternalEditorMenu is the "Open in editor" submenu of one file of the
// repository. An SSH repository's files are not on this computer, so it is
// disabled there.
func (a *app) openInExternalEditorMenu(m *ui.Menu, path string, line int) {
	root := a.snapshot.Root
	a.editorSubmenu(m, a.workingFilePath(path), line).Disabled(root == "" || a.location.IsRemote())
}

// editorSubmenu offers a local file to each external editor.
func (a *app) editorSubmenu(m *ui.Menu, filename string, line int) *ui.MenuItem {
	return m.Submenu(tr("Open in editor"), func(sub *ui.Menu) {
		a.externalEditorItems(sub, func(command string) {
			if info, err := os.Stat(filename); err != nil || info.IsDir() {
				a.notify("error", tr("Could not open the file"), tr("The file has been deleted or no longer exists."))
				return
			}
			a.launchEditorCommand(command, filename, line)
		})
	})
}

// fileEditorButton opens the selected file in the chosen editor, from the
// working tree, so hand edits beside the diff land in the same file.
func (a *app) fileEditorButton(file repository.File) {
	if a.location.IsRemote() && effectiveEditorCommand(a.settings.EditorCommand) != builtInEditorCommand {
		return
	}
	if path := a.workingFilePath(file.Path); path != "" {
		a.editorLaunchButton("Open file in editor", "Open this file in your editor", path, 0)
	}
}
