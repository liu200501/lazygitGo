package app

import (
	"encoding/json"
	"slices"
	"strings"
)

// javaLanguageServerOptions starts Eclipse JDT for a workspace; exists tells
// whether its root has a file.
func javaLanguageServerOptions(exists func(string) bool) map[string]any {
	options := map[string]any{
		// Without it the server keeps quiet about classes of libraries.
		"extendedClientCapabilities": map[string]any{"classFileContentsSupport": true},
	}
	// The server tries Gradle first and not Maven after it failed. Maven asks
	// less of the machine: Gradle needs the very Java the project names, and
	// the server itself runs on a newer one.
	if exists("pom.xml") && (exists("build.gradle") || exists("build.gradle.kts")) {
		options["settings"] = map[string]any{"java": map[string]any{"import": map[string]any{"gradle": map[string]any{"enabled": false}}}}
	}
	return options
}

// javaProjectError is what stops a project from loading, from the problems of
// its folder or build file, or "". A failed build tells the cause last.
func javaProjectError(root string, raw json.RawMessage) (file, message string, ok bool) {
	var params struct {
		URI         string `json:"uri"`
		Diagnostics []struct {
			Severity int    `json:"severity"`
			Message  string `json:"message"`
		} `json:"diagnostics"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return "", "", false
	}
	name, valid := languageServerFilePath(params.URI)
	if !valid {
		return "", "", false
	}
	path := "."
	if inside, within := languageServerPathWithinRepository(root, name); within {
		path = inside
	} else if strings.TrimRight(languageServerFileURI(name), "/") != strings.TrimRight(languageServerFileURI(root), "/") {
		return "", "", false
	}
	if !slices.Contains([]string{".", "pom.xml", "build.gradle", "build.gradle.kts"}, path) {
		return "", "", false
	}
	for _, problem := range params.Diagnostics {
		if problem.Severity == 1 {
			lines := strings.Split(strings.TrimSpace(problem.Message), "\n")
			return path, strings.TrimSpace(lines[len(lines)-1]), true
		}
	}
	return path, "", true
}

// noteJavaProjectErrors says why a project did not load: without its classpath
// the server answers every question with nothing.
func (a *app) noteJavaProjectErrors(server *managedLanguageServer, sequence uint64, raw json.RawMessage) {
	a.updateChanged(func() bool {
		if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence {
			return false
		}
		file, message, ok := javaProjectError(a.snapshot.Root, raw)
		if !ok || server.projectErrors[file] == message {
			return false
		}
		before := server.projectErrors[file]
		if message != "" {
			if server.projectErrors == nil {
				server.projectErrors = make(map[string]string)
			}
			server.projectErrors[file] = message
			if server.error == "" || server.error == before {
				server.error = message
			}
			a.notify("error", trf("%s cannot analyze this workspace", server.profile.Name), message)
			return true
		}
		delete(server.projectErrors, file)
		if server.error == before {
			server.error = ""
			for _, other := range server.projectErrors {
				server.error = other
			}
		}
		return true
	})
}
