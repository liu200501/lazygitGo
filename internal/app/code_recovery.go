package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

const codeRecoveryVersion = 2

type codeRecoveryEntry struct {
	Path    string         `json:"path"`
	Stamp   localFileStamp `json:"stamp"`
	Content []byte         `json:"content"`
	// Language is the one chosen for the file, "" to go by its name.
	Language string `json:"language,omitempty"`
}

type codeRecoveryFile struct {
	Version int                 `json:"version"`
	Root    string              `json:"root"`
	Entries []codeRecoveryEntry `json:"entries"`
}

type codeRecoveryDocumentInput struct {
	document *codeDocument
	state    *editor.State
	path     string
	stamp    localFileStamp
	version  uint64
	language string
}

type codeRecoveryWriteGate struct {
	mu     sync.Mutex
	latest uint64
	refs   uint64
}

type codeRecoveryWritePermit struct {
	filename string
	gate     *codeRecoveryWriteGate
	sequence uint64
}

type codeRecoveryWriteCoordinator struct {
	mu    sync.Mutex
	gates map[string]*codeRecoveryWriteGate
}

func (c *codeRecoveryWriteCoordinator) next(filename string) codeRecoveryWritePermit {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gates == nil {
		c.gates = make(map[string]*codeRecoveryWriteGate)
	}
	gate := c.gates[filename]
	if gate == nil {
		gate = &codeRecoveryWriteGate{}
		c.gates[filename] = gate
	}
	gate.latest++
	gate.refs++
	return codeRecoveryWritePermit{filename: filename, gate: gate, sequence: gate.latest}
}

func (c *codeRecoveryWriteCoordinator) write(permit codeRecoveryWritePermit, recovery codeRecoveryFile) error {
	defer c.release(permit)
	permit.gate.mu.Lock()
	defer permit.gate.mu.Unlock()
	c.mu.Lock()
	current := permit.gate.latest == permit.sequence
	c.mu.Unlock()
	if !current {
		return nil
	}
	return codeRecoveryWriter(permit.filename, recovery)
}

func (c *codeRecoveryWriteCoordinator) release(permit codeRecoveryWritePermit) {
	c.mu.Lock()
	defer c.mu.Unlock()
	permit.gate.refs--
	if permit.gate.refs == 0 && c.gates[permit.filename] == permit.gate {
		delete(c.gates, permit.filename)
	}
}

// localDataRoot names the workspace in what is kept about it on this computer:
// its folder, or with its host for one reached over SSH, so that a folder of
// the same name here or on another host is not taken for it.
func (a *app) localDataRoot() string {
	root := a.snapshot.Root
	if root == "" || !a.location.IsRemote() {
		return root
	}
	return workspace.Location{Kind: a.location.Kind, ProfileID: a.location.ProfileID, Root: root}.String()
}

func codeRecoveryPath(dataDir, root string) string {
	if dataDir == "" || root == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(filepath.Clean(root)))
	return filepath.Join(dataDir, "editor-recovery", hex.EncodeToString(digest[:])+".json")
}

func readCodeRecovery(filename, root string) (codeRecoveryFile, error) {
	content, err := os.ReadFile(filename)
	if errors.Is(err, os.ErrNotExist) {
		return codeRecoveryFile{}, nil
	}
	if err != nil {
		return codeRecoveryFile{}, err
	}
	var recovery codeRecoveryFile
	if err := json.Unmarshal(content, &recovery); err != nil {
		return codeRecoveryFile{}, err
	}
	if recovery.Version != codeRecoveryVersion || filepath.Clean(recovery.Root) != filepath.Clean(root) {
		return codeRecoveryFile{}, errors.New("editor recovery belongs to a different workspace or version")
	}
	return recovery, nil
}

var codeRecoveryWriter = writeCodeRecovery

