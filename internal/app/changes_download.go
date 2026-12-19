package app

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type changesPatchSession interface {
	ChangesPatch(context.Context, repository.ChangesSide, io.Writer, ...repository.File) error
}

// downloadMenu offers the uncommitted changes as patch files.
func (a *app) downloadMenu(menu *ui.Menu) {
	_, able := a.session.(changesPatchSession)
	staged, unstaged := hasStagedFiles(a.snapshot.Files), hasUnstagedFiles(a.snapshot.Files)
	menu.Submenu(tr("Download"), func(sub *ui.Menu) {
		sub.Item(tr("Staged changes as patch")).Disabled(!staged).
			OnClick(handler(func() { a.downloadChanges("staged", repository.StagedSide) }))
		sub.Item(tr("Unstaged changes as patch")).Disabled(!unstaged).
			OnClick(handler(func() { a.downloadChanges("changes", repository.UnstagedSide) }))
		sub.Item(tr("All staged and unstaged changes as patch")).Disabled(!staged && !unstaged).
			OnClick(handler(func() { a.downloadChanges("all-changes", repository.BothSides) }))
	}).Disabled(!able)
}

// downloadFileChanges saves one file's change on the side of its row.
func (a *app) downloadFileChanges(file repository.File, staged bool) {
	side := repository.UnstagedSide
	if staged {
		side = repository.StagedSide
	}
	a.downloadChanges(filepath.Base(file.Path), side, file)
}

// downloadChanges asks where to save and writes that side there, of the files
// named or of all of them.
func (a *app) downloadChanges(name string, side repository.ChangesSide, only ...repository.File) {
	patcher, ok := a.session.(changesPatchSession)
	if !ok {
		return
	}
	a.downloadPatchTo(name, func(ctx context.Context, target string) error {
		return writeFileWhole(target, func(to io.Writer) error {
			return patcher.ChangesPatch(ctx, side, to, only...)
		})
	})
}

// writeFileWhole writes target through a file beside it, so that a failure
// leaves neither half a file nor less than was there.
func writeFileWhole(target string, write func(io.Writer) error) error {
	temp, err := os.CreateTemp(filepath.Dir(target), ".patch-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = write(temp)
	if err == nil {
		err = temp.Chmod(0o644)
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), target)
}
