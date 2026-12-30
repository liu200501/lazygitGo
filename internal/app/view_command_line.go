package app

import (
	"cmp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// The command line dialog tells what the lazygitgo command can do, by what one
// wants done: a sentence, and the line to type, which a click copies. It shows as one
// document in the block editor.

// commandLineEntry is one thing to do. command names one of terminalCommands or
// windowCommands, whose options are shown with it; it is empty for the others.
type commandLineEntry struct {
	does, command, args string
}

func (e commandLineEntry) line() string {
	return strings.Join(strings.Fields("lazygitgo "+e.command+" "+e.args), " ")
}

// options are those the command takes beside the ones in the line shown.
func (e commandLineEntry) options() []string {
	var options []string
	for _, command := range slices.Concat(terminalCommands, windowCommands) {
		if command.name != e.command {
			continue
		}
		for _, option := range slices.Concat(command.values, command.flags) {
			if !slices.Contains(strings.Fields(e.args), "--"+option) {
				options = append(options, "--"+option)
			}
		}
	}
	return options
}

type commandLineGroup struct {
	title, note string
	icon        *ui.SVG
	entries     []commandLineEntry
}

func commandLineGroups() []commandLineGroup {
	open := []commandLineEntry{
		{"Open the current folder", "", "."},
		{"Open a repository or folder by its path", "", "~/work/project"},
		{"Open a folder on an SSH host", "", "ssh://user@host/path"},
		{"Open a folder in a Docker container", "", "docker://container/path"},
		{"Open a folder in a Podman container", "", "podman://container/path"},
	}
	if runtime.GOOS == "windows" {
		open = append(open, commandLineEntry{"Open a folder in WSL", "", "wsl://Ubuntu/home/me/project"})
	}
	open = append(open, commandLineEntry{"List the commands in the terminal", "", "--help"})
	return []commandLineGroup{
		{"Open folders", "If the app is already running, the path opens in a new tab.", folderOpenIcon, open},
		{"Coding agents", "A target is an agent's name, the ID of its terminal, or its kind, such as claude, while only one of that kind runs.", sparkIcon, []commandLineEntry{
			{"List the agents and what each is doing", "agent list", ""},
			{"Start an agent in a terminal and wait until it is ready", "agent start", "reviewer --kind claude --pane <pane_id>"},
			{"Send an agent a prompt and wait for it to finish", "agent prompt", `claude "Review the last commit" --wait`},
			{"Wait until an agent is idle, done or needs you", "agent wait", "claude --timeout 600000"},
			{"Read what an agent's terminal shows", "agent read", "claude --lines 60"},
			{"Press keys in an agent, to answer a question for example", "agent send-keys", "claude enter"},
			{"Show the details of an agent", "agent get", "claude"},
			{"Give an agent a name to call it by", "agent rename", "claude reviewer"},
			{"Bring an agent's terminal to the front", "agent focus", "claude"},
		}},
		{"Use terminals", "Terminal IDs are in the list of terminals. Inside a terminal, LAZYGITGO_PANE_ID holds its own.", terminalIcon, []commandLineEntry{
			{"List the background terminals", "pane list", ""},
			{"Show which terminal you are in", "pane current", ""},
			{"Show the details of a terminal", "pane get", "<pane_id>"},
			{"Read the text of a terminal", "pane read", "<pane_id> --lines 60"},
			{"Run a command in a terminal", "pane run", "<pane_id> npm test"},
			{"Type text into a terminal without Enter", "pane send-text", `<pane_id> "some text"`},
			{"Press keys in a terminal", "pane send-keys", "<pane_id> ctrl+c"},
			{"Wait until a terminal shows some text", "pane wait-output", `<pane_id> --match "Done"`},
		}},
		{"Arrange splits", "These need the app to be open. Most act on the terminal you are in when you leave out its ID.", splitIcon, []commandLineEntry{
			{"Split a terminal to the right or below", "pane split", "--direction right"},
			{"Show how the splits of a tab are laid out", "pane layout", ""},
			{"Go to the split beside", "pane focus", "--direction left"},
			{"Make a split larger or smaller", "pane resize", "--direction right --amount 10"},
			{"Swap two splits", "pane swap", "--direction left"},
			{"Move a split to another tab or a new one", "pane move", "<pane_id> --new-tab"},
			{"Let a split fill its tab, or put it back", "pane zoom", "--toggle"},
			{"Name a split", "pane rename", `<pane_id> "server"`},
			{"Close a split and end what runs in it", "pane close", "<pane_id>"},
		}},
		{"Terminal tabs", "These need the app to be open. Tab IDs are in the list of tabs.", layersIcon, []commandLineEntry{
			{"List the terminal tabs", "tab list", ""},
			{"Open a terminal tab in a folder", "tab create", "--cwd ~/work/project --label build"},
			{"Show the details of a tab", "tab get", "<tab_id>"},
			{"Bring a tab to the front", "tab focus", "<tab_id>"},
			{"Name a tab", "tab rename", `<tab_id> "build"`},
			{"Close a tab and end what runs in it", "tab close", "<tab_id>"},
		}},
		{"Terminal workspaces", "These need the app to be open. Workspace IDs are in the list of workspaces.", workspaceIcon, []commandLineEntry{
			{"List the workspaces and repositories with terminals", "workspace list", ""},
			{"Make a workspace with one terminal", "workspace create", "--cwd ~/work/project --label project"},
			{"Show the details of a workspace", "workspace get", "<workspace_id>"},
			{"Bring a workspace to the front", "workspace focus", "<workspace_id>"},
			{"Name a workspace", "workspace rename", `<workspace_id> "project"`},
			{"Remove a workspace and end its terminals", "workspace close", "<workspace_id>"},
		}},
		{"Connect agents", "A hook in an agent's settings lets it go on with the same conversation after a restart.", plugIcon, []commandLineEntry{
			{"See which agents are connected", "integration status", ""},
			{"Connect an agent through its settings", "integration install", "claude"},
			{"Teach agents to use these commands", "integration install", "guide"},
			{"Disconnect an agent", "integration uninstall", "claude"},
		}},
		{"Notify and manage", "Ending the background process also ends every terminal it keeps.", commandIcon, []commandLineEntry{
			{"Show a notification from a script", "notification show", `"Build finished" --body "All tests passed"`},
			{"See the background process and its terminals", "", "status server"},
			{"The same as JSON, for scripts", "", "status server --json"},
			{"End all background terminals and their process", "", "server stop"},
		}},
	}
}

// matchingCommandLines keeps what has every word looked for, in the sentence as
// it is shown or in English, the line or the options.
func matchingCommandLines(group commandLineGroup, filter string) []commandLineEntry {
	words := strings.Fields(strings.ToLower(filter))
	var kept []commandLineEntry
	for _, entry := range group.entries {
		text := strings.ToLower(strings.Join(append(entry.options(), tr(entry.does), entry.does, entry.line(), tr(group.title)), " "))
		if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) }) {
			kept = append(kept, entry)
		}
	}
	return kept
}

