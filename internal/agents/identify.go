package agents

import (
	"path/filepath"
	"slices"
	"strings"
)

// Which program is an agent goes by the names and wrappers herdr knows
// (https://github.com/herdrdev/herdr, src/detect/mod.rs, Apache License 2.0),
// rewritten in Go, with a few more. Unlike there, a command of an agent's program that only
// looks after it, such as "pi update", is none.

// kinds are the agents by ID, with every name their programs have.
var kinds = []struct {
	Kind
	names []string
}{
	{Kind{"pi", "Pi"}, []string{"pi"}},
	{Kind{"claude", "Claude Code"}, []string{"claude", "claude-code"}},
	{Kind{"codex", "Codex"}, []string{"codex"}},
	{Kind{"gemini", "Gemini CLI"}, []string{"gemini"}},
	{Kind{"cursor", "Cursor Agent"}, []string{"cursor", "cursor-agent"}},
	{Kind{"devin", "Devin"}, []string{"devin", "devin-cli"}},
	{Kind{"agy", "Antigravity"}, []string{"agy", "antigravity", "antigravity-cli"}},
	{Kind{"cline", "Cline"}, []string{"cline", ".cline"}},
	{Kind{"omp", "Oh My Pi"}, []string{"omp"}},
	{Kind{"mastracode", "Mastra Code"}, []string{"mastracode", "mastra-code"}},
	{Kind{"opencode", "OpenCode"}, []string{"opencode", "opencode2", "open-code"}},
	{Kind{"copilot", "GitHub Copilot"}, []string{"copilot", "github-copilot", "ghcs"}},
	{Kind{"kimi", "Kimi"}, []string{"kimi", "kimi-code"}},
	{Kind{"kiro", "Kiro"}, []string{"kiro", "kiro-cli"}},
	{Kind{"droid", "Droid"}, []string{"droid"}},
	{Kind{"amp", "Amp"}, []string{"amp", "amp-local"}},
	{Kind{"grok", "Grok"}, []string{"grok", "grok-build"}},
	{Kind{"hermes", "Hermes"}, []string{"hermes", "hermes-agent"}},
	{Kind{"kilo", "Kilo Code"}, []string{"kilo", "kilo-code"}},
	{Kind{"qodercli", "Qoder"}, []string{"qodercli", "qoderclicn", "qoder", "qodercn"}},
	{Kind{"qwen", "Qwen Code"}, []string{"qwen", "qwen-code"}},
	{Kind{"letta", "Letta Code"}, []string{"letta", "letta-code"}},
	{Kind{"maki", "Maki"}, []string{"maki"}},
	{Kind{"muse", "Muse"}, []string{"muse", "muse-code", "muse-cli"}},
	// herdr does not know these.
	{Kind{"aider", "Aider"}, []string{"aider"}},
	{Kind{"crush", "Crush"}, []string{"crush"}},
}

var known = func() map[string]Kind {
	all := map[string]Kind{}
	for _, kind := range kinds {
		for _, name := range kind.names {
			all[name] = kind.Kind
		}
	}
	return all
}()

// packages are the folders of agents whose script has a name of no use, one of
// entryScripts. What else is in there, such as what an installation runs, is
// not the agent.
var packages = []struct{ folder, name string }{
	{"/@oh-my-pi/pi-coding-agent/", "omp"},
	{"/pi-coding-agent/", "pi"}, // of @earendil-works, and @mariozechner before
	{"/@anthropic-ai/claude-code/", "claude"},
	{"/@openai/codex/", "codex"},
	{"/@google/gemini-cli/", "gemini"},
	{"/@github/copilot/", "copilot"},
	{"/@sourcegraph/amp/", "amp"},
	{"/@qwen-code/qwen-code/", "qwen"},
	{"/@moonshot-ai/kimi-code/", "kimi"},
	{"/@letta-ai/letta-code/", "letta"},
	{"/node_modules/mastracode/", "mastracode"},
	{"/opencode-ai/", "opencode"},
	{"/cursor-agent/versions/", "cursor"},
}

var entryScripts = map[string]bool{"cli.js": true, "cli.mjs": true, "cli-wrapper.cjs": true, "index.js": true, "index.mjs": true, "main.js": true, "main.mjs": true, "npm-loader.js": true}

