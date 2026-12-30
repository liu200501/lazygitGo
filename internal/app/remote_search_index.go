package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/flit/flitindex"
	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// The search index of an SSH workspace is kept on this computer. The files are
// downloaded once as a compressed stream; every search first asks the host for
// their sizes and times and downloads only what changed. Nothing is installed
// on the host. The files the index picks are fetched and matched here, by
// searchRemoteWorkspaceFiles.

const (
	remoteIndexVersion  = 3
	remoteIndexBase     = "base.flit"
	remoteIndexManifest = "manifest.gob"
	// remoteIndexSample is how much content the builder is tuned on.
	remoteIndexSample = 8 << 20
	// remoteIndexOverlayMin is how many changed files are always patched in
	// before a large enough share of them calls for a new index.
	remoteIndexOverlayMin = 1000
)

// remoteStatScript prints "size mtime ctime name" for each NUL-ended name on
// its input, with GNU or BSD stat.
const remoteStatScript = `if stat -c %s . >/dev/null 2>&1; then xargs -0 stat -c '%s %.Y %.Z %n' 2>/dev/null
else xargs -0 stat -f '%z %Fm %Fc %N' 2>/dev/null; fi
true`

// remoteTarScript packs the files named on its input, each ended by NUL. The
// tar of BusyBox, as in Alpine, only takes one name per line; no name here
// holds a line break.
const remoteTarScript = `if tar --help </dev/null 2>&1 | grep -q BusyBox; then tr '\000' '\n' | tar -czf - -T -
else exec tar -czf - --null -T -; fi`

type remoteIndexFile struct {
	Size  int64
	Stamp string
	// Changed files are not in the base index; Trigrams stands in for them.
	Changed  bool
	Trigrams []uint32
	// Binary files have no text to find. They are kept, unindexed, so that a
	// search does not take them for new ones and read them.
	Binary bool
}

type remoteIndexData struct {
	Version int
	// Excluded are the folders left out. An index made for another list is built
	// again.
	Excluded []string
	// Large names the files too big for a search to read, with their sizes.
	Large map[string]int64
	Files map[string]remoteIndexFile
}

// remoteSearchIndex is one SSH workspace's index. mu is held while it is
// built, synced or asked.
type remoteSearchIndex struct {
	mu        sync.Mutex
	directory string
	base      *flitindex.Index
	data      remoteIndexData
	contents  remoteContents
}

// remoteSearchIndexDirectory keys the cache by the workspace's ssh:// address,
// which is also what the history cards hold, so cleanup finds it.
func remoteSearchIndexDirectory(cacheDir, location string) string {
	if cacheDir == "" || location == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(location))
	return filepath.Join(cacheDir, codeSearchCacheDirName, hex.EncodeToString(digest[:16]))
}

// open loads the index a previous session left, if any.
func (x *remoteSearchIndex) open() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.base != nil {
		return true
	}
	encoded, err := os.ReadFile(filepath.Join(x.directory, remoteIndexManifest))
	if err != nil {
		return false
	}
	var data remoteIndexData
	if gob.NewDecoder(bytes.NewReader(encoded)).Decode(&data) != nil || data.Version != remoteIndexVersion {
		return false
	}
	base, err := flitindex.Open(filepath.Join(x.directory, remoteIndexBase))
	if err != nil {
		return false
	}
	for name, file := range data.Files {
		if file.Changed {
			base.Apply(name, file.Trigrams)
		}
	}
	x.base, x.data = base, data
	return true
}

func (x *remoteSearchIndex) close() {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.base != nil {
		x.base.Close()
		x.base = nil
	}
}

func (x *remoteSearchIndex) info() (documents int, size int64) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if info, err := os.Stat(filepath.Join(x.directory, remoteIndexBase)); err == nil {
		size = info.Size()
	}
	for _, file := range x.data.Files {
		if !file.Binary {
			documents++
		}
	}
	return documents, size
}

// largeFiles lists the files too big to search, as the local index does.
func (x *remoteSearchIndex) largeFiles() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	files := map[string]flit.File{}
	for name, size := range x.data.Large {
		files[name] = flit.File{Present: true, Size: size}
	}
	return codeSearchLargeFileNames(flit.OversizedFiles(files))
}

