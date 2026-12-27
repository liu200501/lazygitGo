package app

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// hostingRepositories is what the app asks of an account.
type hostingRepositories interface {
	List(context.Context, func([]forge.HostedRepository)) (bool, error)
	Owners(context.Context) ([]forge.RepositoryOwner, error)
	Create(context.Context, forge.NewRepository) (forge.HostedRepository, error)
	Inbox(context.Context, forge.InboxKind) ([]forge.InboxItem, error)
}

// hostingReadLimit bounds the reading of one account.
const hostingReadLimit = 2 * time.Minute

const clonePickerRowHeight = float32(54)

// clonePickerState is the dialog that lists an account's repositories, over the
// clone form it fills in.
type clonePickerState struct {
	open    bool
	source  string
	query   string
	items   []forge.HostedRepository
	loading bool
	// more says the account has others past the limit.
	more   bool
	err    string
	serial uint64
	cancel context.CancelFunc
}

func (a *app) openClonePicker() {
	picker := &a.clonePicker
	if !a.cloneOpen || picker.open {
		return
	}
	picker.open, picker.query = true, ""
	picker.source = a.hostingSource(picker.source).key
	a.loadClonePicker()
}

func (a *app) closeClonePicker() {
	picker := &a.clonePicker
	picker.stop()
	picker.open, picker.items, picker.err = false, nil, ""
}

// stop gives up the read under way, whose answers then no longer count.
func (p *clonePickerState) stop() {
	p.serial++
	p.loading = false
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

// loadClonePicker reads the chosen account from the start.
func (a *app) loadClonePicker() {
	picker := &a.clonePicker
	picker.stop()
	picker.items, picker.err, picker.more, picker.loading = nil, "", false, true
	serial := picker.serial
	source := a.hostingSource(picker.source)
	ctx, cancel := context.WithTimeout(context.Background(), hostingReadLimit)
	picker.cancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		publish := func(change func(picker *clonePickerState)) {
			a.updateChanged(func() bool {
				if serial != a.clonePicker.serial {
					return false
				}
				change(&a.clonePicker)
				return true
			})
		}
		more, err := a.repositoriesOf(source).List(ctx, func(found []forge.HostedRepository) {
			publish(func(picker *clonePickerState) {
				// A new slice: the list on screen may still read the old one.
				picker.items = append(picker.items[:len(picker.items):len(picker.items)], found...)
			})
		})
		publish(func(picker *clonePickerState) {
			picker.loading, picker.more, picker.cancel = false, more, nil
			if err != nil {
				picker.err = safeError(err)
			}
		})
	}()
}

// matching are the repositories the search leaves. Every word has to be in the
// name or the description.
func (p *clonePickerState) matching() []forge.HostedRepository {
	words := strings.Fields(strings.ToLower(p.query))
	if len(words) == 0 {
		return p.items
	}
	var found []forge.HostedRepository
	for _, item := range p.items {
		text := strings.ToLower(item.FullName + " " + item.Description)
		all := true
		for _, word := range words {
			all = all && strings.Contains(text, word)
		}
		if all {
			found = append(found, item)
		}
	}
	return found
}

// chooseHostedRepository puts the repository in the clone form.
func (a *app) chooseHostedRepository(item forge.HostedRepository) {
	a.rememberHostingSource(a.clonePicker.source)
	a.closeClonePicker()
	a.cloneURL = a.hostedAddress(item)
	a.cloneBranch = ""
	a.updateCloneDestination()
	a.cloneFieldChanged()
}

func (a *app) clonePickerModal() {
	picker := &a.clonePicker
	const title = "Choose a repository"
	a.hostingDialog(func() bool { return picker.open }, 640, func() string { return title }, a.closeClonePicker, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Icon(downloadIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
			ui.Text(tr(title)).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
			iconButton("Close and return to the clone form", "Escape", closeIcon, nil, a.closeClonePicker)
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				a.hostingSourceSelect(func() string { return picker.source }, func(key string) {
					if key != picker.source {
						picker.source = key
						a.loadClonePicker()
					}
				})
			})
			a.cloneProtocolSelect()
			iconButton("Read the list again", "Read the list again", refreshIcon, func() bool { return picker.loading }, a.loadClonePicker)
		})
		field := searchField(bind(&picker.query)).Placeholder(tr("Search by name or description"))
		field.OnSubmit(safeEvent0(handler(func() {
			if found := picker.matching(); len(found) > 0 {
				a.chooseHostedRepository(found[0])
			}
		})))
		recordedField(field.Element).Label(tr("Search repositories")).AutoFocus().Style(s.Width(s.Fill), s.NoShrink(true))
		// A fixed height, so that the dialog stays still while pages arrive.
		ui.Column().Style(s.Width(s.Fill), s.Height(380), s.Shrink(1), s.MinHeight(120), s.Gap(8)).Children(a.clonePickerList)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinHeight(20), s.NoShrink(true)).Children(func() {
			ui.Show(live(func() bool { return picker.loading && len(picker.matching()) > 0 }), func() {
				ui.Spinner().Label(tr("Reading repositories…"))
			})
			ui.Text(live(picker.summary)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}

// summary is the line under the list.
func (p *clonePickerState) summary() string {
	switch {
	case len(p.items) == 0:
		return ""
	case p.more:
		return trf("The %d most recent repositories are listed. For another one, enter its address in the clone form.", len(p.items))
	}
	return trf("%d repositories", len(p.items))
}

func (a *app) clonePickerList() {
	picker := &a.clonePicker
	ui.DynamicOn(live(func() string { return picker.err }), func(problem string) {
		if problem != "" {
			a.hostingProblem(problem, a.loadClonePicker)
		}
	})
	// What was read before a failure stays; without any there is just the failure.
	ui.Show(liveBool(func() bool { return picker.err == "" || len(picker.items) > 0 }), func() {
		filledList(picker.matching, func(item forge.HostedRepository) string { return item.FullName },
			clonePickerRowHeight, tr("Repositories"), a.clonePickerRow, func() listNote {
				switch {
				case picker.loading:
					return listNote{"Reading repositories…", true}
				case len(picker.items) == 0:
					return listNote{text: "This account has no repositories"}
				}
				return listNote{text: "No matching repositories"}
			})
	})
}

func (a *app) clonePickerRow(item forge.HostedRepository) ui.Element {
	row := navButtonBase().Key(item.FullName).Label(trf("Choose %s", item.FullName)).
		OnClick(handler(func() { a.chooseHostedRepository(item) }))
	row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(clonePickerRowHeight), s.Align(s.Center), s.Padding(0, 10), s.Gap(12))
	return row.Children(func() {
		icon := unlockIcon
		if item.Private {
			icon = lockIcon
		}
		ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.12)), cornerRadius(8)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(item.FullName).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				if item.Private {
					pickerBadge(tr("Private"))
				}
				if item.Fork {
					pickerBadge(tr("Fork"))
				}
				if item.Archived {
					pickerBadge(tr("Archived"))
				}
			})
			if item.Description != "" {
				ui.Text(item.Description).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			}
		})
		if !item.UpdatedAt.IsZero() {
			ui.Text(relTime(item.UpdatedAt.Unix())).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true), s.NoShrink(true))
		}
	})
}
