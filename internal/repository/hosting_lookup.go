package repository

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
)

// hostingToolDirectories lists where package managers install gh, glab and jj.
// A desktop app launched from Finder, the Dock or a desktop shortcut does not
// inherit the shell PATH, so a CLI the user installed and signed in to would
// otherwise look missing. These are fallbacks: PATH entries always win.
func hostingToolDirectories(goos, home string, env func(string) string) []string {
	var dirs []string
	switch goos {
	case "darwin":
		dirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
	case "windows":
		// WinGet, Chocolatey and Scoop. A folder under an unset variable
		// would be a relative one.
		if root := env("LOCALAPPDATA"); root != "" {
			dirs = append(dirs, filepath.Join(root, "Microsoft", "WinGet", "Links"))
		}
		if root := env("ProgramData"); root != "" {
			dirs = append(dirs, filepath.Join(root, "chocolatey", "bin"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "scoop", "shims"))
		}
		return dirs
	default:
		dirs = []string{"/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin", "/snap/bin"}
	}
	if home != "" {
		for _, relative := range []string{".local/bin", "bin", ".linuxbrew/bin", ".asdf/shims", ".local/share/mise/shims"} {
			dirs = append(dirs, filepath.Join(home, filepath.FromSlash(relative)))
		}
	}
	return dirs
}

func currentHostingToolDirectories() []string {
	home, _ := os.UserHomeDir()
	return hostingToolDirectories(runtime.GOOS, home, os.Getenv)
}

// findHostingProgram resolves a bare program name through PATH first, then
// through the fallback directories. Explicit paths are left to exec.
func findHostingProgram(program string, directories []string) (string, error) {
	path, err := exec.LookPath(program)
	if err == nil {
		return path, nil
	}
	if program == "" || strings.ContainsAny(program, `/\`) || errors.Is(err, exec.ErrDot) {
		return "", err
	}
	for _, directory := range directories {
		if candidate, candidateErr := exec.LookPath(filepath.Join(directory, program)); candidateErr == nil {
			return candidate, nil
		}
	}
	return "", err
}

// withProgramDirectoryOnPath makes sure the resolved CLI's own folder is on
// the child's PATH, so helpers it starts (gh extensions, credential helpers
// installed beside it) are found the same way the CLI itself was.
func withProgramDirectoryOnPath(environment []string, program string) []string {
	if !filepath.IsAbs(program) {
		return environment
	}
	directory := filepath.Dir(program)
	index := -1
	for i, entry := range environment {
		if isPathEntry(entry) {
			index = i
		}
	}
	if index < 0 {
		return append(environment, "PATH="+directory)
	}
	name, current, _ := strings.Cut(environment[index], "=")
	if slices.Contains(filepath.SplitList(current), directory) {
		return environment
	}
	result := slices.Clone(environment)
	if current == "" {
		result[index] = name + "=" + directory
	} else {
		result[index] = name + "=" + current + string(os.PathListSeparator) + directory
	}
	return result
}

// isPathEntry reports whether an environment entry is the search path. Windows
// spells it "Path" and ignores case: a second "PATH=" entry would replace it.
func isPathEntry(entry string) bool {
	name, _, found := strings.Cut(entry, "=")
	return found && (name == "PATH" || runtime.GOOS == "windows" && strings.EqualFold(name, "PATH"))
}

// hostingToolPaths are the gh/glab locations the user entered in the app. They
// win over PATH and the fallback directories: the user said where the CLI is.
var hostingToolPaths atomic.Pointer[[]string]

// SetHostingToolPaths installs the user's gh/glab locations. Each entry is an
// executable (/opt/tools/gh) or a folder that holds one (/opt/tools).
func SetHostingToolPaths(paths []string) {
	locationPaths := slices.Clone(paths)
	hostingToolPaths.Store(&locationPaths)
}

func configuredHostingToolPaths() []string {
	if paths := hostingToolPaths.Load(); paths != nil {
		return *paths
	}
	return nil
}

// ParseHostingToolPaths splits the comma-separated field the app stores.
// Double quotes preserve spaces and commas inside an entry.
func ParseHostingToolPaths(value string) ([]string, error) {
	var paths []string
	for value = strings.TrimSpace(value); value != ""; value = strings.TrimSpace(value) {
		var path string
		if value[0] == '"' {
			var closed bool
			path, value, closed = strings.Cut(value[1:], `"`)
			value = strings.TrimLeftFunc(value, unicode.IsSpace)
			if !closed || (value != "" && value[0] != ',') {
				return nil, ErrToolPathQuotes
			}
			value = strings.TrimPrefix(value, ",")
		} else {
			path, value, _ = strings.Cut(value, ",")
			path = strings.TrimSpace(path)
		}
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[1:])
		}
	}
	return path
}

