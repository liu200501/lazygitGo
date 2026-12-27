package agents

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"gopkg.in/yaml.v3"
)

// Most agents do not say in any file which conversation a process of theirs is
// at. A small hook or plugin in the agent notes it: a file named by the terminal
// and the agent, in a folder that only the app's terminals name. Which agents
// take one, where and in which form is as in herdr
// (https://github.com/herdrdev/herdr, src/integration, Apache License 2.0); the
// hooks themselves are ours. None is put into an agent unless the user asks.

// ReportsVariable names the folder of the notes to what runs in a terminal.
const ReportsVariable = "LAZYGITGO_AGENT_REPORTS"

// sessionHook is in the name of everything that is put into an agent.
const sessionHook = "lazygitgo-session"

//go:embed reporting
var reportingFiles embed.FS

// hookForm is how an agent's settings name a hook.
type hookForm int

const (
	hookGrouped  hookForm = iota // hooks.EVENT[].hooks[]
	hookDirect                   // hooks.EVENT[], with a command for each shell
	hookPlain                    // hooks.EVENT[].command
	hookTop                      // EVENT[]
	hookNamed                    // NAME.EVENT[]
	hookTOML                     // [[hooks]]
	pluginFile                   // no settings: a file in a folder
	pluginListed                 // a folder, and the settings list it
)

// reporter is an agent that can have the hook.
type reporter struct {
	kind   string
	home   func() string
	form   hookForm
	config string
	// folder of the script or plugin below home, and events that run it.
	folder string
	events []string
	// tells are the events that say what the agent is doing.
	tells []hookEvent
	// timeout is in what the agent counts, and extra goes with the hook.
	timeout int
	matcher string
	quiet   bool
}

// hookEvent runs the hook with a state. matcher narrows it to some tools.
type hookEvent struct{ name, matcher, state string }

// The states as the hooks note them.
const (
	saysWorking = "working"
	saysBlocked = "blocked"
	saysIdle    = "idle"
)

// kimiAsks is the tool by which Kimi asks the user something.
const kimiAsks = "^AskUserQuestion$"

func below(variable string, parts ...string) func() string {
	return func() string { return expandTilde(homeFolder(variable, parts...)) }
}

func expandTilde(path string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

func configFolder(name string) func() string {
	return func() string {
		dir := homeFolder("XDG_CONFIG_HOME", ".config")
		if name == "devin" && runtime.GOOS == "windows" && os.Getenv("XDG_CONFIG_HOME") == "" && os.Getenv("APPDATA") != "" {
			dir = os.Getenv("APPDATA")
		}
		if dir == "" {
			return ""
		}
		return filepath.Join(expandTilde(dir), name)
	}
}

func hermesFolder() string {
	if os.Getenv("HERMES_HOME") == "" && runtime.GOOS == "windows" {
		if home, profile := os.Getenv("HOME"), os.Getenv("USERPROFILE"); home != "" && home != profile {
			return filepath.Join(home, ".hermes")
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "hermes")
		}
	}
	return expandTilde(homeFolder("HERMES_HOME", ".hermes"))
}

var sessionStart = []string{"SessionStart"}

