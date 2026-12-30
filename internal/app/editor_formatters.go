package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// What a formatter rule formats its files with.
const (
	editorFormatterCommand = ""       // the rule's command
	editorFormatterServer  = "server" // their language server
	editorFormatterOff     = "off"    // nothing
)

// When a formatter rule formats a file being saved.
const (
	editorFormatterOnSaveDefault = "" // as Format on save says
	editorFormatterOnSaveAlways  = "always"
	editorFormatterOnSaveNever   = "never"
)

// editorFormatter is the user's rule for formatting some files. The first rule
// a file matches is the one used, before the formatter set with its language
// server and the server itself.
type editorFormatter struct {
	// Files are the files it is for, as a snippet's: ".ts, .tsx" or "Dockerfile".
	Files   string `json:"files"`
	Use     string `json:"use,omitempty"`
	Command string `json:"command,omitempty"`
	OnSave  string `json:"onSave,omitempty"`
	// Requires are names of files, one of which the file's folder or one above
	// it in the workspace has: a project's own configuration.
	Requires string `json:"requires,omitempty"`
	// GlobalOnly runs the program on the PATH, not the project's copy of it.
	GlobalOnly bool `json:"globalOnly,omitempty"`
}

func (f editorFormatter) normalized() editorFormatter {
	f.Command = strings.TrimSpace(f.Command)
	f.Files = strings.Join(editorSnippetFiles(f.Files), ", ")
	f.Requires = strings.Join(editorSnippetFiles(f.Requires), ", ")
	if f.Use != editorFormatterServer && f.Use != editorFormatterOff {
		f.Use = editorFormatterCommand
	}
	if f.OnSave != editorFormatterOnSaveAlways && f.OnSave != editorFormatterOnSaveNever {
		f.OnSave = editorFormatterOnSaveDefault
	}
	return f
}

func (f editorFormatter) check() error {
	if f.Files == "" {
		return errors.New(tr("Enter the files to format, such as .ts, .tsx."))
	}
	if f.Use != editorFormatterCommand {
		return nil
	}
	if f.Command == "" {
		return errors.New(tr("Enter the command that formats the files."))
	}
	_, err := parseCodeFormatterCommand(f.Command, "file")
	return err
}

func normalizeEditorFormatters(formatters []editorFormatter) []editorFormatter {
	var kept []editorFormatter
	for _, formatter := range formatters {
		formatter = formatter.normalized()
		if formatter.Files != "" && (formatter.Use != editorFormatterCommand || formatter.Command != "") {
			kept = append(kept, formatter)
		}
	}
	return kept
}

// editorFormatterPresets are commands of well-known formatters that read a file
// from their standard input.
var editorFormatterPresets = []struct {
	name string
	rule editorFormatter
}{
	{"Prettier", editorFormatter{Files: ".js, .jsx, .ts, .tsx, .mjs, .cjs, .css, .scss, .less, .html, .vue, .json, .md, .yaml, .yml", Command: "prettier --stdin-filepath {{file}}"}},
	{"Biome", editorFormatter{Files: ".js, .jsx, .ts, .tsx, .mjs, .cjs, .json, .css", Command: "biome format --stdin-file-path={{file}}"}},
	{"Ruff", editorFormatter{Files: ".py, .pyi", Command: "ruff format --stdin-filename {{file}} -"}},
	{"Black", editorFormatter{Files: ".py, .pyi", Command: "black --quiet --stdin-filename {{file}} -"}},
	{"gofmt", editorFormatter{Files: ".go", Command: "gofmt"}},
	{"goimports", editorFormatter{Files: ".go", Command: "goimports -srcdir {{file}}"}},
	{"rustfmt", editorFormatter{Files: ".rs", Command: "rustfmt --edition 2021"}},
	{"clang-format", editorFormatter{Files: ".c, .h, .cc, .cpp, .hpp, .m, .mm, .proto", Command: "clang-format --assume-filename={{file}}"}},
	{"shfmt", editorFormatter{Files: ".sh, .bash", Command: "shfmt --filename {{file}}"}},
	{"StyLua", editorFormatter{Files: ".lua", Command: "stylua --stdin-filepath {{file}} -"}},
	{"Taplo", editorFormatter{Files: ".toml", Command: "taplo format --stdin-filepath {{file}} -"}},
}

