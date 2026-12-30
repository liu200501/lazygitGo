//go:build windows

package repository

import (
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// systemPathDirectories is PATH as a program started now would get it.
func systemPathDirectories() []string {
	var directories []string
	for _, place := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
		{registry.CURRENT_USER, `Environment`},
	} {
		value := registryText(place.root, place.path, "Path", 0)
		if expanded, err := registry.ExpandString(value); err == nil {
			value = expanded
		}
		directories = append(directories, filepath.SplitList(value)...)
	}
	return directories
}

// registeredGitDirectories are where Git's own installer says it put Git, which
// may be any folder.
func registeredGitDirectories() []string {
	var directories []string
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			if folder := registryText(root, `SOFTWARE\GitForWindows`, "InstallPath", view); filepath.IsAbs(folder) {
				directories = append(directories, filepath.Join(folder, "cmd"))
			}
		}
	}
	return directories
}

func registryText(root registry.Key, path, name string, view uint32) string {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE|view)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, _ := key.GetStringValue(name)
	return value
}