var reporters = []reporter{
	{kind: "opencode", home: func() string {
		if dir := os.Getenv("OPENCODE_CONFIG_DIR"); dir != "" {
			return dir
		}
		return configFolder("opencode")()
	}, form: pluginFile, folder: "plugins"},
	{kind: "pi", home: below("PI_CODING_AGENT_DIR", ".pi", "agent"), form: pluginFile, folder: "extensions"},
	{kind: "omp", home: func() string {
		if os.Getenv("PI_CODING_AGENT_DIR") != "" || os.Getenv("PI_CONFIG_DIR") == "" {
			return below("PI_CODING_AGENT_DIR", ".omp", "agent")()
		}
		return below("", os.Getenv("PI_CONFIG_DIR"), "agent")()
	}, form: pluginFile, folder: "extensions"},
	{kind: "kilo", home: configFolder("kilo"), form: pluginFile, folder: "plugin"},
	{kind: "hermes", home: hermesFolder, form: pluginListed, config: "config.yaml", folder: "plugins/" + sessionHook},
	{kind: "copilot", home: below("COPILOT_HOME", ".copilot"), form: hookDirect, config: "settings.json", folder: "hooks", events: sessionStart, timeout: 10},
	{kind: "cursor", home: below("CURSOR_CONFIG_DIR", ".cursor"), form: hookPlain, config: "hooks.json", events: []string{"sessionStart"}},
	{kind: "devin", home: configFolder("devin"), config: "config.json", events: []string{"SessionStart", "UserPromptSubmit", "Stop"}, timeout: 10},
	{kind: "droid", home: below("", ".factory"), config: "settings.json", folder: "hooks", events: sessionStart, timeout: 10},
	{kind: "kimi", home: below("KIMI_CODE_HOME", ".kimi-code"), form: hookTOML, config: "config.toml", folder: "hooks", events: sessionStart, timeout: 10,
		tells: []hookEvent{{"UserPromptSubmit", "", saysWorking}, {"PreToolUse", kimiAsks, saysBlocked}, {"PostToolUse", kimiAsks, saysWorking},
			{"PostToolUseFailure", kimiAsks, saysWorking}, {"PermissionRequest", "", saysBlocked}, {"PermissionResult", "", saysWorking},
			{"Stop", "", saysIdle}, {"Interrupt", "", saysIdle}}},
	{kind: "qwen", home: below("QWEN_HOME", ".qwen"), config: "settings.json", folder: "hooks", events: sessionStart, timeout: 10000, matcher: "*"},
	{kind: "qodercli", home: below("QODER_CONFIG_DIR", ".qoder"), config: "settings.json", folder: "hooks", events: sessionStart, timeout: 10, matcher: "*"},
	{kind: "mastracode", home: below("", ".mastracode"), form: hookTop, config: "hooks.json", folder: "hooks", events: sessionStart, timeout: 10000,
		tells: []hookEvent{{"UserPromptSubmit", "", saysWorking}, {"AgentStart", "", saysWorking}, {"PermissionRequest", "", saysBlocked},
			{"PermissionResult", "", saysWorking}, {"Interrupt", "", saysIdle}, {"AgentEnd", "", saysIdle}, {"Stop", "", saysIdle}}},
	{kind: "agy", home: below("ANTIGRAVITY_CLI_CONFIG_DIR", ".gemini", "config"), form: hookNamed, config: "hooks.json", folder: "hooks", events: []string{"PreInvocation"}, timeout: 10},
	{kind: "letta", home: below("", ".letta"), config: "settings.json", folder: "hooks", events: sessionStart, timeout: 10000, quiet: true},
}

// ReporterState says how far an agent has the hook.
type ReporterState string

const (
	ReporterAbsent   ReporterState = "not_installed"
	ReporterPresent  ReporterState = "installed"
	ReporterOutdated ReporterState = "outdated"
	// ReporterNoAgent is for an agent that this computer does not have.
	ReporterNoAgent ReporterState = "agent_not_found"
)

// Reporter is an agent that can have the hook, and whether it does.
type Reporter struct {
	Kind
	State ReporterState
	// Path is where the hook is, or would be.
	Path string
}

// Reporters looks at every agent that can have the hook.
func Reporters() []Reporter {
	all := make([]Reporter, 0, len(reporters))
	for _, r := range reporters {
		all = append(all, Reporter{Kind: KindOf(r.kind), State: r.state(), Path: r.script()})
	}
	return all
}

// KindOf is a known agent by its ID.
func KindOf(id string) Kind {
	for _, kind := range kinds {
		if kind.ID == id {
			return kind.Kind
		}
	}
	return Kind{}
}

func reporterOf(kind string) (reporter, error) {
	at := slices.IndexFunc(reporters, func(r reporter) bool { return r.kind == kind })
	if at < 0 {
		return reporter{}, fmt.Errorf("%s has no use for it", kind)
	}
	return reporters[at], nil
}

// script is the hook's own file.
func (r reporter) script() string {
	name := sessionHook + ".sh"
	switch {
	case r.kind == "hermes":
		name = "__init__.py"
	case r.kind == "pi" || r.kind == "omp":
		name = sessionHook + ".ts"
	case r.form == pluginFile:
		name = sessionHook + ".js"
	case runtime.GOOS == "windows":
		name = sessionHook + ".ps1"
	}
	home := r.home()
	if home == "" {
		return ""
	}
	return filepath.Join(home, filepath.FromSlash(r.folder), name)
}

