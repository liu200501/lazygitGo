package app

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/mdeditor"
)

// maxMarkdownExportImages bounds the pictures put into one exported page.
const maxMarkdownExportImages = 64 << 20

// exportCodeMarkdown has the user save the document as a page of HTML with its
// pictures in it, unsaved edits included.
func (a *app) exportCodeMarkdown(document *codeDocument, state *codeMarkdownEditor) {
	if state.buffer.Version() != state.version {
		if err := state.read(); err != nil {
			a.notify("error", "Could not export the document", safeError(err))
			return
		}
	}
	text := state.doc.Rich().Text()
	name := filepath.Base(codePathLabel(document.path))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	base, root := state.base, a.snapshot.Root
	options := mdeditor.ExportOptions{Name: name, Messages: markdownEditorMessages()}
	dialog := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Export as HTML"),
		DefaultPath: name + ".html",
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: "HTML", Extensions: []string{"html", "htm"}}},
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(dialog)
		if err == nil && target == "" {
			return
		}
		if err == nil {
			var closeImages func()
			options.Image, closeImages = markdownExportImages(base, root)
			page := mdeditor.ExportHTML(text, options)
			closeImages()
			err = mygo.WriteFileSafely(target, func(w io.Writer) error {
				_, err := io.WriteString(w, page)
				return err
			})
		}
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not export the document", safeError(err))
				return
			}
			a.notifySaved("Exported as HTML", target)
		})
	}()
}

// markdownExportImages reads the pictures of a document in the folder base for
// its exported page: files of the repository at root, or for a document
// outside it, of its folder. A document cannot have a file from elsewhere on
// the machine put into a page that is sent to others.
func markdownExportImages(base, root string) (read func(name string) ([]byte, bool), done func()) {
	if base == "" {
		return nil, func() {}
	}
	bound := base
	if root != "" && markdownWithin(root, base) == nil {
		bound = root
	}
	// Links followed, as markdownWithin does, so that one is under the other.
	bound, err := filepath.EvalSymlinks(bound)
	if err != nil {
		return nil, func() {}
	}
	if base, err = filepath.EvalSymlinks(base); err != nil {
		return nil, func() {}
	}
	folder, err := filepath.Rel(bound, base)
	if err != nil {
		return nil, func() {}
	}
	files, err := os.OpenRoot(bound)
	if err != nil {
		return nil, func() {}
	}
	left := int64(maxMarkdownExportImages)
	return func(name string) ([]byte, bool) {
		name = filepath.Join(folder, filepath.FromSlash(name))
		// Not opened first: opening a pipe would wait for its writer.
		if info, err := files.Stat(name); err != nil || !info.Mode().IsRegular() {
			return nil, false
		}
		file, err := files.Open(name)
		if err != nil {
			return nil, false
		}
		defer file.Close()
		limit := min(left, maxMarkdownImage)
		data, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil || int64(len(data)) > limit {
			return nil, false
		}
		left -= int64(len(data))
		return data, true
	}, func() { files.Close() }
}
