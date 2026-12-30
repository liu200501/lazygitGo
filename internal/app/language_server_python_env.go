package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// pythonLanguageServers are the servers that work inside a virtual environment.
func pythonLanguageServer(id string) bool {
	return id == "ty" || id == "basedpyright" || id == "ruff"
}

// pythonEnvironmentFor is the virtual environment folder a Python server uses:
// the configured one (relative paths are taken from the workspace root), or the
// workspace's own .venv. It is empty when neither is a folder.
func pythonEnvironmentFor(configured, root string) string {
	configured = strings.TrimSpace(configured)
	candidate := configured
	if candidate == "" {
		if root == "" {
			return ""
		}
		candidate = ".venv"
	}
	if !filepath.IsAbs(candidate) {
		if root == "" {
			return ""
		}
		candidate = filepath.Join(root, candidate)
	}
	if info, err := os.Stat(candidate); err != nil || !info.IsDir() {
		return ""
	}
	return candidate
}

// pythonEnvironmentProgram is the server's executable inside the environment,
// or "" when it is not installed there.
func pythonEnvironmentProgram(environment, program string) string {
	if environment == "" {
		return ""
	}
	directory, name := "bin", program
	if runtime.GOOS == "windows" {
		directory, name = "Scripts", program+".exe"
	}
	path := filepath.Join(environment, directory, name)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return ""
	}
	return path
}

// languageServerCandidates are the executables to try for a server: the one in
// its Python environment first, then those configured or on PATH.
func (a *app) languageServerCandidates(profile languageServerProfile) []string {
	server := a.settings.LanguageServers[profile.ID]
	programs := languageServerExecutableCandidates(server.Path, profile.Program)
	if pythonLanguageServer(profile.ID) && strings.TrimSpace(server.Path) == "" {
		environment := pythonEnvironmentFor(server.PythonEnvironment, a.snapshot.Root)
		if program := pythonEnvironmentProgram(environment, profile.Program); program != "" {
			programs = append([]string{program}, programs...)
		}
	}
	return programs
}

// languageServerEnvironmentFor are the variables a server starts with.
func (a *app) languageServerEnvironmentFor(profile languageServerProfile) []string {
	if !pythonLanguageServer(profile.ID) {
		return nil
	}
	if environment := pythonEnvironmentFor(a.settings.LanguageServers[profile.ID].PythonEnvironment, a.snapshot.Root); environment != "" {
		return []string{"VIRTUAL_ENV=" + environment}
	}
	return nil
}

// languageServerResolvedPath is the executable a server would start: the
// first candidate (the typed path, the managed copy or the program name) that
// exists, with PATH searched. Empty when none does.
func (a *app) languageServerResolvedPath(profile languageServerProfile, typed string) string {
	if a.location.IsRemote() {
		return a.remoteLanguageServerProgram(profile.ID)
	}
	candidates := languageServerExecutableCandidates(typed, "")
	if len(candidates) == 0 || typed == "" {
		if profile.ID == goLanguageServerID {
			candidates = append(candidates, "gopls")
		} else {
			candidates = append(candidates, a.languageServerCandidates(profile)...)
		}
	}
	for _, program := range candidates {
		if program == "" {
			continue
		}
		if found, err := languageServerLookPath(program); err == nil {
			return found
		}
	}
	return ""
}

// languageServerSystemPath is the executable found on the system when the
// server is not running from lazygitGo's managed copy (or a typed path
// inside it); empty otherwise, and for custom servers.
func (a *app) languageServerSystemPath(profile languageServerProfile) string {
	if profile.Custom || a.ownedManagedLanguageServer(profile.ID) {
		return ""
	}
	return a.languageServerResolvedPath(profile, a.settings.LanguageServers[profile.ID].Path)
}