// statRemoteFiles asks the host, in one command, about every path the index
// could hold. A path it cannot stat is left out, and so is one too big to
// search, which is put in large when that is not nil.
func statRemoteFiles(ctx context.Context, client remoteWorkspaceClient, root string, paths []string, large map[string]int64) (map[string]remoteIndexFile, error) {
	var input, output, problems bytes.Buffer
	for _, name := range paths {
		if !strings.ContainsAny(name, "\n\x00") && !flit.BinaryExtension(name) {
			input.WriteString("./" + name + "\x00")
		}
	}
	found := map[string]remoteIndexFile{}
	if input.Len() == 0 {
		return found, nil
	}
	if _, err := client.RunStreaming(ctx, sshworkspace.ExecOptions{Dir: root, Stdin: &input, Stdout: &output, Stderr: &problems},
		"sh", "-c", remoteStatScript); err != nil {
		return nil, fmt.Errorf("read remote file times: %w", err)
	}
	for line := range strings.SplitSeq(output.String(), "\n") {
		parts := strings.SplitN(line, " ", 4)
		if len(parts) != 4 {
			continue
		}
		size, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			continue
		}
		if size > flit.MaxFileSize {
			if large != nil {
				large[strings.TrimPrefix(parts[3], "./")] = size
			}
			continue
		}
		found[strings.TrimPrefix(parts[3], "./")] = remoteIndexFile{Size: size, Stamp: parts[1] + " " + parts[2]}
	}
	return found, nil
}