func (r reporter) source() []byte {
	name := map[string]string{"hermes": "hermes.py", "pi": "pi.ts", "omp": "pi.ts", "opencode": "opencode.js", "kilo": "opencode.js"}[r.kind]
	if name == "" {
		if name = "session.sh"; runtime.GOOS == "windows" {
			name = "session.ps1"
		}
	}
	data, _ := reportingFiles.ReadFile("reporting/" + name)
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(data, []byte("@AGENT@"), []byte(r.kind))
}

// hooks are all events that run the hook.
func (r reporter) hooks() []hookEvent {
	var all []hookEvent
	for _, event := range r.events {
		all = append(all, hookEvent{name: event})
	}
	return append(all, r.tells...)
}

// commands are the lines that may run the hook.
func (r reporter) commands() []string {
	var all []string
	for _, event := range r.hooks() {
		if command := r.command(event.state); !slices.Contains(all, command) {
			all = append(all, command)
		}
	}
	return all
}

// command runs the hook from the agent's settings, to note a state too unless it
// is "".
func (r reporter) command(state string) string {
	script, words := r.script(), r.kind
	if state != "" {
		words += " " + state
	}
	if runtime.GOOS != "windows" {
		return "sh '" + strings.ReplaceAll(script, "'", `'\''`) + "' " + words
	}
	if r.form != hookTop && r.form != hookNamed {
		return `powershell -NoProfile -ExecutionPolicy Bypass -File "` + script + `" ` + words
	}
	// These hand the command to a shell that would spoil the quotes.
	var wide []byte
	for _, unit := range utf16.Encode([]rune("& '" + strings.ReplaceAll(script, "'", "''") + "' " + words)) {
		wide = binary.LittleEndian.AppendUint16(wide, unit)
	}
	return "powershell -NoProfile -ExecutionPolicy Bypass -EncodedCommand " + base64.StdEncoding.EncodeToString(wide)
}

