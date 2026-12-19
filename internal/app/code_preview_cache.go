package app

import "slices"

const (
	maxCachedCodePreviews     = 8
	maxCachedCodePreviewBytes = 16 << 20
)

func (a *app) forgetCachedCodePreview(document *codeDocument) {
	if i := slices.Index(a.code.cachedPreviews, document); i >= 0 {
		a.code.cachedPreviews = slices.Delete(a.code.cachedPreviews, i, i+1)
	}
}

// trimCodePreviewCache keeps the most recent detached previews whose source
// and image pixels fit the budget. Open tabs and edits own their own buffers.
// A detached read that finishes later is checked against the same budget.
func (a *app) trimCodePreviewCache() {
	var count int
	var bytes int64
	for i := len(a.code.cachedPreviews) - 1; i >= 0; i-- {
		document := a.code.cachedPreviews[i]
		// A column may still show a file that another one's preview let go.
		if a.code.documents[document.path] != document || a.code.tabColumn(document.path) >= 0 {
			a.forgetCachedCodePreview(document)
			continue
		}
		if codeDocumentModified(document) || document.remoteSave.running || document.remoteSave.pending || document.formatting {
			continue
		}
		size := codePreviewBytes(document)
		if count == maxCachedCodePreviews || size > maxCachedCodePreviewBytes-bytes {
			a.removeCodeDocument(document.path)
			continue
		}
		count++
		bytes += size
	}
}

func codePreviewBytes(document *codeDocument) int64 {
	var bytes int64
	if document.state != nil && document.state.Buffer != nil {
		bytes = int64(document.state.Buffer.Len())
	}
	if preview := document.imagePreview; preview != nil && preview.bitmap != nil {
		w, h := preview.bitmap.Size()
		bytes += 4 * int64(w) * int64(h)
	}
	return bytes
}
