package app

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/FleetingEcho/flit"
)

const (
	// codeIndexUnaskedFiles is how many files a repository may have to be
	// indexed without asking. A plain folder's limit is plainFileLimit.
	codeIndexUnaskedFiles = 200_000
	// wholeFolderLimit bounds the list of a folder the user has indexed whole.
	wholeFolderLimit = 2_000_000
)

// codeFilesPartial says the Explorer lists only a part of the folder.
func (a *app) codeFilesPartial() bool { return a.code.filesTruncated || a.code.lazy }

// codeIndexHeld says the folder has so many files that it is indexed only when
// the user asks. The yes holds until the folder is closed.
func (a *app) codeIndexHeld() bool {
	return (a.codeFilesPartial() || a.code.filesMany) && (!a.code.indexWhole || a.location.IsRemote())
}

// searchableFiles are those a search of the folder covers.
func (a *app) searchableFiles() []string {
	if a.codeFilesPartial() && a.code.wholeFiles != nil {
		return a.code.wholeFiles
	}
	return a.code.files
}

func (a *app) confirmIndexLargeFolder() {
	a.askConfirm(confirmRequest{
		title:        "Index this large folder?",
		message:      "All files in this folder are read in the background. That can take a while and use a lot of disk space. You can stop it at any time from the index button, and clear the cache in Settings → Cache.",
		confirmLabel: "Index anyway",
		run:          a.indexLargeFolder,
	})
}

func (a *app) indexLargeFolder() {
	a.code.indexWhole = true
	if !a.flitCodeSearchEnabled() {
		a.enableFlit()
	}
	a.startCodeSearchIndexAgain()
}

// wholeFolderFailed ends a build whose folder could not be listed.
func (a *app) wholeFolderFailed(token uint64, err error) {
	a.updateChanged(func() bool {
		if token != a.code.searchIndex.token {
			return false
		}
		a.resetCodeSearchIndex()
		a.code.indexWhole = false
		a.notify("error", "Could not index the folder", safeError(err))
		return true
	})
}

// listWholeFolder lists every file under root that search covers. It leaves out
// what cannot be read, links, and the folders nobody searches.
func listWholeFolder(ctx context.Context, root string, excluded []string, skipNames bool, limit int) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if full == root {
			return err
		}
		relative, relErr := filepath.Rel(root, full)
		name := filepath.ToSlash(relative)
		if err != nil || relErr != nil || !validCodeRelativePath(name) {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if strings.EqualFold(entry.Name(), ".git") || flit.DirectoryExcluded(name+"/x", excluded) ||
				skipNames && slices.Contains(smartSkipFolderNames, entry.Name()) {
				return fs.SkipDir
			}
			if info, err := entry.Info(); err != nil || isPlainFolderMountPoint(info) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if len(files) == limit {
			return fmt.Errorf("the folder has more than %d files", limit)
		}
		files = append(files, name)
		return nil
	})
	return files, err
}
