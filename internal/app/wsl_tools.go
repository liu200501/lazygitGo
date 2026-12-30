package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Language servers and formatters of a repository inside WSL are the
// distribution's own, which see its toolchains and dependencies. The Windows
// ones remain the fallback when the distribution has none.

type wslProgramEntry struct {
	path string
	at   time.Time
}

// wslPrograms remembers where programs are, briefly, so asking while drawing
// costs nothing and a newly installed tool is still found.
var wslPrograms sync.Map

const wslProgramMemory = 30 * time.Second

// wslProgram finds program on the PATH of a distribution's login shell, under
// the name Linux gives it. Windows programs that WSL puts on its PATH do not
// count.
func wslProgram(distro, program string) (string, bool) {
	name := path.Base(strings.ReplaceAll(program, `\`, "/"))
	for _, suffix := range []string{".exe", ".cmd", ".bat"} {
		name = strings.TrimSuffix(name, suffix)
	}
	if name == "" || name == "." {
		return "", false
	}
	key := distro + "\x00" + name
	if entry, ok := wslPrograms.Load(key); ok {
		found := entry.(wslProgramEntry)
		// An old answer is still given at once, and checked again behind it:
		// this is asked while drawing.
		if time.Since(found.at) >= wslProgramMemory && wslPrograms.CompareAndSwap(key, entry, wslProgramEntry{found.path, time.Now()}) {
			safego.Go(func() { findWSLProgram(distro, name, key) })
		}
		return found.path, found.path != ""
	}
	return findWSLProgram(distro, name, key)
}

func findWSLProgram(distro, name, key string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wsl.exe", "--distribution", distro, "--exec", "sh", "-lc", `command -v -- "$0"`, name)
	repository.ConfigureBackgroundCommand(cmd)
	out, err := cmd.Output()
	found := strings.TrimSpace(string(out))
	if err != nil || !strings.HasPrefix(found, "/") || strings.HasPrefix(found, "/mnt/") {
		found = ""
	}
	wslPrograms.Store(key, wslProgramEntry{path: found, at: time.Now()})
	return found, found != ""
}

// wslDistroLanguageServer reports that the open repository's distribution has
// the server itself. It is then the one started, so downloading a Windows copy
// would change nothing.
func (a *app) wslDistroLanguageServer(id string) bool {
	distro, _, ok := repository.WSLLocation(a.snapshot.Root)
	if !ok {
		return false
	}
	profile, ok := languageServerProfileByID(id)
	if !ok {
		return false
	}
	for _, program := range a.languageServerCandidates(profile) {
		if _, found := wslProgram(distro, program); found {
			return true
		}
	}
	return false
}

// wslToolCommand runs program in the distribution of root, when it is there and
// no argument names a file only Windows has, as a managed installation's do.
func wslToolCommand(ctx context.Context, root, program string, arguments []string) (*exec.Cmd, bool) {
	distro, dir, ok := repository.WSLLocation(root)
	if !ok {
		return nil, false
	}
	for _, argument := range arguments {
		if strings.Contains(argument, `:\`) || strings.Contains(argument, `\\`) {
			return nil, false
		}
	}
	found, ok := wslProgram(distro, program)
	if !ok {
		return nil, false
	}
	return wslLinuxCommand(ctx, distro, dir, found, arguments), true
}

// wslLinuxCommand runs a program of a distribution, by its path there, in dir.
func wslLinuxCommand(ctx context.Context, distro, dir, found string, arguments []string) *exec.Cmd {
	// The login shell's PATH is what the tool finds its compiler on.
	args := []string{"--distribution", distro, "--cd", dir, "--exec", "sh", "-lc", `exec "$0" "$@"`, found}
	cmd := exec.CommandContext(ctx, "wsl.exe", append(args, arguments...)...)
	repository.ConfigureBackgroundCommand(cmd)
	return cmd
}

// wslURIs turns the file addresses the app uses into the ones a server inside
// the distribution knows, and back.
type wslURIs struct{ windows, linux string }

func newWSLURIs(root string) *wslURIs {
	distro, _, ok := repository.WSLLocation(root)
	if !ok {
		return nil
	}
	// The root may be spelled wsl$ or wsl.localhost; keep its spelling.
	host := "wsl.localhost"
	if strings.Contains(strings.ToLower(root), "wsl$") {
		host = "wsl$"
	}
	return &wslURIs{windows: languageServerFileURI(`\\`+host+`\`+distro) + "/", linux: "file:///"}
}

func (u *wslURIs) toLinux(data []byte) []byte { return rewriteURIs(data, u.windows, u.linux) }
func (u *wslURIs) toHost(data []byte) []byte  { return rewriteURIs(data, u.linux, u.windows) }

// rewriteURIs replaces the prefix of the addresses in a message: the fields
// that hold one, and object keys, as a workspace edit's are. The text of
// documents is left alone.
func rewriteURIs(data []byte, from, to string) []byte {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var message any
	if decoder.Decode(&message) != nil {
		return data
	}
	rewritten, err := json.Marshal(rewriteURIValue("", message, from, to))
	if err != nil {
		return data
	}
	return rewritten
}

func rewriteURIValue(field string, value any, from, to string) any {
	swap := func(text string) string {
		if rest, ok := strings.CutPrefix(text, from); ok {
			return to + rest
		}
		return text
	}
	switch value := value.(type) {
	case string:
		switch field {
		case "uri", "targetUri", "rootUri", "oldUri", "newUri", "scopeUri", "baseUri", "documentUri", "target":
			return swap(value)
		}
	case []any:
		for i := range value {
			value[i] = rewriteURIValue(field, value[i], from, to)
		}
	case map[string]any:
		result := make(map[string]any, len(value))
		for key, item := range value {
			result[swap(key)] = rewriteURIValue(key, item, from, to)
		}
		return result
	}
	return value
}