func hasProgram(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (r reporter) state() ReporterState {
	home := r.home()
	if info, err := os.Stat(home); home == "" || err != nil || !info.IsDir() {
		return ReporterNoAgent
	}
	if r.form == hookNamed && filepath.Base(home) == "config" {
		// Gemini CLI has the same folder; Antigravity's own is beside it.
		if _, err := os.Stat(filepath.Join(filepath.Dir(home), "antigravity-cli")); err != nil && !hasProgram("agy") {
			return ReporterNoAgent
		}
	}
	data, err := os.ReadFile(r.script())
	if err != nil {
		return ReporterAbsent
	}
	if r.config != "" {
		config, _ := os.ReadFile(filepath.Join(home, r.config))
		if !r.listed(config) {
			return ReporterAbsent
		}
		if with, err := r.configure(config, true); err == nil && !bytes.Equal(config, with) {
			return ReporterOutdated
		}
	}
	if !bytes.Equal(data, r.source()) {
		return ReporterOutdated
	}
	return ReporterPresent
}

// listed says the settings name the hook.
func (r reporter) listed(config []byte) bool {
	if bytes.Contains(config, []byte(sessionHook)) {
		return true
	}
	return slices.ContainsFunc(r.commands(), func(command string) bool {
		_, encoded, ok := strings.Cut(command, "-EncodedCommand ")
		return ok && bytes.Contains(config, []byte(encoded))
	})
}

// InstallReporter puts the hook into an agent. The agent's settings keep what
// they have; ones that cannot be read are left alone, and that is an error.
func InstallReporter(kind string) error {
	r, err := reporterOf(kind)
	if err != nil {
		return err
	}
	if r.state() == ReporterNoAgent {
		return fmt.Errorf("%s is not set up on this computer: there is no %s", KindOf(kind).Name, r.home())
	}
	if kind == "omp" || kind == "pi" {
		pi, _ := reporterOf("pi")
		omp, _ := reporterOf("omp")
		if filepath.Clean(pi.home()) == filepath.Clean(omp.home()) {
			return errors.New("Pi and Oh My Pi use the same folder, so a hook for one would speak for both")
		}
	}
	var config string
	var after []byte
	if r.config != "" {
		config = filepath.Join(r.home(), r.config)
		before, err := os.ReadFile(config)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if after, err = r.configure(before, true); err != nil {
			return fmt.Errorf("%s was left as it is: %w", config, err)
		}
		if bytes.Equal(before, after) {
			config = ""
		}
	}
	if err := os.MkdirAll(filepath.Dir(r.script()), 0o755); err != nil {
		return err
	}
	if r.form == pluginListed {
		manifest, _ := reportingFiles.ReadFile("reporting/hermes.yaml")
		if err := replaceFile(filepath.Join(filepath.Dir(r.script()), "plugin.yaml"), manifest); err != nil {
			return err
		}
	}
	if err := replaceFile(r.script(), r.source()); err != nil {
		return err
	}
	if config == "" {
		return nil
	}
	return replaceFile(config, after)
}

// UninstallReporter takes the hook out again.
func UninstallReporter(kind string) error {
	r, err := reporterOf(kind)
	if err != nil {
		return err
	}
	if r.config != "" {
		config := filepath.Join(r.home(), r.config)
		before, err := os.ReadFile(config)
		if err == nil {
			after, err := r.configure(before, false)
			if err != nil {
				return fmt.Errorf("%s was left as it is: %w", config, err)
			}
			if !bytes.Equal(before, after) {
				if err := replaceFile(config, after); err != nil {
					return err
				}
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	files := []string{r.script()}
	if r.form == pluginListed {
		files = append(files, filepath.Join(filepath.Dir(r.script()), "plugin.yaml"))
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if r.form == pluginListed {
		_ = os.RemoveAll(filepath.Join(filepath.Dir(r.script()), "__pycache__"))
		_ = os.Remove(filepath.Dir(r.script()))
	}
	return nil
}

// replaceFile writes a file in one go. Where it is a link, what it points to is
// written.
func replaceFile(file string, data []byte) error {
	mode := os.FileMode(0o644)
	if real, err := filepath.EvalSymlinks(file); err == nil {
		file = real
		if info, err := os.Stat(file); err == nil {
			mode = info.Mode().Perm()
		}
	}
	made, err := os.CreateTemp(filepath.Dir(file), "."+sessionHook+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(made.Name())
	_, err = made.Write(data)
	err = errors.Join(err, made.Chmod(mode), made.Close())
	if err != nil {
		return err
	}
	return os.Rename(made.Name(), file)
}

// configure gives an agent's settings with the hook, or without.
func (r reporter) configure(config []byte, with bool) ([]byte, error) {
	switch r.form {
	case hookTOML:
		return r.configureTOML(config, with), nil
	case pluginListed:
		return configureHermes(config, with)
	}
	root, err := readObject(config)
	if err != nil {
		return nil, fmt.Errorf("it has comments or a mistake: %w", err)
	}
	if !with && !r.listed(config) {
		return config, nil
	}
	hooks := root
	name := "hooks"
	if r.form == hookNamed {
		name = sessionHook
	}
	if r.form != hookTop {
		value := root.get(name)
		if value == nil {
			if !with {
				return config, nil
			}
			value = &jsonObject{}
		}
		var ok bool
		if hooks, ok = value.(*jsonObject); !ok {
			return nil, fmt.Errorf("%q is not an object", name)
		}
	}
	if r.form == hookNamed && !with {
		root.drop(name)
		return writeObject(root)
	}
	changed := false
	for _, hook := range r.hooks() {
		event := hook.name
		var entries []any
		if value := hooks.get(event); value != nil {
			var ok bool
			if entries, ok = value.([]any); !ok {
				return nil, fmt.Errorf("%q is not a list", event)
			}
		}
		wanted := r.entry(r.command(hook.state))
		kept := []any{}
		there := false
		for _, entry := range entries {
			if !r.ours(entry) {
				kept = append(kept, entry)
				continue
			}
			same, _ := plainJSON(entry)
			if want, _ := plainJSON(wanted); with && !there && bytes.Equal(same, want) {
				kept, there = append(kept, entry), true
				continue
			}
			changed = true
		}
		if with && !there {
			kept, changed = append(kept, wanted), true
		}
		if len(kept) == 0 && len(entries) > 0 {
			hooks.drop(event)
		} else if len(kept) > 0 {
			hooks.set(event, kept)
		}
	}
	if !changed {
		return config, nil
	}
	if r.form == hookPlain && root.get("version") == nil {
		root.set("version", 1)
	}
	if r.form != hookTop {
		if root.set(name, hooks); len(hooks.keys) == 0 {
			root.drop(name)
		}
	}
	return writeObject(root)
}

func (r reporter) entry(command string) *jsonObject {
	switch r.form {
	case hookPlain:
		return object("command", command)
	case hookDirect:
		shell := "bash"
		if runtime.GOOS == "windows" {
			shell = "powershell"
		}
		return object("type", "command", shell, command, "timeoutSec", r.timeout)
	case hookTop, hookNamed:
		return object("type", "command", "command", command, "timeout", r.timeout)
	}
	hook := object("type", "command", "command", command, "timeout", r.timeout)
	if r.quiet {
		hook.set("quiet", true)
	}
	if r.matcher != "" {
		return object("matcher", r.matcher, "hooks", []any{hook})
	}
	return object("hooks", []any{hook})
}

// ours says an entry runs the hook, and nothing else.
func (r reporter) ours(entry any) bool {
	o, ok := entry.(*jsonObject)
	if !ok {
		return false
	}
	if group, ok := o.get("hooks").([]any); ok {
		return len(group) == 1 && r.ours(group[0])
	}
	for _, key := range []string{"command", "bash", "powershell"} {
		if command, ok := o.get(key).(string); ok && (strings.Contains(command, sessionHook) || slices.Contains(r.commands(), command)) {
			return true
		}
	}
	return false
}

const (
	tomlBegin = "# >>> " + sessionHook
	tomlEnd   = "# <<< " + sessionHook
)

func (r reporter) configureTOML(config []byte, with bool) []byte {
	text := string(config)
	block := ""
	for _, hook := range r.hooks() {
		matcher := ""
		if hook.matcher != "" {
			matcher = "matcher = " + strconv.Quote(hook.matcher) + "\n"
		}
		block += fmt.Sprintf("[[hooks]]\nevent = %s\n%scommand = %s\ntimeout = %d\n", strconv.Quote(hook.name), matcher, strconv.Quote(r.command(hook.state)), r.timeout)
	}
	block = tomlBegin + "\n" + block + tomlEnd + "\n"
	from := strings.Index(text, tomlBegin)
	end := strings.Index(text, tomlEnd)
	if from >= 0 && end > from {
		rest := strings.TrimPrefix(strings.TrimPrefix(text[end+len(tomlEnd):], "\r"), "\n")
		if with {
			if text[from:len(text)-len(rest)] == block {
				return config
			}
			return []byte(text[:from] + block + rest)
		}
		before := strings.TrimRight(text[:from], "\r\n")
		if before != "" {
			before += "\n"
		}
		return []byte(before + rest)
	}
	if !with {
		return config
	}
	if text = strings.TrimRight(text, "\r\n"); text != "" {
		text += "\n\n"
	}
	return []byte(text + block)
}

// configureHermes has Hermes's settings list the plugin. Only the lines it takes
// are touched, and the result must read as meant.
func configureHermes(config []byte, with bool) ([]byte, error) {
	enabled := func(data []byte) ([]string, error) {
		var settings struct {
			Plugins struct {
				Enabled []string `yaml:"enabled"`
			} `yaml:"plugins"`
		}
		err := yaml.Unmarshal(data, &settings)
		return settings.Plugins.Enabled, err
	}
	before, err := enabled(config)
	if err != nil {
		return nil, err
	}
	if slices.Contains(before, sessionHook) == with {
		return config, nil
	}
	ending := "\n"
	if bytes.Contains(config, []byte("\r\n")) {
		ending = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(config), "\r\n", "\n"), "\n")
	indentOf := func(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }
	blank := func(line string) bool {
		line = strings.TrimSpace(line)
		return line == "" || line[0] == '#'
	}
	if !with {
		lines = slices.DeleteFunc(lines, func(line string) bool {
			return strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- ")), `"'`) == sessionHook
		})
	} else {
		plugins := slices.IndexFunc(lines, func(line string) bool { return strings.TrimRight(line, " ") == "plugins:" })
		if plugins < 0 {
			for len(lines) > 0 && lines[len(lines)-1] == "" {
				lines = lines[:len(lines)-1]
			}
			lines = append(lines, "plugins:", "  enabled:", "    - "+sessionHook, "")
		} else {
			indent, list := 2, -1
			first := true
			for i := plugins + 1; i < len(lines) && (blank(lines[i]) || indentOf(lines[i]) > 0); i++ {
				if blank(lines[i]) {
					continue
				}
				if first {
					indent, first = indentOf(lines[i]), false
				}
				if name := strings.TrimSpace(lines[i]); indentOf(lines[i]) == indent && (name == "enabled:" || name == "enabled: []") {
					list = i
					break
				}
			}
			pad := strings.Repeat(" ", indent)
			if list < 0 {
				lines = slices.Insert(lines, plugins+1, pad+"enabled:", pad+"  - "+sessionHook)
			} else {
				lines[list] = pad + "enabled:"
				item := pad + "  "
				for _, line := range lines[list+1:] {
					if blank(line) {
						continue
					}
					if strings.HasPrefix(strings.TrimSpace(line), "- ") && indentOf(line) >= indent {
						item = line[:indentOf(line)]
					}
					break
				}
				lines = slices.Insert(lines, list+1, item+"- "+sessionHook)
			}
		}
	}
	after := []byte(strings.Join(lines, ending))
	now, err := enabled(after)
	if err != nil || slices.Contains(now, sessionHook) != with || len(now) != len(before)+map[bool]int{true: 1, false: -1}[with] {
		return nil, errors.New("its list of plugins is written in a way that is not known here")
	}
	return after, nil
}

// reportedMember is a member of what a hook was told.
var reportedMember = regexp.MustCompile(`"([a-zA-Z_]+)"\s*:\s*"([^"\\]*)"`)

// reportedID is what an agent may call a conversation. It is typed into a shell.
var reportedID = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z_.-]{0,127}$`)

// Reported is the conversation that an agent's hook noted for a terminal since
// the agent started, "" for none.
func Reported(folder, pane string, running Running) string {
	return reportedConversation(running.ID, string(readReport(folder, pane, running, "")))
}

// ReportedState is what an agent's hook noted that it is doing, Unknown for none.
func ReportedState(folder, pane string, running Running) State {
	if !TellsState(running.ID) {
		return Unknown
	}
	var said struct {
		State string `json:"state"`
		// PID is the process it is the state of, 0 where the hook cannot tell.
		PID int `json:"pid"`
	}
	if json.Unmarshal(readReport(folder, pane, running, ".state"), &said) != nil || said.PID != 0 && !running.Has(said.PID) {
		return Unknown
	}
	switch said.State {
	case saysWorking:
		return Working
	case saysBlocked:
		return Waiting
	case saysIdle:
		return Idle
	}
	return Unknown
}

// TellsState says an agent's hook may note what it is doing.
func TellsState(agent string) bool {
	return slices.ContainsFunc(reporters, func(r reporter) bool {
		return r.kind == agent && (len(r.tells) > 0 || r.form == pluginFile)
	})
}

// readReport is what an agent's hook noted for a terminal since the agent started.
func readReport(folder, pane string, running Running, end string) []byte {
	if folder == "" || pane == "" || running.ID == "" || running.Away || strings.ContainsAny(pane+running.ID, `/\`) {
		return nil
	}
	file := filepath.Join(folder, pane+"."+running.ID+end)
	info, err := os.Stat(file)
	if err != nil || info.Size() > 1<<16 {
		return nil
	}
	if started, ok := startTime(running.PID); !ok || info.ModTime().Before(started.Add(-2*time.Second)) {
		return nil
	}
	data, _ := os.ReadFile(file)
	return data
}

func reportedConversation(agent, text string) string {
	said := map[string]string{}
	for _, member := range reportedMember.FindAllStringSubmatch(text, -1) {
		name := strings.ToLower(strings.ReplaceAll(member[1], "_", ""))
		if said[name] == "" {
			said[name] = member[2]
		}
	}
	id := said["sessionid"]
	if agent == "letta" || agent == "agy" || id == "" {
		id = said["conversationid"]
	}
	if agent == "letta" && id == "default" {
		if !reportedID.MatchString(said["agentid"]) {
			return ""
		}
		return "default:" + said["agentid"]
	}
	if !reportedID.MatchString(id) {
		return ""
	}
	return id
}

// ForgetReports removes the notes of terminals that are gone.
func ForgetReports(folder string, there func(pane string) bool) {
	entries, _ := os.ReadDir(folder)
	for _, entry := range entries {
		pane, _, _ := strings.Cut(entry.Name(), ".")
		if info, err := entry.Info(); err == nil && !there(pane) && time.Since(info.ModTime()) > time.Hour {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
}