// hostingProgramName is a file's program name without a Windows extension.
func hostingProgramName(path string) string {
	name := filepath.Base(path)
	if runtime.GOOS == "windows" {
		name = strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(name), ".exe"), ".cmd")
	}
	return name
}

// configuredHostingProgram finds program among the user's entries.
func configuredHostingProgram(program string, entries []string) (string, bool) {
	for _, entry := range entries {
		entry = expandHome(entry)
		info, err := os.Stat(entry)
		if err != nil {
			continue
		}
		candidate := entry
		if info.IsDir() {
			candidate = filepath.Join(entry, program)
		} else if hostingProgramName(entry) != program {
			continue
		}
		if path, err := exec.LookPath(candidate); err == nil {
			if absolute, err := filepath.Abs(path); err == nil {
				return absolute, true
			}
			return path, true
		}
	}
	return "", false
}

// Reasons CheckHostingToolPath rejects an entry.
var (
	ErrToolPathQuotes        = errors.New("invalid quotes around a path")
	ErrToolPathMissing       = errors.New("not found")
	ErrToolPathEmptyFolder   = errors.New("does not contain the program")
	ErrToolPathWrongName     = errors.New("is another program")
	ErrToolPathNotExecutable = errors.New("is not executable")
)

// CheckHostingToolPath is the program (gh or glab) an entry stands for: the file
// itself, or the one in the folder.
func CheckHostingToolPath(program, entry string) (string, error) {
	path := expandHome(entry)
	info, err := os.Stat(path)
	if err != nil {
		return "", ErrToolPathMissing
	}
	if found, ok := configuredHostingProgram(program, []string{path}); ok {
		return found, nil
	}
	switch {
	case info.IsDir():
		return "", ErrToolPathEmptyFolder
	case hostingProgramName(path) != program:
		return "", ErrToolPathWrongName
	}
	return "", ErrToolPathNotExecutable
}

// HostingToolEntry is what the user chose for program among the entries, which
// gh and glab share: the first that works, or one that names it and does not. A
// folder is given as the program in it, for it may hold both.
func HostingToolEntry(program string, entries []string) string {
	for _, entry := range entries {
		if found, err := CheckHostingToolPath(program, entry); err == nil {
			if info, err := os.Stat(expandHome(entry)); err == nil && !info.IsDir() {
				return entry
			}
			return found
		}
	}
	for _, entry := range entries {
		if hostingProgramName(entry) == program {
			return entry
		}
	}
	return ""
}

// ReplaceHostingToolEntry gives program another entry, or none for "", and keeps
// that of the other one. The result is the field the app stores.
func ReplaceHostingToolEntry(program, entry, value string) string {
	entries, _ := ParseHostingToolPaths(value)
	var kept []string
	for _, one := range []string{"gh", "glab"} {
		chosen := entry
		if one != program {
			chosen = HostingToolEntry(one, entries)
		} else if found, err := CheckHostingToolPath(one, entry); entry != "" && err == nil {
			if info, err := os.Stat(expandHome(entry)); err == nil && info.IsDir() {
				chosen = found
			}
		}
		if chosen == "" {
			continue
		}
		if strings.Contains(chosen, ",") {
			chosen = `"` + chosen + `"`
		}
		kept = append(kept, chosen)
	}
	return strings.Join(kept, ", ")
}

// ResolveHostingProgram is where the app would run program from now, or an
// error when it cannot find it.
func ResolveHostingProgram(program string) (string, error) {
	return ResolveHostingProgramWith(program, configuredHostingToolPaths())
}

// ResolveHostingProgramWith is ResolveHostingProgram for entries not yet
// saved, so the settings dialog can show what they would change.
func ResolveHostingProgramWith(program string, entries []string) (string, error) {
	if path, ok := configuredHostingProgram(program, entries); ok {
		return path, nil
	}
	return findHostingProgram(program, currentHostingToolDirectories())
}
