package app

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const notificationHistoryLimit = 500

type notificationHistory struct {
	seq     int
	records []notificationRecord
}

type notificationRecord struct {
	seq int
	// system says it was handed to the system. Those have a count of their own.
	system                           bool
	at                               time.Time
	source, kind, title, description string
}

func (h *notificationHistory) record(at time.Time, source string, toast appToast, replaced int) notificationRecord {
	if replaced != 0 {
		if index := slices.IndexFunc(h.records, func(record notificationRecord) bool { return record.seq == replaced }); index >= 0 {
			h.records = slices.Delete(h.records, index, index+1)
		}
	}
	h.seq++
	record := notificationRecord{
		seq: h.seq, at: at, kind: toast.kind, source: repository.RedactSecrets(source),
		title: repository.RedactSecrets(toast.title), description: repository.RedactSecrets(toast.description),
	}
	h.records = append(h.records, record)
	if len(h.records) > notificationHistoryLimit {
		h.records = slices.Delete(h.records, 0, 1)
	}
	return record
}

func (a *app) notificationWorkspace() string {
	root := a.location.String()
	if root == "" {
		root = a.snapshot.Root
	}
	if root == "" {
		root = a.path
	}
	if remote, ok := canonicalRemoteReference(root); ok {
		return remote
	}
	if root == "" {
		return ""
	}
	return filepath.Clean(root)
}

// notificationKey tells the rows of the log apart.
type notificationKey struct {
	system bool
	seq    int
}

// notificationRecords are the workspace's notifications and those handed to the
// system, which are the whole app's, oldest first.
func (a *app) notificationRecords() []notificationRecord {
	var own, system []notificationRecord
	if history := a.notificationHistories[a.notificationWorkspace()]; history != nil {
		own = history.records
	}
	if a.notices != nil {
		system = a.notices.history.records
	}
	if len(system) == 0 {
		return own
	}
	records := slices.Concat(own, system)
	slices.SortStableFunc(records, func(x, y notificationRecord) int { return x.at.Compare(y.at) })
	return records
}

// clearNotifications empties the log and takes back what the system still
// shows, whose number on the app's icon goes with it.
func (a *app) clearNotifications() {
	if history := a.notificationHistories[a.notificationWorkspace()]; history != nil {
		history.records = nil
	}
	if a.notices != nil {
		a.notices.history.records = nil
		a.notices.takeBack()
	}
}

func (a *app) visibleNotifications() []notificationRecord {
	query := strings.ToLower(strings.TrimSpace(a.notificationQuery))
	history := a.notificationRecords()
	records := make([]notificationRecord, 0, len(history))
	for _, record := range slices.Backward(history) {
		if query == "" || strings.Contains(strings.ToLower(record.title), query) ||
			strings.Contains(strings.ToLower(record.description), query) {
			records = append(records, record)
		}
	}
	return records
}

func (record notificationRecord) copyText() string {
	text := "[" + record.at.Local().Format(commandLogTimestampLayout) + "] "
	if record.system {
		text += tr("System notification") + " · "
	} else if record.source != "" {
		text += record.source + " · "
	}
	text += record.title
	if record.description != "" {
		text += "\n" + record.description
	}
	return text
}

func (a *app) notificationLog() {
	input := searchField(bind(&a.notificationQuery))
	input.Placeholder(tr("Search notifications"))
	recordedField(input.Element).Label(tr("Search notifications")).Style(s.Width(s.Fill))
	visible := ui.NewMemoFunc(live(a.visibleNotifications), slices.Equal[[]notificationRecord])
	ui.Show(func() bool { return len(visible.Get()) > 0 }, func() {
		ui.List(visible, func(record notificationRecord) notificationKey { return notificationKey{record.system, record.seq} }, func(record notificationRecord, _ ui.ListRow) {
			a.notificationLogRow(record)
		}).Label(tr("Notifications")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	}, func() {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(20)).Children(func() {
			ui.Text(live(func() string {
				if strings.TrimSpace(a.notificationQuery) != "" {
					return tr("No notifications match your search.")
				}
				return tr("No notifications yet.")
			})).Style(s.TextColor(s.Palette.TextMuted))
		})
	})
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		a.downloadLogButton()
		// The count is of what is listed, as the commands' is.
		ui.Text(live(func() string {
			if count := len(visible.Get()); count != 1 {
				return trf("%d notifications", count)
			}
			return tr("1 notification")
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		navPrimaryButton(tr("Done")).OnClick(handler(a.closeCommandLog))
	})
}

func (a *app) notificationLogRow(record notificationRecord) {
	icon, color := appIcon, s.Palette.Accent
	switch record.kind {
	case "error":
		icon, color = conflictIcon, s.Palette.Danger
	case "warning":
		icon, color = conflictIcon, s.Palette.Warning
	case "success":
		icon, color = commitIcon, s.Palette.Success
	}
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(10), s.Padding(9, 6)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(15), s.TextColor(color), s.AlignSelf(s.Start), s.Margin(2, 0, 0, 0))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Selectable().Children(func() {
				ui.Text(record.title).Style(s.FontWeight(s.Bold))
				if record.description != "" {
					ui.Text(record.description).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				}
				if record.system {
					ui.Text(tr("System notification")).Style(s.TextColor(s.Palette.TextMuted), smallText(2))
				}
			})
			stamp := record.at.Local()
			ui.Text(stamp.Format("15:04:05")).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).
				Tooltip(stamp.Format(commandLogTimestampLayout))
			notificationCopyButton("Copy notification", record.copyText, nil)
		})
		ui.Divider()
	})
}

func notificationCopyButton(label string, text func() string, disabled func() bool) {
	services := currentServices()
	iconButton(label, label, copyIcon, disabled, func() {
		services.WriteClipboard(text())
	})
}