// downloadRemoteFiles hands each named file to add, from one tar stream. A
// file that vanished or could not be read is simply not handed over.
func downloadRemoteFiles(ctx context.Context, client remoteWorkspaceClient, root string, names []string, add func(string, []byte) error) error {
	if len(names) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var input bytes.Buffer
	for _, name := range names {
		input.WriteString("./" + name + "\x00")
	}
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	go func() {
		defer recoverBackgroundLog()
		result, err := client.RunStreaming(ctx, sshworkspace.ExecOptions{Dir: root, Stdin: &input, Stdout: writer, Stderr: io.Discard},
			"sh", "-c", remoteTarScript)
		// tar answers 1 or 2 for files that changed or vanished meanwhile.
		if result.ExitCode == 1 || result.ExitCode == 2 {
			err = nil
		}
		writer.CloseWithError(err)
		done <- err
	}()
	// tar sends a file with two names once.
	var linked []string
	read := func() error {
		unzipped, err := gzip.NewReader(reader)
		if err != nil {
			return err
		}
		// BSD tar pads the compressed stream with zeros, which are not
		// another gzip member.
		unzipped.Multistream(false)
		archive := tar.NewReader(unzipped)
		for {
			header, err := archive.Next()
			if errors.Is(err, io.EOF) {
				// Drain the padding, so the command can end.
				if _, err = io.Copy(io.Discard, unzipped); err != nil {
					return err
				}
				_, err = io.Copy(io.Discard, reader)
				return err
			}
			if err != nil {
				return err
			}
			name := strings.TrimPrefix(header.Name, "./")
			if header.Typeflag == tar.TypeLink {
				linked = append(linked, name)
				continue
			}
			if header.Typeflag != tar.TypeReg || header.Size > flit.MaxFileSize {
				continue
			}
			content, err := io.ReadAll(archive)
			if err != nil {
				return err
			}
			if err := add(name, content); err != nil {
				return err
			}
		}
	}
	err := read()
	if err != nil {
		cancel()
	}
	reader.CloseWithError(err)
	if runErr := <-done; err == nil {
		err = runErr
	}
	if err != nil {
		return fmt.Errorf("download remote files: %w", err)
	}
	for _, name := range linked {
		if ctx.Err() != nil {
			break
		}
		if content, ok := readRemoteSearchFile(client, root, name); ok {
			if err := add(name, content); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

// build downloads everything and publishes a new base index.
func (x *remoteSearchIndex) build(ctx context.Context, client remoteWorkspaceClient, root string, paths, excluded []string, limit int64) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	large := map[string]int64{}
	found, err := statRemoteFiles(ctx, client, root, flit.FilterPaths(paths, flit.Options{ExcludedDirectories: excluded}), large)
	if err != nil {
		return err
	}
	var total int64
	names := make([]string, 0, len(found))
	for name, file := range found {
		total += file.Size
		names = append(names, name)
	}
	if total > limit {
		return flit.ErrSourceBudget
	}
	slices.Sort(names)

	if err := os.MkdirAll(x.directory, 0o700); err != nil {
		return err
	}
	// A build cut short, as by closing the app, leaves its scratch files.
	if stale, err := filepath.Glob(filepath.Join(x.directory, "flit-build-*")); err == nil {
		for _, name := range stale {
			_ = os.RemoveAll(name)
		}
	}
	builder := flitindex.NewBuilder(flitindex.Options{TempDir: x.directory})
	type document struct {
		name    string
		content []byte
	}
	var sample []document
	sampled, training := 0, true
	files := map[string]remoteIndexFile{}
	train := func() error {
		training = false
		for _, held := range sample {
			if err := builder.Add(held.name, held.content); err != nil {
				return err
			}
		}
		sample = nil
		return nil
	}
	err = downloadRemoteFiles(ctx, client, root, names, func(name string, content []byte) error {
		file, ok := found[name]
		// The builder cannot index under three bytes; such a file stays
		// unknown, so every search reads it.
		if !ok || len(content) < 3 {
			return nil
		}
		text, _ := textencoding.Decode(content)
		if bytes.IndexByte(text, 0) >= 0 {
			file.Binary = true
			files[name] = file
			return nil
		}
		content = text
		files[name] = file
		if !training {
			return builder.Add(name, content)
		}
		builder.Train(content)
		sample = append(sample, document{name, content})
		if sampled += len(content); sampled >= remoteIndexSample {
			return train()
		}
		return nil
	})
	if err == nil {
		err = train()
	}
	if err != nil {
		builder.Abort()
		return err
	}
	if x.base != nil {
		x.base.Close()
		x.base = nil
	}
	// The old manifest must not describe the new base if the app ends between
	// the two writes.
	if err := os.Remove(filepath.Join(x.directory, remoteIndexManifest)); err != nil && !errors.Is(err, os.ErrNotExist) {
		builder.Abort()
		return err
	}
	if err := writeRemoteIndexFile(x.directory, remoteIndexBase, func(w io.Writer) error {
		_, err := builder.WriteTo(w)
		return err
	}); err != nil {
		return err
	}
	x.data = remoteIndexData{Version: remoteIndexVersion, Excluded: excluded, Large: large, Files: files}
	if err := x.save(); err != nil {
		return err
	}
	x.base, err = flitindex.Open(filepath.Join(x.directory, remoteIndexBase))
	return err
}

func (x *remoteSearchIndex) save() error {
	var encoded bytes.Buffer
	if err := gob.NewEncoder(&encoded).Encode(x.data); err != nil {
		return err
	}
	return writeRemoteIndexFile(x.directory, remoteIndexManifest, func(w io.Writer) error {
		_, err := w.Write(encoded.Bytes())
		return err
	})
}

// writeRemoteIndexFile replaces a cache file, readable by this user only: it
// is derived from the host's source.
func writeRemoteIndexFile(directory, name string, write func(io.Writer) error) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = write(file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(directory, name))
}

// narrow drops the paths that cannot match, after bringing the index up to
// date. ok is false when the index cannot help and every path must be read.
// rebuild says so much changed that a new index is due.
func (x *remoteSearchIndex) narrow(ctx context.Context, client remoteWorkspaceClient, root string, paths []string, options flit.Options) (kept []string, ok, rebuild bool) {
	if !x.mu.TryLock() {
		return paths, false, false
	}
	defer x.mu.Unlock()
	if x.base == nil {
		return paths, false, false
	}
	// Skip the round trip for a query the index cannot narrow.
	if _, err := flit.Candidates(ctx, x.base, options); errors.Is(err, flit.ErrUnselective) {
		return paths, false, false
	}
	found, err := statRemoteFiles(ctx, client, root, paths, nil)
	if err != nil {
		return paths, false, false
	}
	var changed []string
	for name, file := range found {
		if known, exists := x.data.Files[name]; (!exists && file.Size >= 3) || (exists && known.Stamp != file.Stamp) {
			changed = append(changed, name)
		}
	}
	overlay := x.base.Overlay() + len(changed)
	if overlay > max(remoteIndexOverlayMin, len(x.data.Files)/10) {
		return paths, false, true
	}
	if len(changed) > 0 {
		slices.Sort(changed)
		err = downloadRemoteFiles(ctx, client, root, changed, func(name string, content []byte) error {
			file, exists := found[name]
			if !exists {
				return nil
			}
			file.Changed = true
			text, _ := textencoding.Decode(content)
			if bytes.IndexByte(text, 0) >= 0 {
				file.Binary = true
			} else {
				file.Trigrams = flitindex.Prepare(text)
			}
			x.base.Apply(name, file.Trigrams)
			x.data.Files[name] = file
			return nil
		})
		if err != nil {
			return paths, false, false
		}
		// A failed save only means the same files are fetched again later.
		_ = x.save()
	}
	candidates, err := flit.Candidates(ctx, x.base, options)
	if err != nil {
		// A damaged base is built again.
		return paths, false, errors.Is(err, flitindex.ErrCorrupt)
	}
	for _, name := range paths {
		file, known := x.data.Files[name]
		current, exists := found[name]
		if _, big := x.data.Large[name]; big && !exists {
			continue
		}
		// Whatever the index does not hold as it is now gets read.
		if !known || !exists || current.Stamp != file.Stamp || candidates[name] {
			kept = append(kept, name)
		}
	}
	return kept, true, false
}

// ensureRemoteSearchIndex opens the SSH workspace's index, or builds it in the
// background. Searches read every file until it is ready.
func (a *app) ensureRemoteSearchIndex() {
	state := &a.code.searchIndex
	if !a.code.filesLoaded || a.code.filesTruncated || state.busy || a.codeSearchIndexStopped() ||
		state.status == flit.StatusReady || state.status == flit.StatusUnavailable || state.err != "" {
		return
	}
	client, err := a.remoteWorkspaceClient()
	directory := remoteSearchIndexDirectory(a.pathCache, a.location.String())
	if err != nil || directory == "" {
		return
	}
	if state.remote == nil {
		state.remote = &remoteSearchIndex{directory: directory}
	}
	index, rebuild := state.remote, state.compact
	state.compact = false
	state.busy, state.status = true, flit.StatusChecking
	_, saved := os.Stat(filepath.Join(directory, remoteIndexManifest))
	state.opening = saved == nil && !rebuild
	state.token++
	token, root := state.token, a.snapshot.Root
	paths := slices.Clone(a.code.files)
	excluded := a.searchExclusions()
	limit := flit.SourceLimit()
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel
	go func() {
		defer a.recoverBackground()
		var err error
		if rebuild || !index.open() || !index.covers(excluded) {
			// The saved index will not do, so this is indexing after all.
			a.updateChanged(func() bool {
				if token != a.code.searchIndex.token {
					return false
				}
				a.code.searchIndex.opening = false
				return a.workspaceTab == sectionCode
			})
			releaseSlot, ok := flit.AcquireBuildSlot(ctx)
			if !ok {
				err = context.Canceled
			} else if release, ok := flit.LeaseBuild(); !ok {
				releaseSlot()
				err = context.Canceled
			} else {
				err = index.build(ctx, client, root, paths, excluded, limit)
				release()
				releaseSlot()
				debug.FreeOSMemory()
			}
		}
		documents, size := index.info()
		large := index.largeFiles()
		a.updateChanged(func() bool {
			current := &a.code.searchIndex
			if token != current.token {
				return false
			}
			current.busy, current.cancel, current.opening = false, nil, false
			current.documents, current.bytes, current.oversized = documents, size, large
			switch {
			case err == nil:
				current.status = flit.StatusReady
			case errors.Is(err, flit.ErrSourceBudget):
				current.status = flit.StatusUnavailable
			default:
				current.status = flit.StatusMissing
				if ctx.Err() == nil {
					current.err = safeError(err)
				}
			}
			// A search asked for while the index was being built runs now.
			if err == nil && a.code.searchNotice != "" && a.code.searchBuffersOnly && a.code.searchSubmitted != "" && !a.code.searchReplaceRunning {
				a.beginCodeSearch()
			}
			return a.workspaceTab == sectionCode
		})
	}()
}

// covers reports whether the index was built leaving out these folders.
func (x *remoteSearchIndex) covers(excluded []string) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Equal(x.data.Excluded, excluded)
}

// reindexRemoteExclusions applies an edited list of excluded folders to an SSH
// workspace's index, stopping a build made for the old list.
func (a *app) reindexRemoteExclusions() {
	state := &a.code.searchIndex
	if !a.code.searchIndexWanted {
		return
	}
	if state.busy {
		if state.cancel != nil {
			state.cancel()
		}
		state.token++
		state.busy, state.cancel, state.opening = false, nil, false
	}
	state.status, state.err = flit.StatusStale, ""
	a.ensureRemoteSearchIndex()
}

// rebuildRemoteSearchIndex makes a new index after too much changed.
func (a *app) rebuildRemoteSearchIndex() {
	state := &a.code.searchIndex
	if state.busy {
		return
	}
	state.status, state.compact, state.err = flit.StatusStale, true, ""
	a.ensureRemoteSearchIndex()
}

// retryRemoteSearchIndex is the index button's way to start or try again.
func (a *app) retryRemoteSearchIndex() {
	a.code.searchIndexWanted = true
	a.code.searchIndex.err, a.code.searchIndex.status = "", flit.StatusMissing
	if !a.code.filesLoaded {
		a.requestCodeFiles()
		return
	}
	a.ensureRemoteSearchIndex()
}
