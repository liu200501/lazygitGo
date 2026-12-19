package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const oxlintLanguageServerID = "oxlint"

// oxlintConfigNames are the files Oxlint reads as a folder's config.
var oxlintConfigNames = []string{".oxlintrc.json", ".oxlintrc.jsonc", "oxlint.config.ts"}

// oxlintProjectRoot is the outermost folder, from the repository root down to
// the file, that holds an Oxlint config; "" when none does. Oxlint takes some
// settings only from the config of the folder it starts in, and refuses a
// project kept below that folder.
func oxlintProjectRoot(root, path string) string {
	relative := filepath.Clean(filepath.FromSlash(path))
	if root == "" || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return ""
	}
	directory := root
	// The parts of the path above the file's name, after the root itself.
	parts := strings.Split(filepath.Dir(relative), string(filepath.Separator))
	for _, part := range append([]string{"."}, parts...) {
		directory = filepath.Join(directory, part)
		for _, name := range oxlintConfigNames {
			if info, err := os.Stat(filepath.Join(directory, name)); err == nil && !info.IsDir() {
				return directory
			}
		}
	}
	return ""
}

// followOxlintProject chooses where Oxlint starts for the open files: the
// project of the file in view, else of another open one, else the repository
// root. A running server is stopped when that changes.
func (a *app) followOxlintProject(server *managedLanguageServer, documents map[string]*codeDocument) {
	paths := make([]string, 0, len(documents))
	for path := range documents {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	if documents[a.code.active] != nil {
		paths = slices.Insert(paths, 0, a.code.active)
	}
	// The folders are looked at only when the files change, not on every sync.
	inputs := a.snapshot.Root + "\x00" + strings.Join(paths, "\x00")
	if inputs == server.workspaceInputs {
		return
	}
	server.workspaceInputs = inputs
	project := a.snapshot.Root
	for _, path := range paths {
		if found := oxlintProjectRoot(a.snapshot.Root, path); found != "" {
			project = found
			break
		}
	}
	if project == server.workspaceKey {
		return
	}
	if server.workspaceKey != "" {
		a.stopManagedLanguageServer(server)
	}
	server.workspaceKey = project
}
