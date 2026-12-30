package app

import (
	"maps"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// rust-analyzer is told its projects when it starts. Opening another file must
// not start it over, since it then reads the whole workspace again: only a file
// of a project it was not told of does.

func rustProjectManifest(name string) bool {
	base := path.Base(name)
	return base == "Cargo.toml" || base == "rust-project.json"
}

// rustProjectOf is the listed manifest nearest above a file, or the file.
func rustProjectOf(name string, manifests []string) string {
	for directory := path.Dir(name); ; directory = path.Dir(directory) {
		for _, base := range []string{"Cargo.toml", "rust-project.json"} {
			if manifest := path.Join(directory, base); slices.Contains(manifests, manifest) {
				return manifest
			}
		}
		if directory == "." || directory == "/" {
			return name
		}
	}
}

// followRustProjects stops rust-analyzer, to be started again, when the
// manifests of the workspace change or a file of another project is opened.
func (a *app) followRustProjects(server *managedLanguageServer, documents map[string]*codeDocument) {
	var manifests []string
	for _, name := range a.code.files {
		if rustProjectManifest(name) {
			manifests = append(manifests, name)
		}
	}
	sort.Strings(manifests)
	projects := make(map[string]bool)
	for name := range documents {
		projects[rustProjectOf(name, manifests)] = true
	}
	if key := strings.Join(manifests, "\x00"); server.rustProjects == nil || key != server.workspaceKey {
		if server.rustProjects != nil {
			a.stopManagedLanguageServer(server)
		}
		server.workspaceKey, server.rustProjects = key, projects
		return
	}
	var added []string
	for project := range projects {
		if !server.rustProjects[project] {
			added = append(added, project)
		}
	}
	if len(added) == 0 || server.starting || server.rustChecking {
		// One that is starting is looked at again once it runs.
		return
	}
	if server.connection == nil {
		maps.Copy(server.rustProjects, projects)
		return
	}
	sort.Strings(added)
	server.rustChecking = true
	sequence, root, linked := server.sequence, a.snapshot.Root, server.rustLinked
	disk := localRustWorkspaceDisk()
	if a.location.IsRemote() {
		disk = remoteRustWorkspaceDisk(a.lsp.remote.client, a.lsp.remote.tools, root, slices.Clone(a.code.files))
	}
	go func() {
		defer a.recoverBackground()
		known := rustProjectsLinked(disk, root, linked, added)
		a.update(func() {
			server.rustChecking = false
			if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence || server.connection == nil {
				return
			}
			if !known {
				// A loose file that was closed is not one of its projects now.
				maps.DeleteFunc(server.rustProjects, func(name string, _ bool) bool { return !rustProjectManifest(name) })
				a.stopManagedLanguageServer(server)
			}
			for _, project := range added {
				server.rustProjects[project] = true
			}
			a.syncGoLanguageServer()
		})
	}()
}

// rustProjectsLinked reports that the projects of files belong to the Cargo
// workspaces of those linked.
func rustProjectsLinked(disk rustWorkspaceDisk, root string, linked, files []string) bool {
	set := func(names []string) map[string]bool {
		out := make(map[string]bool, len(names))
		for _, name := range names {
			out[filepath.FromSlash(name)] = true
		}
		return out
	}
	added, _ := rustLanguageServerOptionsOn(disk, root, nil, files)["linkedProjects"].([]string)
	known := make(map[string]bool)
	for name := range disk.workspaces(set(linked)) {
		known[filepath.ToSlash(name)] = true
	}
	for name := range disk.workspaces(set(added)) {
		if !known[filepath.ToSlash(name)] {
			return false
		}
	}
	return true
}
