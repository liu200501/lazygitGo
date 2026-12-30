package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const editorHistoryLimit = 1 << 20

var historyLock sync.Mutex

func editorHistoryBase(d *codeDocument) *editor.Snapshot {
	if d.state.Buffer.Len() > editorHistoryLimit || !historyAllowed(d.path) {
		return nil
	}
	snap := d.state.Buffer.Snapshot()
	return &snap
}

func historyAllowed(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	if !validCodeRelativePath(path) || isScratchCodePath(path) {
		return false
	}
	for _, s := range []string{".env", "secret", "credential", "password", "token", "id_rsa", "id_ed25519", "id_ecdsa", ".pem", ".key", ".p12", ".pfx", ".netrc", ".npmrc", ".gitconfig"} {
		if strings.Contains(name, s) {
			return false
		}
	}
	return true
}

func (a *app) historyDir(d *codeDocument) string {
	if d.diskPath != "" || !historyAllowed(d.path) || d.readOnly || d.binary || a.snapshot.Root == "" {
		return ""
	}
	data := a.dataDir()
	if data == "" {
		return ""
	}
	return filepath.Join(data, "editor-history", fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Clean(a.localDataRoot())))))
}

func historyID(path string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(path))) }

func historyEntries(dir, path string, now time.Time) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	wanted := historyID(path)
	var names []string
	var size int64
	counts := map[string]int{}
	for _, entry := range slices.Backward(entries) {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".snapshot") {
			continue
		}
		fields := strings.Split(name, "_")
		if len(fields) != 3 || !cacheHashHex(fields[1], sha256.Size) {
			continue
		}
		if _, err := time.Parse("20060102T150405.000000000", fields[0]); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		id := fields[1]
		if now.Sub(info.ModTime()) > 30*24*time.Hour || counts[id] >= 30 || size+info.Size() > 64<<20 {
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		size += info.Size()
		counts[id]++
		if id == wanted {
			names = append(names, name)
		}
	}
	return names, nil
}

func saveEditorHistory(dir, path, text, reason string, now time.Time) error {
	if dir == "" || !historyAllowed(path) || len(text) > editorHistoryLimit {
		return fmt.Errorf("file unavailable for local history")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := now.UTC().Format("20060102T150405.000000000") + "_" + historyID(path) + "_" + reason + ".snapshot"
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	_, err = historyEntries(dir, path, now)
	return err
}

func (a *app) advanceEditorHistory(d *codeDocument, reason string) {
	if a.code.historyEnabled && d.historyBase != nil && a.historyDir(d) != "" {
		a.saveHistoryEntry(d, d.historyBase.String(), reason)
	}
	d.historyBase = editorHistoryBase(d)
}

func (a *app) saveHistoryEntry(d *codeDocument, text, reason string) {
	dir, path, now := a.historyDir(d), d.path, time.Now()
	go func() {
		defer a.recoverBackground()
		historyLock.Lock()
		err := saveEditorHistory(dir, path, text, reason, now)
		historyLock.Unlock()
		if err != nil || reason == "Manual" {
			a.update(func() {
				if err != nil {
					a.notifyError(err)
				} else {
					a.notify("", tr("Checkpoint created"), path)
				}
			})
		}
	}()
}

func (a *app) editorHistoryMenu(menu *ui.Menu, d *codeDocument) {
	dir := a.historyDir(d)
	if dir == "" {
		return
	}
	menu.Submenu(tr("Local history"), func(m *ui.Menu) {
		m.Item(tr("Create checkpoint")).Disabled(d.state.Buffer.Len() > editorHistoryLimit).OnClick(a.on(func() { a.saveHistoryEntry(d, d.state.Buffer.String(), "Manual") }))
		label := "Record workspace history this session"
		if a.code.historyEnabled {
			label = "Stop recording workspace history"
		}
		m.Item(tr(label)).OnClick(a.on(func() { a.code.historyEnabled = !a.code.historyEnabled }))
		m.Item(tr("Show history")).OnClick(a.on(func() { a.openEditorHistory(d, dir, 0) }))
	})
}

func (a *app) openEditorHistory(d *codeDocument, dir string, index int) {
	path, st, previous := d.path, d.state, a.code.comparison
	go func() {
		defer a.recoverBackground()
		historyLock.Lock()
		names, err := historyEntries(dir, path, time.Now())
		var data []byte
		if err == nil && index < len(names) {
			data, err = os.ReadFile(filepath.Join(dir, names[index]))
		}
		historyLock.Unlock()
		a.update(func() {
			if a.code.comparison != previous || a.activeCodeDocument() != d || d.path != path || d.state != st {
				return
			}
			if err != nil {
				a.notifyError(err)
				return
			}
			if index >= len(names) {
				a.notify("", tr("No local history"), path)
				return
			}
			parts := strings.Split(names[index], "_")
			date, _ := time.Parse("20060102T150405.000000000", parts[0])
			title := fmt.Sprintf("%s · %s · %s (%d/%d)", path, date.Local().Format("2006-01-02 15:04:05"), strings.TrimSuffix(parts[2], ".snapshot"), index+1, len(names))
			version := d.state.Buffer.Version()
			a.compareEditorText(title, string(data), d.state.Buffer.String())
			c := a.code.comparison
			if index > 0 {
				c.newer = func() { a.openEditorHistory(d, dir, index-1) }
			}
			if index+1 < len(names) {
				c.older = func() { a.openEditorHistory(d, dir, index+1) }
			}
			c.restore = func() {
				if a.activeCodeDocument() != d || d.state != st || d.path != path || d.state.Buffer.Version() != version || d.readOnly {
					a.notify("warning", tr("File changed"), path)
					return
				}
				d.state.Buffer.Edit(editor.Edit{Start: 0, End: d.state.Buffer.Len(), Text: string(data)})
				d.state.Refresh()
				a.code.comparison = nil
			}
		})
	}()
}