// commandLineState is the open dialog: the group shown, and what is looked for
// in all of them.
type commandLineState struct {
	open   bool
	group  int
	filter string
	// doc is the document shown.
	doc *mdeditor.Document
	// checked says that here was read when the dialog opened: whether the
	// command of macOS starts this app.
	checked, here bool
}

func (a *app) openCommandLine() {
	a.commandLine = commandLineState{open: true}
	if cliCommandSupported() && a.installTerminalCommand != nil {
		a.commandLine.here, a.commandLine.checked = cliCommandPointsHere(), true
	}
}

func (a *app) closeCommandLine() { a.commandLine.open = false }

func (a *app) commandLineModal() {
	modalOverlay(func() bool { return a.commandLine.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("command-line/close", "Escape", tr("Close a dialog or cancel the current step")), a.closeCommandLine)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Command line")).Style(s.Width(920), s.Height(660),
				s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(4))
			panel.OnPressOutside(handler(a.closeCommandLine))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.Icon(terminalIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(tr("Command line")).Style(s.FontSize(19), s.FontWeight(s.Bold))
						ui.Text(tr("Everything the lazygitgo command can do. Click a line to copy it.")).
							Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					if cliCommandSupported() && a.installTerminalCommand != nil {
						a.terminalInstallButton()
					}
					iconButton("Close the command line dialog", "Escape", closeIcon, nil, a.closeCommandLine)
				})
				input := searchField(bind(&a.commandLine.filter)).Placeholder(tr("Search all commands"))
				recordedField(input.Element).Label(tr("Search all commands")).Style(s.Width(s.Fill), s.NoShrink(true))
				input.AutoFocus(ui.FocusOptions{Silent: true})
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(16)).Children(func() {
					a.commandLineNavigation()
					ui.DynamicOn(live(func() commandLineState {
						return commandLineState{group: a.commandLine.group, filter: strings.TrimSpace(a.commandLine.filter)}
					}), a.commandLineList)
				})
			})
		})
	})
}

