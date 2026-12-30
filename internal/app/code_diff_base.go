package app

import (
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// codeDiffBaseLimit is the largest index text the editor compares a file with.
// Past it the gutter shows no change marks, as a huge file would only slow.
const codeDiffBaseLimit = 4 << 20

// requestCodeDiffBase reads the file's text as the index holds it and gives it
// to the editor, which marks the lines added, changed or removed since in its
// gutter, with the keys to go to the next change and to take one back. Staging
// a change makes it the index's, so its mark goes away: the same as Keep on the
// Changes page. A file the index does not have (new, or outside the repository)
// has no marks. It runs wherever the blame is read again, since both depend on
// the same events: a file opened, saved, or the repository changed.
func (a *app) requestCodeDiffBase(document *codeDocument) {
	reader, ok := a.session.(repository.IndexTextSession)
	if !ok || !codeBlameAvailable(document) || document.diskPath != "" || a.code.documents[document.path] != document {
		return
	}
	document.diffBaseToken++
	token, generation := document.diffBaseToken, a.generation
	state, path := document.state, document.path
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		text, err := reader.IndexText(ctx, path)
		decoded, _ := textencoding.Decode([]byte(text))
		text = string(decoded)
		a.update(func() {
			if token != document.diffBaseToken || generation != a.generation || document.state != state {
				return
			}
			if err != nil || len(text) > codeDiffBaseLimit {
				if state.DiffBase != nil {
					state.DiffBase = nil
					state.Refresh()
				}
				return
			}
			if state.DiffBase != nil && state.DiffBase.String() == text {
				return
			}
			state.DiffBase = editor.NewBuffer(text)
			state.Refresh()
		})
	}()
}
