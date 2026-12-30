package app

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/flit"
)

// A plain folder with more files than plainFileLimit is listed as its folders
// are opened. The filter and the command palette find the others too: the names
// of all files are read when one of them is first used, and let go of after.

const (
	// folderNamesFresh is how long the names are used before they are read
	// again, behind the ones on screen.
	folderNamesFresh = 15 * time.Second
	// folderNamesKept is how long they stay in memory after their last use.
	folderNamesKept = time.Minute
)

// folderNames are the files of the whole folder, sorted.
type folderNames struct {
	paths []string
	// read is when they were, and used when something last asked for them.
	read, used time.Time
	loading    bool
	token      uint64
	// found are paths with the files of opened folders, which may be excluded
	// ones, as of version of the file list.
	found   []string
	version uint64
}

// namesWholeFolder says the files that are not listed can be found by name. A
// home folder or a drive is too much to walk, and holds folders the system asks
// about.
func (a *app) namesWholeFolder() bool {
	return a.code.lazy && a.code.filesTruncated && !listsLazily(a.snapshot.Root)
}

// filesByName are the files a name is looked for in. It starts reading the
// names of the whole folder where that is due; until then they are those known.
func (a *app) filesByName() []string {
	if !a.code.lazy {
		return a.code.files
	}
	names := &a.code.names
	if a.namesWholeFolder() {
		names.used = time.Now()
		if !names.loading && time.Since(names.read) > folderNamesFresh {
			a.readFolderNames()
		}
	}
	if names.found != nil && names.version == a.code.filesVersion {
		return names.found
	}
	base := names.paths
	if base == nil {
		base = a.code.files
	}
	if len(a.code.ignoredFiles) > 0 {
		base = slices.Concat(base, a.code.ignoredFiles)
		slices.Sort(base)
		base = slices.Compact(base)
	}
	names.found, names.version = base, a.code.filesVersion
	return base
}

func (a *app) readFolderNames() {
	names := &a.code.names
	names.loading = true
	names.token++
	token, root, generation := names.token, a.snapshot.Root, a.generation
	excluded := flit.NormalizeExcludedDirectories(a.settings.SearchExcludedDirectories)
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		paths := listFolderNames(ctx, root, excluded, wholeFolderLimit)
		a.updateChanged(func() bool {
			names := &a.code.names
			if token != names.token || generation != a.generation || root != a.snapshot.Root {
				return false
			}
			names.loading, names.read = false, time.Now()
			if ctx.Err() != nil {
				return false
			}
			if names.paths == nil || !slices.Equal(names.paths, paths) {
				if names.paths = paths; paths == nil {
					names.paths = []string{}
				}
				a.code.namesChanged()
			}
			a.dropFolderNamesLater(token)
			return true
		})
	}()
}

// namesChanged has the filter and the palette look again.
func (s *codeState) namesChanged() {
	s.filesVersion++
	s.paletteFiles, s.paletteHistoryFiles = paletteFileMatches{}, paletteFileMatches{}
	if strings.TrimSpace(s.filter) != "" {
		s.treeDirty = true
	}
}

func (a *app) dropFolderNamesLater(token uint64) {
	safeAfterFunc(folderNamesKept, func() {
		a.updateChanged(func() bool {
			names := &a.code.names
			if token != names.token || names.loading {
				return false
			}
			if strings.TrimSpace(a.code.filter) != "" || time.Since(names.used) < folderNamesKept {
				a.dropFolderNamesLater(token)
				return false
			}
			a.forgetFolderNames()
			return false
		})
	})
}

func (a *app) forgetFolderNames() {
	a.code.names = folderNames{token: a.code.names.token + 1}
	a.code.filterCache = codeFilterCache{seq: a.code.filterCache.seq + 1}
	a.code.paletteFiles = paletteFileMatches{}
}

// listFolderNames lists the files under root by reading several folders at
// once, up to about limit. It asks nothing of a file but its name and kind. It
// leaves out what cannot be read, links, and excluded folders.
func listFolderNames(ctx context.Context, root string, excluded []string, limit int) []string {
	var lock sync.Mutex
	wake := sync.NewCond(&lock)
	folders, reading := []string{""}, 0
	var all []string
	var wait sync.WaitGroup
	for range min(8, max(2, runtime.NumCPU())) {
		wait.Go(func() {
			defer recoverBackgroundLog()
			lock.Lock()
			defer lock.Unlock()
			for {
				for len(folders) == 0 && reading > 0 {
					wake.Wait()
				}
				if len(folders) == 0 || len(all) >= limit || ctx.Err() != nil {
					wake.Broadcast()
					return
				}
				folder := folders[len(folders)-1]
				folders = folders[:len(folders)-1]
				reading++
				lock.Unlock()
				files, below := readFolderNames(root, folder, excluded, limit)
				lock.Lock()
				reading--
				all = append(all, files...)
				folders = append(folders, below...)
				wake.Broadcast()
			}
		})
	}
	wait.Wait()
	slices.Sort(all)
	return all[:min(len(all), limit)]
}

func readFolderNames(root, folder string, excluded []string, limit int) (files, folders []string) {
	opened, err := os.Open(filepath.Join(root, filepath.FromSlash(folder)))
	if err != nil {
		return nil, nil
	}
	defer opened.Close()
	entries, _ := opened.ReadDir(limit)
	for _, entry := range entries {
		name := entry.Name()
		if folder != "" {
			name = folder + "/" + name
		}
		if !validCodeRelativePath(entry.Name()) {
			continue
		}
		if entry.Type().IsRegular() {
			files = append(files, name)
		} else if entry.IsDir() && !strings.EqualFold(entry.Name(), ".git") && !flit.DirectoryExcluded(name+"/x", excluded) && !isMountPoint(entry) {
			folders = append(folders, name)
		}
	}
	return files, folders
}

func isMountPoint(entry fs.DirEntry) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	info, err := entry.Info()
	return err != nil || isPlainFolderMountPoint(info)
}

// nameSearchNote says what the filter covers while that is not all.
func (a *app) nameSearchNote() string {
	switch {
	case !a.namesWholeFolder():
		return tr("Only files in the folders you opened are found")
	case a.code.names.loading && a.code.names.paths == nil:
		return tr("Looking through the whole folder…")
	}
	return ""
}