// formatterProgramName is what a command is called in a menu.
func formatterProgramName(command string) string {
	arguments, err := parseCodeFormatterCommand(command, "")
	if err != nil {
		return command
	}
	name := path.Base(strings.ReplaceAll(arguments[0], `\`, "/"))
	for _, suffix := range []string{".exe", ".cmd", ".bat"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}

// codeFormatterChoice is one way a document can be formatted.
type codeFormatterChoice struct {
	name string
	// run is set for a command, and server for a language server. Neither is
	// when the rule names a server and none can.
	run    func(filePath, root, input string) (string, error)
	server *languageServerFormattingTarget
	off    bool
	onSave string
	// rule says the user asked for it with a rule, so a failure is told.
	rule bool
}

func (c codeFormatterChoice) able() bool { return c.run != nil || c.server != nil }

// codeFormatterChoices are the ways to format a document, the one used first.
func (a *app) codeFormatterChoices(document *codeDocument, selection bool) []codeFormatterChoice {
	if document == nil {
		return nil
	}
	var choices []codeFormatterChoice
	server, serves := a.languageServerFormattingTarget(document, selection)
	asked := false
	for _, rule := range a.settings.EditorFormatters {
		if rule.Files == "" || !(editorSnippet{Files: rule.Files}).matches(document.path) || !a.formatterProjectHas(document, rule.Requires) {
			continue
		}
		choice := codeFormatterChoice{onSave: rule.OnSave, rule: true}
		switch rule.Use {
		case editorFormatterOff:
			choice.off = true
		case editorFormatterServer:
			choice.name = tr("Language server")
			if serves {
				choice.name, choice.server = server.name, &server
			}
			asked = true
		default:
			choice.name = formatterProgramName(rule.Command)
			choice.run = a.formatterRuleRunner(rule)
		}
		choices = append(choices, choice)
	}
	if external, ok := a.externalCodeFormatter(document); ok {
		choices = append(choices, codeFormatterChoice{
			name: external.name,
			run: func(filePath, root, input string) (string, error) {
				return external.run(external.command, filePath, root, input)
			},
		})
	}
	if serves && !asked {
		choices = append(choices, codeFormatterChoice{name: server.name, server: &server})
	}
	return choices
}

// codeFormatsOnSave reports whether saving a document formats it.
func (a *app) codeFormatsOnSave(document *codeDocument) bool {
	choices := a.codeFormatterChoices(document, false)
	if len(choices) == 0 || choices[0].onSave == editorFormatterOnSaveDefault {
		return a.settings.EditorFormatOnSave
	}
	return choices[0].onSave == editorFormatterOnSaveAlways
}

// formatterProjectHas reports whether the folder of a document, or one above it
// in the workspace, has a file of one of names. No names is always.
func (a *app) formatterProjectHas(document *codeDocument, names string) bool {
	wanted := editorSnippetFiles(names)
	if len(wanted) == 0 {
		return true
	}
	if isScratchCodePath(document.path) || a.absoluteCodePath(document.path) {
		return false
	}
	remote := a.location.IsRemote()
	for dir := path.Dir(filepath.ToSlash(document.path)); ; dir = path.Dir(dir) {
		for _, name := range wanted {
			at := path.Join(dir, name)
			if remote {
				if slices.Contains(a.code.files, at) {
					return true
				}
			} else if info, err := os.Stat(filepath.Join(a.snapshot.Root, filepath.FromSlash(at))); err == nil && !info.IsDir() {
				return true
			}
		}
		if dir == "." || dir == "/" {
			return false
		}
	}
}

func (a *app) formatterRuleRunner(rule editorFormatter) func(filePath, root, input string) (string, error) {
	if a.location.IsRemote() {
		return a.remoteFormatterRuleRunner(rule)
	}
	return func(filePath, root, input string) (string, error) {
		return runEditorFormatter(rule, filePath, root, input)
	}
}

// runEditorFormatter is a seam for tests, as runCodeFormatter.
var runEditorFormatter = func(rule editorFormatter, filePath, root, input string) (string, error) {
	return runCodeFormatterProgram(rule.Command, filePath, root, input, codeFormatterTimeout, !rule.GlobalOnly)
}

// formatterFolders are where a project keeps the programs it installs for
// itself, in the folder of the project.
func formatterFolders(windows bool) []string {
	scripts := "bin"
	if windows {
		scripts = "Scripts"
	}
	return []string{"node_modules/.bin", ".venv/" + scripts, "venv/" + scripts, "vendor/bin"}
}

// projectFormatterProgram finds the copy of program the project of a file has,
// in the file's folder or the ones above it up to root. A program written as a
// relative path is that file of the workspace.
func projectFormatterProgram(program, filePath, root string, windows bool) (string, bool) {
	suffixes := []string{""}
	if windows {
		// The file without a suffix is a script Windows cannot run.
		suffixes = []string{".exe", ".cmd", ".bat"}
		if slices.Contains(suffixes, strings.ToLower(filepath.Ext(program))) {
			suffixes = []string{""}
		}
	}
	usable := func(name string) (string, bool) {
		for _, suffix := range suffixes {
			if info, err := os.Stat(name + suffix); err == nil && !info.IsDir() {
				return name + suffix, true
			}
		}
		return "", false
	}
	if strings.ContainsAny(program, `/\`) {
		if filepath.IsAbs(program) || root == "" {
			return "", false
		}
		return usable(filepath.Join(root, filepath.FromSlash(program)))
	}
	within, err := filepath.Rel(root, filePath)
	if err != nil || root == "" || !filepath.IsLocal(within) {
		return "", false
	}
	for dir := filepath.Dir(within); ; dir = filepath.Dir(dir) {
		for _, folder := range formatterFolders(windows) {
			if found, ok := usable(filepath.Join(root, dir, filepath.FromSlash(folder), program)); ok {
				return found, true
			}
		}
		if dir == "." {
			return "", false
		}
	}
}

// localFormatterCommand is the process that runs arguments for a file of this
// computer, or of a WSL distribution opened from it.
func localFormatterCommand(ctx context.Context, arguments, linuxArguments []string, filePath, root string, project bool) (*exec.Cmd, error) {
	if linuxArguments != nil {
		if project {
			if found, ok := projectFormatterProgram(linuxArguments[0], filePath, root, false); ok {
				if distro, program, ok := repository.WSLLocation(found); ok {
					if _, dir, ok := repository.WSLLocation(root); ok {
						return wslLinuxCommand(ctx, distro, dir, program, linuxArguments[1:]), nil
					}
				}
			}
		}
		if command, ok := wslToolCommand(ctx, root, linuxArguments[0], linuxArguments[1:]); ok {
			return command, nil
		}
	}
	program := ""
	if project {
		program, _ = projectFormatterProgram(arguments[0], filePath, root, runtime.GOOS == "windows")
	}
	if program == "" {
		found, err := languageServerLookPath(arguments[0])
		if err != nil {
			return nil, err
		}
		program = found
	}
	command := exec.CommandContext(ctx, program, arguments[1:]...)
	repository.ConfigureBackgroundCommand(command)
	command.Dir = root
	command.Env = languageServerCommandEnvironment(command.Environ(), program, nil)
	return command, nil
}

// remoteFormatterScript runs a program of the file's project, or else of the
// host's PATH: $0 is the program, then come the file's folder, the root, and
// "1" to look in the project.
const remoteFormatterScript = `program=$0; dir=$1; root=$2; project=$3; shift 3
case $program in
*/*) ;;
*)
	while [ "$project" = 1 ]; do
		for folder in node_modules/.bin .venv/bin venv/bin vendor/bin; do
			found=$dir/$folder/$program
			[ -f "$found" ] && [ -x "$found" ] && exec "$found" "$@"
		done
		[ "$dir" = "$root" ] && break
		case $dir in "$root"/*) dir=${dir%/*} ;; *) break ;; esac
	done
esac
exec "$program" "$@"`

func (a *app) remoteFormatterRuleRunner(rule editorFormatter) func(filePath, root, input string) (string, error) {
	host := a.remoteLanguageHostReady()
	client, clientErr := a.remoteWorkspaceClient()
	return func(filePath, root, input string) (string, error) {
		if clientErr != nil {
			return "", clientErr
		}
		filePath = filepath.ToSlash(filePath)
		words, err := parseCodeFormatterCommand(rule.Command, filePath)
		if err != nil {
			return "", err
		}
		var environment []string
		if host != nil {
			environment = host.tools.environment
		}
		project := "1"
		if rule.GlobalOnly {
			project = "0"
		}
		arguments := append(slices.Clone(environment), "sh", "-c", remoteFormatterScript, words[0], path.Dir(filePath), root, project)
		return runRemoteCodeFormatter(func(ctx context.Context, options sshworkspace.ExecOptions) error {
			options.Dir = root
			_, err := client.RunStreaming(ctx, options, "env", append(arguments, words[1:]...)...)
			return err
		}, input)
	}
}
