package app

import (
	"bufio"
	"io"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// saveFile asks where to save, then writes the file in the background, through
// a file beside it so a failure leaves neither half a file nor less than was
// there. write gets a buffered writer, so a very large log is written as it is
// made and never held whole in memory.
func (a *app) saveFile(title, name, filterName string, exts []string, savedTitle string, write func(w io.Writer) error) {
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       title,
		DefaultPath: name,
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: filterName, Extensions: exts}},
	}
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err == nil && target == "" {
			return
		}
		if err == nil {
			err = writeFileWhole(target, func(to io.Writer) error {
				buffered := bufio.NewWriterSize(to, 256<<10)
				if err := write(buffered); err != nil {
					return err
				}
				return buffered.Flush()
			})
		}
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not save", safeError(err))
				return
			}
			a.notifySaved(savedTitle, target)
		})
	}()
}

// downloadLogTab saves the log of the tab on screen, and only that tab's, as a
// .log file. What the tab lists is copied first, on this thread; the writing
// is done off it, record by record.
func (a *app) downloadLogTab() {
	var write func(w io.Writer) error
	name := "command-log"
	switch a.commandLogTab() {
	case commandLogTabNotifications:
		name = "notifications"
		records := a.visibleNotifications()
		write = func(w io.Writer) error {
			for i, record := range records {
				if i > 0 {
					if _, err := io.WriteString(w, "\n\n"); err != nil {
						return err
					}
				}
				if _, err := io.WriteString(w, record.copyText()); err != nil {
					return err
				}
			}
			_, err := io.WriteString(w, "\n")
			return err
		}
	case commandLogTabHooks:
		name = "hook-history"
		runs := make([]hookLogEntry, 0, len(a.hooksRun.log))
		for i := len(a.hooksRun.log) - 1; i >= 0; i-- {
			runs = append(runs, *a.hooksRun.log[i])
		}
		write = func(w io.Writer) error { return writeHookHistory(w, runs) }
	default:
		name = [...]string{"git-commands", "your-commands", "shortcuts"}[a.commandLogTab()]
		entries := a.commandLogVisibleEntries()
		write = func(w io.Writer) error { return writeCommandLog(w, entries) }
	}
	name += "-" + time.Now().Format("20060102-150405") + ".log"
	a.saveFile(tr("Save log"), name, tr("Log files"), []string{"log", "txt"}, "Saved the log", write)
}

// writeHookHistory writes the runs oldest first, one block each.
func writeHookHistory(w io.Writer, runs []hookLogEntry) error {
	for _, run := range runs {
		var line strings.Builder
		line.WriteString("[" + run.when.Format(commandLogTimestampLayout) + "] " + run.source + " · " + run.branch + " · " + run.outcome)
		if len(run.hooks) > 0 {
			line.WriteString(" · " + strings.Join(run.hooks, ", "))
		}
		line.WriteString("\n")
		for _, text := range run.lines {
			line.WriteString("    " + text + "\n")
		}
		if _, err := io.WriteString(w, line.String()); err != nil {
			return err
		}
	}
	return nil
}

// writeCommandLog writes the commands the way the copy button does, one at a
// time.
func writeCommandLog(w io.Writer, entries []repository.CommandEntry) error {
	for _, entry := range entries {
		if _, err := io.WriteString(w, formatCommandLog([]repository.CommandEntry{entry})); err != nil {
			return err
		}
	}
	return nil
}
