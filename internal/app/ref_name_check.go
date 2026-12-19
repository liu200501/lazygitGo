package app

import "strings"

// refNameProblem says why Git would refuse name as a branch or tag name, in the
// words of the form, or returns "" when the name is acceptable. It follows
// `git check-ref-format --branch`, so the form can explain a mistake as it is
// typed instead of showing Git's error (with its hint lines) afterwards. An
// empty name is not a problem here: the button is already disabled for it.
func refNameProblem(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	switch {
	case name == "@":
		return tr("The name cannot be @.")
	case strings.HasPrefix(name, "-"):
		return tr("The name cannot start with a dash.")
	case strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.Contains(name, "//"):
		return tr("The name cannot start or end with a slash, or hold two in a row.")
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock"):
		return tr("The name cannot end with a dot or .lock.")
	case strings.Contains(name, "..") || strings.Contains(name, "@{"):
		return tr("The name cannot contain .. or @{.")
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return tr("No part of the name can start with a dot.")
		}
	}
	for _, r := range name {
		if r <= ' ' || r == 0x7f || strings.ContainsRune("~^:?*[\\", r) {
			return tr("The name cannot contain spaces or any of ~ ^ : ? * [ \\.")
		}
	}
	return ""
}
