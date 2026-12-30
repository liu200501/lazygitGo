package repository

import (
	"io/fs"
	"os"
	"strings"
)

// Windows cannot follow a symbolic link on the WSL share, nor read a path that
// goes through one, so the distribution is asked.

// ResolveWSLLink is the file a path inside WSL leads to. Any other path, and one
// Windows can already open, comes back unchanged without asking.
func ResolveWSLLink(name string) string {
	distro, path, ok := WSLLocation(name)
	if !ok {
		return name
	}
	if _, err := os.Stat(name); err == nil {
		return name
	}
	target, err := wslFile(distro, "readlink", "-f", "--", path)
	if err != nil || target == "" || target == path {
		return name
	}
	return HostPath(name, target)
}

// wslReadlink is os.Readlink for a path inside WSL.
func wslReadlink(name string) (string, error) {
	distro, path, ok := WSLLocation(name)
	if !ok {
		return os.Readlink(name)
	}
	target, err := wslFile(distro, "readlink", "--", path)
	if err != nil {
		return "", &os.PathError{Op: "readlink", Path: name, Err: err}
	}
	return target, nil
}

// wslLstat marks a WSL link as one: Windows sees only an irregular file.
func wslLstat(name string) (os.FileInfo, error) {
	info, err := os.Lstat(name)
	if err != nil || info.Mode()&os.ModeIrregular == 0 || !isWSLDir(name) {
		return info, err
	}
	if _, err := wslReadlink(name); err != nil {
		return info, nil
	}
	return wslLinkInfo{info}, nil
}

type wslLinkInfo struct{ os.FileInfo }

func (i wslLinkInfo) Mode() fs.FileMode {
	return i.FileInfo.Mode()&^os.ModeIrregular | os.ModeSymlink
}

// RemoveAll is os.RemoveAll. Windows cannot delete the links of a folder
// inside WSL, so the distribution removes one there.
func RemoveAll(name string) error {
	distro, path, ok := WSLLocation(name)
	// Never a distribution's root or a folder directly under it.
	if !ok || strings.Count(path, "/") < 2 {
		return os.RemoveAll(name)
	}
	if _, err := wslFile(distro, "rm", "-rf", "--", path); err != nil {
		return &os.PathError{Op: "remove", Path: name, Err: err}
	}
	return nil
}

// Lstat, Readlink and Symlink are those of os, understanding links inside WSL.
func Lstat(name string) (os.FileInfo, error) { return wslLstat(name) }

func Readlink(name string) (string, error) { return wslReadlink(name) }

func Symlink(target, name string) error {
	distro, path, ok := WSLLocation(name)
	if !ok {
		return os.Symlink(target, name)
	}
	// -T: never make the link inside a directory that has its name.
	if _, err := wslFile(distro, "ln", "-s", "-T", "--", target, path); err != nil {
		return &os.LinkError{Op: "symlink", Old: target, New: name, Err: err}
	}
	return nil
}