func baseName(file string) string {
	file = strings.TrimRight(strings.ReplaceAll(file, `\`, "/"), "/")
	return file[strings.LastIndexByte(file, '/')+1:]
}

func programName(file string) string {
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(baseName(file))), "-")
	for _, end := range [...]string{".exe", ".cmd", ".bat", ".ps1", ".js"} {
		if rest, ok := strings.CutSuffix(name, end); ok {
			return rest
		}
	}
	return name
}

func isPython(name string) bool {
	version, ok := strings.CutPrefix(name, "python")
	return ok && strings.Trim(version, "0123456789.") == ""
}

func isShell(name string) bool {
	return name == "sh" || name == "bash" || name == "zsh" || name == "fish"
}

// runsScripts says a program's own name does not tell what it runs.
func runsScripts(name string) bool {
	switch name {
	case "node", "bun", "deno", "cmd", "powershell", "pwsh":
		return true
	}
	return isShell(name) || isPython(name)
}

// finder names agents. also are more of them by program name.
type finder struct {
	also map[string]Kind
	// away says the files are those of another system.
	away bool
}

func (f finder) byName(name string) (Kind, bool) {
	if kind, ok := known[name]; ok {
		return kind, true
	}
	// Muse's launcher runs a file with its version in the name.
	if version, ok := strings.CutPrefix(name, "muse-bin-"); ok && version != "" && version[0] >= '0' && version[0] <= '9' {
		return known["muse"], true
	}
	kind, ok := f.also[name]
	return kind, ok
}

var links patient[string, string]

// byFile names the agent that a program's or script's file is.
func (f finder) byFile(file string) (Kind, bool) {
	file = strings.Trim(file, `"'`)
	if file == "" || strings.HasPrefix(file, "-") {
		return Kind{}, false
	}
	if kind, ok := f.byName(programName(file)); ok {
		return kind, true
	}
	if entryScripts[strings.ToLower(baseName(file))] {
		path := strings.ToLower(strings.ReplaceAll(file, `\`, "/"))
		for _, p := range packages {
			if strings.Contains(path, p.folder) {
				return f.byName(p.name)
			}
		}
	}
	// A link may have any name. One on another computer is not followed.
	if !f.away && filepath.IsAbs(file) && !strings.HasPrefix(file, `\\`) && !strings.HasPrefix(file, "//") {
		if target, ok := links.do(file, processWait, func() string { target, _ := filepath.EvalSymlinks(file); return target }); ok && target != "" && target != file {
			return f.byName(programName(target))
		}
	}
	return Kind{}, false
}

// identify names the agent a process is, by its program or by what its shell or
// interpreter runs. A path that only mentions an agent does not count. upkeep
// says it only looks after the agent.
func (f finder) identify(name string, arguments []string) (kind Kind, upkeep, ok bool) {
	names := []string{programName(name)}
	if len(arguments) > 0 {
		if first := programName(arguments[0]); first != names[0] {
			names = append(names, first)
		}
	}
	for _, name := range names {
		if runsScripts(name) {
			if kind, rest, ok := f.wrapped(name, arguments); ok {
				return kind, isUpkeep(kind.ID, rest), true
			}
		}
	}
	for _, name := range names {
		if kind, ok := f.byName(name); ok {
			return kind, isUpkeep(kind.ID, arguments[min(1, len(arguments)):]), true
		}
	}
	return Kind{}, false, false
}

// wrapped is the agent a shell or interpreter runs, with the arguments it gets.
func (f finder) wrapped(runtime string, arguments []string) (Kind, []string, bool) {
	arguments = arguments[min(1, len(arguments)):]
	switch runtime {
	case "cmd":
		for i, argument := range arguments {
			switch flag := strings.ToLower(strings.Trim(argument, `"`)); {
			case flag == "/c" || flag == "/k":
				return f.command(arguments[i+1:])
			case !strings.HasPrefix(flag, "/"):
				return Kind{}, nil, false
			}
		}
		return Kind{}, nil, false
	case "powershell", "pwsh":
		for i := 0; i < len(arguments); i++ {
			switch flag := strings.ToLower(strings.Trim(arguments[i], `"`)); flag {
			case "-file", "-f", "/file":
				return f.script(arguments[i+1:])
			case "-command", "-c", "/command", "/c":
				return f.command(arguments[i+1:])
			case "-encodedcommand", "-enc", "-e", "-ec", "/encodedcommand", "/enc":
				return Kind{}, nil, false
			case "-configurationname", "-executionpolicy", "-ep", "-ex", "-outputformat", "-inputformat", "-psconsolefile", "-version", "-windowstyle", "-w", "-workingdirectory", "-wd":
				i++
			default:
				if !strings.HasPrefix(flag, "-") && !strings.HasPrefix(flag, "/") {
					return f.script(arguments[i:])
				}
			}
		}
		return Kind{}, nil, false
	}
	if isPython(runtime) {
		if rest, ok := hermesLauncher(arguments); ok {
			return known["hermes"], rest, true
		}
	}
	code := []string{"-c"}
	if !isShell(runtime) && !isPython(runtime) {
		code = []string{"-e", "--eval", "-p", "--print"}
	}
	for i := 0; i < len(arguments); i++ {
		argument := arguments[i]
		switch {
		case argument == "--", argument == "-m" && isPython(runtime), argument == "run" && (runtime == "deno" || runtime == "bun"):
			return f.script(arguments[i+1:])
		case slices.ContainsFunc(code, func(flag string) bool { return isFlag(argument, flag) }):
			return Kind{}, nil, false
		case strings.HasPrefix(argument, "-"):
			switch argument {
			case "-r", "--require", "--loader", "--import", "--experimental-loader", "--inspect-port", "-W", "-X", "-S", "-L", "-o":
				i++
			}
		default:
			return f.script(arguments[i:])
		}
	}
	return Kind{}, nil, false
}

// hermesLauncher says Python runs what Hermes's installer writes as its launcher,
// which is code in the arguments: "-I -c CODE ...". What Hermes gets follows it.
func hermesLauncher(arguments []string) ([]string, bool) {
	if len(arguments) < 3 || arguments[0] != "-I" || arguments[1] != "-c" {
		return nil, false
	}
	code, rest := strings.ReplaceAll(arguments[2], "\r\n", "\n"), arguments[3:]
	if len(rest) > 0 && (rest[0] == "--run-module" || rest[0] == "--print-runtime-command") {
		return nil, false
	}
	bootstrap := false
	for line := range strings.Lines(code) {
		bootstrap = bootstrap || strings.TrimSpace(line) == "import hermes_bootstrap"
	}
	_, entry, ok := strings.Cut(code, "\nfrom hermes_cli.main import main\n")
	return rest, ok && bootstrap && strings.HasPrefix(code, "import os, re, sys\n") && strings.HasSuffix(strings.TrimSpace(entry), "sys.exit(main())")
}

// isFlag says an argument is the flag, with or without a value in it.
func isFlag(argument, flag string) bool {
	if strings.HasPrefix(flag, "--") {
		return argument == flag || strings.HasPrefix(argument, flag+"=")
	}
	return strings.HasPrefix(argument, flag)
}

func (f finder) script(arguments []string) (Kind, []string, bool) {
	if len(arguments) == 0 {
		return Kind{}, nil, false
	}
	kind, ok := f.byFile(arguments[0])
	return kind, arguments[1:], ok
}

// command is script for the line of a shell, whose first part may have words in
// it that are arguments.
func (f finder) command(arguments []string) (Kind, []string, bool) {
	if len(arguments) == 0 {
		return Kind{}, nil, false
	}
	line := strings.TrimSpace(arguments[0])
	for {
		word, rest := firstWord(line)
		switch strings.ToLower(word) {
		case "":
			return Kind{}, nil, false
		case "&", ".", "call":
			line = rest
			continue
		}
		kind, ok := f.byFile(word)
		words := strings.Fields(rest)
		for i := range words {
			words[i] = strings.Trim(words[i], `"'`)
		}
		return kind, append(words, arguments[1:]...), ok
	}
}

func firstWord(line string) (word, rest string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", ""
	}
	if quote := line[0]; quote == '"' || quote == '\'' {
		word, rest, _ = strings.Cut(line[1:], string(quote))
		return word, rest
	}
	if at := strings.IndexAny(line, " \t\r\n"); at >= 0 {
		return line[:at], line[at:]
	}
	return line, ""
}

// upkeepCommands look after an agent, and upkeepFlags only tell of it. Those of
// one agent alone are under its ID.
var (
	upkeepCommands = map[string][]string{
		"":       {"update", "upgrade", "install", "uninstall", "login", "logout", "auth", "mcp", "doctor", "completion", "completions", "help", "version"},
		"pi":     {"remove", "list", "config"},
		"claude": {"config", "plugin", "plugins", "setup-token"},
		"codex":  {"features", "app-server", "mcp-server"},
		"gemini": {"extensions", "extension", "skills", "hooks"},
		"qwen":   {"extensions", "extension"},
		"opencode": {"models", "stats", "export", "import", "serve", "web", "agent", "plugin",
			"service", "session", "api", "debug", "reload", "machine", "pair", "acp"},
	}
	upkeepFlags = []string{"--help", "-h", "--version", "-V", "--update", "--upgrade"}
	// For others -v is to say more.
	versionIsV = []string{"pi", "claude", "gemini", "qwen", "opencode", "letta", "copilot"}
	// Letta answers one question, or serves another program, with any of these.
	lettaFlags = []string{"-p", "--print", "--prompt", "--json", "--stream-json", "--run", "--disable-memory-guard", "--output-format", "--input-format",
		"--include-partial-messages", "--from-agent", "--environment", "--env", "--pre-load-skills", "--tags", "--ephemeral", "--stateless", "--max-turns",
		"--memfs-startup", "--info"}
)

func isUpkeep(agent string, arguments []string) bool {
	if agent == "letta" {
		for _, argument := range arguments {
			if flag, _, _ := strings.Cut(argument, "="); slices.Contains(lettaFlags, flag) {
				return true
			}
		}
		for len(arguments) > 1 && arguments[0] == "--backend" {
			arguments = arguments[2:]
		}
		if len(arguments) > 0 && !strings.HasPrefix(arguments[0], "-") {
			return true
		}
	}
	if len(arguments) == 0 {
		return false
	}
	first := arguments[0]
	return slices.Contains(upkeepCommands[""], first) || slices.Contains(upkeepCommands[agent], first) ||
		slices.Contains(upkeepFlags, first) || first == "-v" && slices.Contains(versionIsV, agent)
}
