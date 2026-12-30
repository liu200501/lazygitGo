package app

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/FleetingEcho/flit/textencoding"
)

// binaryFileExtensions are formats that are never text, so a file with one is
// not opened as text, not even read.
var binaryFileExtensions = map[string]bool{
	".zip": true, ".gz": true, ".tgz": true, ".bz2": true, ".xz": true, ".zst": true, ".7z": true, ".rar": true,
	".tar": true, ".jar": true, ".war": true, ".apk": true, ".iso": true, ".img": true, ".bin": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".o": true, ".a": true, ".lib": true, ".class": true,
	".pyc": true, ".wasm": true, ".deb": true, ".rpm": true, ".dmg": true, ".pdf": true,
	".mp3": true, ".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".wav": true, ".flac": true,
	".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".sqlite": true,
}

// The editor holds a file whole, several times over, so a larger one is not
// read: a log or a database dump can be gigabytes.
var (
	maxEditorTextBytes  int64 = 20_000_000
	maxEditorImageBytes int64 = 64_000_000
)

// maxEditorLineBytes bounds one line of text. The editor shapes a line whole,
// so a minified file of one line costs far more than its size in lines: a line
// of 15 MB took half a gigabyte.
const maxEditorLineBytes = 2_000_000

// hasHugeLine says a line of content is past maxEditorLineBytes.
func hasHugeLine(content []byte) bool {
	for len(content) > maxEditorLineBytes {
		end := bytes.IndexByte(content[:maxEditorLineBytes+1], '\n')
		if end < 0 {
			return true
		}
		content = content[end+1:]
	}
	return false
}

var errNotRegularFile = errors.New("this is not a regular file")

// editorFileSize looks at a file before the editor reads it. It returns its
// size when it is too large to open, and an error for a pipe or a device,
// which would never finish. A file that cannot be looked at is left to the
// read to report.
func editorFileSize(path string, limit int64) (tooLarge int64, err error) {
	info, err := os.Stat(path)
	switch {
	case err != nil || info.IsDir():
		return 0, nil
	case !info.Mode().IsRegular():
		return 0, errNotRegularFile
	case info.Size() > limit:
		return info.Size(), nil
	}
	return 0, nil
}

// editorLimit is the largest file the editor reads at path.
func editorLimit(path string) int64 {
	if isMediaPath(path) {
		return maxEditorImageBytes
	}
	return maxEditorTextBytes
}

// sniffBinaryFile reports that the file at path is binary, going by its
// extension and then by the first bytes alone. It says false when it cannot
// tell, and the file is then read as before.
func sniffBinaryFile(path string) bool {
	if binaryFileExtensions[strings.ToLower(filepath.Ext(path))] {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return true
		}
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	head := make([]byte, 8192)
	n, err := io.ReadFull(file, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return false
	}
	// UTF-16 takes two bytes a unit, so a file of an odd size is never that.
	utf16 := info.Size()%2 == 0 && textencoding.LooksUTF16(head[:n])
	return bytes.IndexByte(head[:n], 0) >= 0 && !utf16
}
