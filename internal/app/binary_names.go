package app

import (
	"bytes"
	"path"
	"strings"
)

// binaryExtensions are the file types that hold binary data, whatever their
// bytes look like here: an archive kept in Git LFS is a few lines of text
// until it is fetched, and those lines must not be edited as if they were it.
var binaryExtensions = map[string]bool{
	".7z": true, ".a": true, ".apk": true, ".avi": true, ".bin": true, ".bmp": true, ".bz2": true, ".class": true,
	".dll": true, ".dmg": true, ".doc": true, ".docx": true, ".dylib": true, ".eot": true, ".exe": true, ".flac": true,
	".gif": true, ".gz": true, ".ico": true, ".iso": true, ".jar": true, ".jpeg": true, ".jpg": true, ".lib": true,
	".mkv": true, ".mov": true, ".mp3": true, ".mp4": true, ".o": true, ".ogg": true, ".otf": true, ".pdf": true,
	".png": true, ".ppt": true, ".pptx": true, ".pyc": true, ".rar": true, ".so": true, ".tar": true, ".tgz": true,
	".ttf": true, ".wav": true, ".webm": true, ".webp": true, ".woff": true, ".woff2": true, ".xls": true,
	".xlsx": true, ".xz": true, ".zip": true, ".zst": true,
}

// binaryByName says a file's name is that of a binary type. Such a file is
// shown, never edited.
func binaryByName(name string) bool {
	return binaryExtensions[strings.ToLower(path.Ext(name))]
}

var lfsPointerPrefix = []byte("version https://git-lfs.github.com/spec/")

// isLFSPointer says content is a Git LFS pointer, the stand-in for a large file.
func isLFSPointer(content []byte) bool {
	return bytes.HasPrefix(content, lfsPointerPrefix)
}