func (a *app) commandLineNavigation() {
	ui.ScrollView().Style(s.Width(200), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			for i, group := range commandLineGroups() {
				chosen := live(func() bool { return a.commandLine.group == i && strings.TrimSpace(a.commandLine.filter) == "" })
				button := navButtonBase().Label(tr(group.title)).Style(s.Width(s.Fill), s.Padding(7, 9), s.Gap(8), s.Align(s.Center),
					s.Justify(s.Start), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius)) }),
					restyled(func(*ui.Theme) s.Attr {
						if chosen() {
							return s.Of(s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Text))
						}
						return s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover)))
					}))
				button.OnClick(handler(func() { a.commandLine.group, a.commandLine.filter = i, "" }))
				button.Children(func() {
					ui.Icon(group.icon).Style(s.FontSize(14), s.NoShrink(true))
					ui.Text(tr(group.title)).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
					ui.Text(strconv.Itoa(len(group.entries))).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				})
			}
		})
	})
}

func (a *app) commandLineList(state commandLineState) {
	groups := commandLineGroups()
	if state.filter == "" {
		groups = groups[state.group : state.group+1]
	} else {
		kept := groups[:0]
		for _, group := range groups {
			if group.entries = matchingCommandLines(group, state.filter); len(group.entries) > 0 {
				kept = append(kept, group)
			}
		}
		groups = kept
	}
	if len(groups) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(searchIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
			ui.Text(trf("No command matches %s", state.filter)).Style(s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true),
			themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
			a.commandLineDocument(groups)
		})
	})
}

// commandLineMarkdown is the document of groups: for each its title, its note and one
// block of code, in which a comment above each line tells what it does.
func commandLineMarkdown(groups []commandLineGroup) string {
	var b strings.Builder
	for _, group := range groups {
		b.WriteString("### " + tr(group.title) + "\n\n" + tr(group.note) + "\n\n```sh\n")
		for i, entry := range group.entries {
			if i > 0 {
				b.WriteString("\n")
			}
			b.WriteString("# " + tr(entry.does) + "\n")
			if options := entry.options(); len(options) > 0 {
				b.WriteString("# " + trf("Also takes %s", strings.Join(options, "  ")) + "\n")
			}
			b.WriteString(entry.line() + "\n")
		}
		b.WriteString("```\n\n")
	}
	return b.String()
}

// commandLineAt is the command on the line of doc the caret is in, empty where there
// is none or some text is selected.
func commandLineAt(doc *mdeditor.Document) string {
	anchor, caret := doc.Selection()
	if anchor != caret {
		return ""
	}
	text := doc.Text()
	if !text.ParagraphStyleAt(caret).CodeBlock {
		return ""
	}
	start, end := text.ParagraphRange(caret)
	line := strings.TrimSpace(text.Slice(start, end).String())
	if !strings.HasPrefix(line, "lazygitgo ") {
		return ""
	}
	return line
}

// commandLineDocument shows groups in the block editor, read-only. A click on a command
// copies it, and dragging selects text as elsewhere.
func (a *app) commandLineDocument(groups []commandLineGroup) {
	doc := mdeditor.NewDocument(commandLineMarkdown(groups))
	// The caret starts outside the code, whose controls show where it is.
	doc.SetSelection(0, 0)
	a.commandLine.doc = doc
	look := hostedTextTheme()
	look.CodeFont = cmp.Or(selectedBufferFont(a.settings.BufferFont, 0, 0).Family, "monospace")
	shown := mdeditor.Editor(doc, safeMarkdownOptions(mdeditor.Options{
		Preset:     mdeditor.Simple,
		Toolbar:    &mdeditor.ToolbarOptions{},
		ReadOnly:   true,
		Embedded:   true,
		NoFind:     true,
		Label:      tr("Commands"),
		Theme:      &mdeditor.Theme{RichText: look},
		FontSize:   ui.Untrack(ui.Current().Theme).FontSize,
		LineHeight: commitTextLineHeight,
		Messages:   markdownEditorMessages(),
	}))
	shown.Root.Style(s.Grow(0), s.NoShrink(true), s.Height(s.Auto))
	shown.Element.Style(s.Grow(0), s.NoShrink(true))
	services := currentServices()
	shown.Text().Style(s.MinHeight(0)).OnClick(handler(func() {
		if line := commandLineAt(doc); line != "" {
			a.notifyCopied(services, "Command", line)
		}
	}))
}
