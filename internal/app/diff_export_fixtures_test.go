package app

import (
	"github.com/egoist/mygo"
	"testing"
)

// saveDialog is a stubbed desktop dialog: it records what it was asked and
// answers with the path the test chose.
type saveDialog struct {
	opts mygo.SaveDialogOptions
	path string
	err  error
	done chan struct{}
}

// stubSaveDialog replaces chooseSavePath for one test and puts the desktop's
// own back afterwards.
func stubSaveDialog(t *testing.T, dialog *saveDialog) {
	t.Helper()
	restore := chooseSavePath
	chooseSavePath = func(opts mygo.SaveDialogOptions) (string, error) {
		dialog.opts = opts
		close(dialog.done)
		return dialog.path, dialog.err
	}
	t.Cleanup(func() { chooseSavePath = restore })
}