func writeCodeRecovery(filename string, recovery codeRecoveryFile) error {
	if len(recovery.Entries) == 0 {
		if err := os.Remove(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		return err
	}
	content, err := json.Marshal(recovery)
	if err != nil {
		return err
	}
	return mygo.WriteFileSafely(filename, func(w io.Writer) error {
		_, err := w.Write(content)
		return err
	})
}

// codeRecoverable says a buffer holds work that a crash would lose, and that
// recovery can put back: over a file as it was read, or as a new one.
func codeRecoverable(document *codeDocument) bool {
	return codeDocumentModified(document) && (document.localStampKnown || document.remoteStampKnown || isUntitledCodePath(document.path)) &&
		!codeRecoveryDiscarded(document)
}

func (a *app) restoreUntitledCodeFile(entry codeRecoveryEntry) {
	if a.code.documents[entry.Path] != nil || len(entry.Content) == 0 {
		return
	}
	document := a.openUntitledCodeDocument(entry.Path)
	document.state.Buffer.Edit(editor.Edit{Text: string(entry.Content)})
	a.setCodeDocumentLanguage(document, entry.Language)
}

// codeRecoveryInputChanged compares inexpensive document metadata on every
// frame. Buffer contents and recovery JSON are materialized only after this
// revision changes, not whenever a cursor, hover, or repaint rebuilds the UI.
func (a *app) codeRecoveryInputChanged() bool {
	inputs := make([]codeRecoveryDocumentInput, 0, len(a.code.documents))
	for _, document := range a.code.documents {
		if !codeRecoverable(document) {
			continue
		}
		inputs = append(inputs, codeRecoveryDocumentInput{
			document: document, state: document.state, path: document.path,
			stamp: document.localStamp, version: document.state.Buffer.Version(), language: document.language,
		})
	}
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].path < inputs[j].path })
	if a.code.recoveryInputValid && a.code.recoveryInputEntries == a.code.recoveryEntriesSeq &&
		slices.Equal(a.code.recoveryInput, inputs) {
		return false
	}
	a.code.recoveryInput = inputs
	a.code.recoveryInputEntries = a.code.recoveryEntriesSeq
	a.code.recoveryInputValid = true
	return true
}

