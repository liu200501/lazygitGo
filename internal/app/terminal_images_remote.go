package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
)

// A program on another host cannot read a file of this computer. What is pasted
// or dropped into its terminal is sent there first, and the path it has there is
// pasted.

const (
	sentFilesLimit = 100 << 20
	sentFilesWait  = 5 * time.Minute
	// sentFilesTold is the size from which a message says that files are sent.
	sentFilesTold = 2 << 20
)

// sentFilesFolder makes a new folder for files on the host and prints it. It is
// in the user's own cache, and those that are a week old go (pastedImagesFor).
const sentFilesFolder = `umask 077
cache="${XDG_CACHE_HOME:-$HOME/.cache}/lazygitGo/sent-files"
mkdir -p "$cache" && cd "$cache" || exit 1
find . -type d -name 'sent-*' -mtime +7 -exec rm -rf {} + 2>/dev/null
made=$(mktemp -d "$cache/sent-XXXXXX") && printf '%s' "$made"`

// terminalFileHost is a connection that files can be sent over.
type terminalFileHost interface {
	Run(context.Context, string, string, ...string) (sshworkspace.ExecResult, error)
	UploadFile(context.Context, string, string, os.FileMode, sshworkspace.ProgressFunc) error
}

// readsClipboardItself says the program asks the terminal for what is pasted
// (mode 5522). It gets an image that way, over any connection.
func readsClipboardItself(pane *terminal.Terminal) bool {
	return bytes.Contains(pane.Snapshot(), []byte("\x1b[?5522h"))
}

// pasteIntoRemoteTerminal takes a paste of files, or of an image for a program
// that does not read the clipboard itself.
func (a *app) pasteIntoRemoteTerminal(session *terminalSessionState, d transfer.Data) bool {
	if session == nil || session.pane == nil {
		return false
	}
	if text, _ := d.Read(transfer.Text); len(text) > 0 {
		return false
	}
	if files, err := d.Files(); (err != nil || len(files) == 0) && readsClipboardItself(session.pane) {
		return false
	}
	files, err := pastedFiles(d)
	if err != nil {
		a.notify("error", "Could not paste the image", err.Error())
		redraw()
		return true
	}
	if len(files) == 0 {
		return false
	}
	a.sendTerminalFiles(session, files)
	return true
}

// sendTerminalFiles sends files to the host of a terminal and pastes their paths.
func (a *app) sendTerminalFiles(session *terminalSessionState, files []string) {
	const failed = "Could not send the files to the host"
	host, ok := session.away.place.(terminalFileHost)
	if !ok {
		a.notifyTranslated("error", failed, "The terminal is not connected")
		redraw()
		return
	}
	size, err := sentFilesSize(files)
	if err != nil {
		a.notify("error", failed, err.Error())
		redraw()
		return
	}
	if size >= sentFilesTold {
		a.notify("info", "Sending files to the host…", "")
		redraw()
	}
	id, attempt, generation, pane := session.id, session.attempt, a.generation, session.pane
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), sentFilesWait)
		defer cancel()
		sent, err := sendFiles(ctx, host, files)
		a.updateChanged(func() bool {
			_, current := a.terminalSessionByID(id)
			if generation != a.generation || current == nil || current.attempt != attempt || current.pane != pane {
				return false
			}
			if err != nil {
				a.notify("error", failed, safeError(err))
				return true
			}
			pasteRemotePaths(pane, sent, a.terminalKind(current).ID != "")
			return true
		})
	}()
}

// sentFilesSize is how large the files are together, and an error for what is
// not sent.
func sentFilesSize(files []string) (int64, error) {
	var size int64
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			return 0, err
		}
		if !info.Mode().IsRegular() {
			return 0, errors.New(tr("Only files can be sent to a terminal on another host, not folders."))
		}
		size += info.Size()
	}
	if size > sentFilesLimit {
		return 0, errors.New(tr("The files are larger than 100 MB together. Upload them in the Editor instead."))
	}
	return size, nil
}

// sendFiles copies the files into a new folder on the host. It returns their
// paths there.
func sendFiles(ctx context.Context, host terminalFileHost, files []string) ([]string, error) {
	result, err := host.Run(ctx, "/", "sh", "-c", sentFilesFolder)
	folder := string(result.Output)
	if err != nil {
		return nil, errors.Join(err, errors.New(strings.TrimSpace(folder)))
	}
	if !path.IsAbs(folder) || strings.ContainsFunc(folder, unicode.IsControl) {
		return nil, errors.New("unexpected folder on the host: " + strconv.Quote(folder))
	}
	var sent []string
	taken := map[string]bool{}
	for i, file := range files {
		// A control character in the path could end a command.
		name := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return '_'
			}
			return r
		}, filepath.Base(file))
		if taken[name] {
			name = strconv.Itoa(i+1) + "-" + name
		}
		taken[name] = true
		there := path.Join(folder, name)
		if err := host.UploadFile(ctx, file, there, 0o600, nil); err != nil {
			return nil, err
		}
		sent = append(sent, there)
	}
	return sent, nil
}