// syncCodeRecovery snapshots dirty buffers after a short quiet period. The
// recovery file contains app-owned copies only; restoring never writes the
// workspace and only proceeds while the on-disk bytes still match the base.
func (a *app) syncCodeRecovery() {
	root := a.localDataRoot()
	filename := codeRecoveryPath(a.dataDir(), root)
	if filename == "" {
		return
	}
	if a.code.recoveryRoot != root {
		a.code.recoveryRoot = root
		a.code.recoveryLoaded = false
		a.code.recoveryInputValid = false
		a.code.recoverySeq++
		sequence := a.code.recoverySeq
		generation := a.generation
		go func() {
			defer a.recoverBackground()
			recovery, err := readCodeRecovery(filename, root)
			a.updateChanged(func() bool {
				if generation != a.generation || root != a.localDataRoot() || sequence != a.code.recoverySeq {
					return false
				}
				if err != nil {
					a.notify("warning", tr("Could not read editor recovery"), safeError(err))
					return true
				}
				a.code.recoveryLoaded = true
				a.code.recoveryEntries = make(map[string]codeRecoveryEntry, len(recovery.Entries))
				a.code.recoveryEntriesSeq++
				a.code.recoveryInputValid = false
				for _, entry := range recovery.Entries {
					switch {
					case isUntitledCodePath(entry.Path):
						// A new file has nothing on disk to wait for.
						a.restoreUntitledCodeFile(entry)
					case isExternalCodePath(entry.Path):
						a.code.recoveryEntries[entry.Path] = entry
						a.openCodeDocumentLocation(entry.Path, codePathLabel(entry.Path), false, 0, 0, true)
					case validCodeManagedPath(entry.Path):
						a.code.recoveryEntries[entry.Path] = entry
						a.openPinnedCodeFile(entry.Path, 0)
					}
				}
				return len(recovery.Entries) > 0
			})
		}()
		return
	}
	if !a.code.recoveryLoaded || !a.codeRecoveryInputChanged() {
		return
	}
	entries := make([]codeRecoveryEntry, 0, len(a.code.documents))
	seen := make(map[string]bool, len(a.code.documents))
	for _, document := range a.code.documents {
		if !codeRecoverable(document) {
			continue
		}
		entries = append(entries, codeRecoveryEntry{Path: document.path, Stamp: document.localStamp, Content: []byte(document.state.Buffer.String()), Language: document.language})
		seen[document.path] = true
	}
	// Keep entries whose files are still loading. They are removed from this
	// map only after restoreCodeRecoveryEntry has restored or rejected them.
	for path, entry := range a.code.recoveryEntries {
		if !seen[path] {
			entries = append(entries, entry)
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	recovery := codeRecoveryFile{Version: codeRecoveryVersion, Root: root, Entries: entries}
	content, _ := json.Marshal(recovery)
	signature := stampLocalFile(content)
	if signature == a.code.recoverySignature {
		return
	}
	a.code.recoverySignature = signature
	a.code.recoverySeq++
	sequence := a.code.recoverySeq
	generation := a.generation
	safeAfterFunc(750*time.Millisecond, func() {
		a.updateChanged(func() bool {
			if generation != a.generation || sequence != a.code.recoverySeq {
				return false
			}
			// Assign the physical-write order before starting the goroutine;
			// scheduler order is not the user's edit order. The coordinator is a
			// pointer so copying display-only codeState remains lock-free.
			if a.code.recoveryWrites == nil {
				a.code.recoveryWrites = &codeRecoveryWriteCoordinator{}
			}
			writes := a.code.recoveryWrites
			writePermit := writes.next(filename)
			go func() {
				defer a.recoverBackground()
				if err := writes.write(writePermit, recovery); err != nil {
					a.updateChanged(func() bool {
						if generation != a.generation || sequence != a.code.recoverySeq {
							return false
						}
						a.code.recoverySignature = localFileStamp{}
						a.code.recoveryInputValid = false
						a.notify("warning", tr("Could not save editor recovery"), safeError(err))
						return true
					})
				}
			}()
			return false
		})
	})
}

// codeRecoveryDiscarded reports a buffer left as it was when the user chose
// Don't Save for it. An edit after that is new work and is recovered again.
func codeRecoveryDiscarded(document *codeDocument) bool {
	return document.discarded && document.state.Buffer.Version() == document.discardedVersion
}

// discardCodeRecovery takes the documents the user chose not to save out of
// the recovery file at once. Don't Save is a decision, not a crash: the window
// may close before the next quiet-period write, and a later launch must not
// bring the changes back.
func (a *app) discardCodeRecovery(documents []*codeDocument) {
	discarded := make(map[string]bool, len(documents))
	for _, document := range documents {
		if document == nil || document.state == nil || document.state.Buffer == nil {
			continue
		}
		document.discarded, document.discardedVersion = true, document.state.Buffer.Version()
		discarded[document.path] = true
		delete(a.code.recoveryEntries, document.path)
	}
	root := a.localDataRoot()
	filename := codeRecoveryPath(a.dataDir(), root)
	if len(discarded) == 0 || filename == "" {
		return
	}
	// A write already waiting holds the discarded text; it is dropped, and the
	// next frame writes what is left from the documents themselves.
	a.code.recoverySeq++
	a.code.recoverySignature = localFileStamp{}
	a.code.recoveryInputValid = false
	recovery, err := readCodeRecovery(filename, root)
	if err != nil {
		return
	}
	kept := recovery.Entries[:0]
	for _, entry := range recovery.Entries {
		if !discarded[entry.Path] {
			kept = append(kept, entry)
		}
	}
	if len(kept) == len(recovery.Entries) {
		return
	}
	recovery.Entries = kept
	if a.code.recoveryWrites == nil {
		a.code.recoveryWrites = &codeRecoveryWriteCoordinator{}
	}
	writes := a.code.recoveryWrites
	if err := writes.write(writes.next(filename), recovery); err != nil {
		a.notify("warning", tr("Could not save editor recovery"), safeError(err))
	}
}

func (a *app) restoreCodeRecoveryEntry(document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	entry, ok := a.code.recoveryEntries[document.path]
	if !ok {
		return
	}
	delete(a.code.recoveryEntries, document.path)
	a.code.recoveryEntriesSeq++
	a.code.recoveryInputValid = false
	if !document.localStampKnown && !document.remoteStampKnown || entry.Stamp != document.localStamp {
		a.notify("warning", tr("Editor recovery skipped"), trf("%s changed on disk", document.path))
		return
	}
	a.setCodeDocumentLanguage(document, entry.Language)
	original := document.state.Buffer.String()
	if string(entry.Content) == original {
		return
	}
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: len(original), Text: string(entry.Content)})
	a.notify("success", tr("Unsaved editor changes restored"), document.path)
}
