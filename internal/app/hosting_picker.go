package app

import (
	"context"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// A dialog to choose several of what a hosting server names: the reviewers of a
// request, for one. It opens over the dialog or the page it is for.

// pickerSearchPause is how long typing has to rest before the server is asked.
var pickerSearchPause = 300 * time.Millisecond

const hostingPickerRowHeight = float32(46)

// pickItem is one thing to choose. A person has a picture, a label its colors,
// and anything else an icon.
type pickItem struct {
	key          string
	name, detail string
	person       forge.Person
	label        *forge.LabelStyle
	icon         *ui.SVG
}

func personItem(p forge.Person) pickItem {
	name := p.Name
	if name == "" {
		name = p.Username
	}
	detail := ""
	if p.Username != "" && !strings.EqualFold(p.Username, name) {
		detail = "@" + p.Username
	}
	return pickItem{key: p.Key(), name: name, detail: detail, person: p}
}

func personItems(people []forge.Person) []pickItem {
	items := make([]pickItem, len(people))
	for i, person := range people {
		items[i] = personItem(person)
	}
	return items
}

func pickedPeople(items []pickItem) []forge.Person {
	people := make([]forge.Person, len(items))
	for i, item := range items {
		people[i] = item.person
	}
	return people
}

// pickerRequest is what a picker is opened for.
type pickerRequest struct {
	icon *ui.SVG
	// title, hint, search and none are untranslated; subject is shown as it is.
	title, subject, hint, search, none string
	// save is the button's word.
	save string
	// chosen are those that are chosen to begin with.
	chosen []pickItem
	// single allows only one.
	single bool
	// read finds those whose name has text in it, and says whether the server
	// has more. It runs off the UI thread.
	read func(ctx context.Context, text string) ([]pickItem, bool, error)
	// done gets what was chosen, and how that differs from the beginning.
	done func(chosen, added, removed []pickItem)
	// send is used in place of done where the choice goes to a server at once.
	// The dialog stays open until finished is told how it went, and keeps the
	// choice when it failed.
	send func(chosen, added, removed []pickItem, finished func(error))
}

type hostingPicker struct {
	pickerRequest
	open   bool
	now    []pickItem
	query  string
	found  []pickItem
	asked  string // the text found answers
	more   bool   // the server has others than these
	busy   bool
	err    string
	serial uint64
	cancel context.CancelFunc
	// opened counts the dialogs, so that the answer to one that was closed is
	// not taken for another's.
	opened  uint64
	sending bool
	sendErr string
}

func hasPick(items []pickItem, key string) bool {
	return slices.ContainsFunc(items, func(item pickItem) bool { return item.key == key })
}

// withoutPicks are the items of one list that another lacks.
func withoutPicks(items, others []pickItem) []pickItem {
	return slices.DeleteFunc(slices.Clone(items), func(item pickItem) bool { return hasPick(others, item.key) })
}

func (a *app) openPicker(request pickerRequest) {
	a.closePicker()
	a.picker.pickerRequest = request
	a.picker.open, a.picker.now, a.picker.query = true, slices.Clone(request.chosen), ""
	a.readPicker("", 0)
}

func (a *app) closePicker() {
	picker := &a.picker
	picker.serial++
	if picker.cancel != nil {
		picker.cancel()
	}
	*picker = hostingPicker{serial: picker.serial, opened: picker.opened + 1}
}

// readPicker asks the server, once pause has gone by without another word.
func (a *app) readPicker(text string, pause time.Duration) {
	picker := &a.picker
	picker.serial++
	if picker.cancel != nil {
		picker.cancel()
	}
	serial, read := picker.serial, picker.read
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), hostingReadLimit)
	picker.cancel, picker.busy, picker.err = cancel, true, ""
	go func() {
		defer a.recoverBackground()
		defer cancel()
		if pause > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
		}
		found, more, err := read(ctx, text)
		a.updateChanged(func() bool {
			picker := &a.picker
			if serial != picker.serial {
				return false
			}
			picker.busy = false
			if err != nil {
				picker.err = safeError(err)
				return true
			}
			picker.found, picker.more, picker.asked = found, more, text
			return true
		})
	}()
}

// searchPicker follows the words typed. The server is asked only where it has
// more than was read, or was asked for something narrower.
func (a *app) searchPicker(text string) {
	picker := &a.picker
	picker.query = text
	text = strings.TrimSpace(text)
	if !picker.more && picker.asked == "" && !picker.busy && picker.err == "" || text == picker.asked && !picker.busy {
		return
	}
	a.readPicker(text, pickerSearchPause)
}

// items are the rows of the list: those chosen to begin with, then what was
// found.
func (p *hostingPicker) items() []pickItem {
	words := strings.Fields(strings.ToLower(p.query))
	fits := func(item pickItem) bool {
		text := strings.ToLower(item.name + " " + item.detail)
		return !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) })
	}
	var items []pickItem
	seen := map[string]bool{}
	add := func(list []pickItem, all bool) {
		for _, item := range list {
			if !seen[item.key] && (all || fits(item)) {
				seen[item.key] = true
				items = append(items, item)
			}
		}
	}
	add(p.chosen, false)
	add(p.now, false)
	// The server may know people by other names than those shown.
	add(p.found, p.asked != "" && p.asked == strings.TrimSpace(p.query))
	return items
}

func (p *hostingPicker) toggle(item pickItem) {
	switch {
	case p.sending:
	case hasPick(p.now, item.key):
		p.now = withoutPicks(p.now, []pickItem{item})
	case p.single:
		p.now = []pickItem{item}
	default:
		p.now = append(slices.Clone(p.now), item)
	}
}

func (p *hostingPicker) changed() bool {
	return len(withoutPicks(p.now, p.chosen)) > 0 || len(withoutPicks(p.chosen, p.now)) > 0
}

func (a *app) acceptPicker() {
	picker := a.picker
	if !picker.open || picker.sending || !picker.changed() {
		return
	}
	added, removed := withoutPicks(picker.now, picker.chosen), withoutPicks(picker.chosen, picker.now)
	if picker.send == nil {
		a.closePicker()
		picker.done(picker.now, added, removed)
		return
	}
	a.picker.sending, a.picker.sendErr = true, ""
	picker.send(picker.now, added, removed, func(err error) {
		if a.picker.opened != picker.opened {
			return
		}
		if err == nil {
			a.closePicker()
			return
		}
		a.picker.sending, a.picker.sendErr = false, safeError(err)
	})
}

func (a *app) hostingPickerModal() {
	picker := &a.picker
	a.hostingDialog(func() bool { return picker.open }, 460, func() string { return picker.title }, a.closePicker, func() {
		muted := s.TextColor(s.Palette.TextMuted)
		dialogHeader(picker.icon, tr(picker.title), picker.subject, a.closePicker)
		field := searchField(bindFunc(func() string { return picker.query }, a.searchPicker)).Placeholder(tr(picker.search))
		field.OnSubmit(safeEvent0(handler(func() {
			if items := picker.items(); len(items) > 0 {
				picker.toggle(items[0])
			}
		})))
		recordedField(field.Element).Label(tr(picker.search)).AutoFocus().Style(s.Width(s.Fill), s.NoShrink(true))
		body := ui.Column().Style(s.Width(s.Fill), s.Height(320), s.Shrink(1), s.MinHeight(120), s.Gap(8))
		a.onElementShortcut(body, ui.Cmd, ui.KeyEnter, shortcut("picker/save", cmdShortcutChord()+"+Enter", tr("Save")), a.acceptPicker)
		body.Children(func() {
			ui.DynamicOn(live(func() string { return picker.err }), func(problem string) {
				if problem != "" {
					a.hostingProblem(problem, func() { a.readPicker(strings.TrimSpace(picker.query), 0) })
				}
			})
			ui.Show(liveBool(func() bool { return picker.err == "" || len(picker.items()) > 0 }), func() {
				filledList(picker.items, func(item pickItem) string { return item.key }, hostingPickerRowHeight, tr(picker.title), a.pickerRow, func() listNote {
					if picker.busy {
						return listNote{"Reading…", true}
					}
					return listNote{text: picker.none}
				})
			})
		})
		if picker.hint != "" {
			ui.Text(tr(picker.hint)).Style(muted, smallText(1))
		}
		dialogProblem(func() string { return picker.sendErr })
		dialogFooter(func() bool { return picker.busy && len(picker.items()) > 0 || picker.sending }, func() string {
			if picker.sending {
				return "Applying the change…"
			}
			return "Reading…"
		}, func() {
			ui.Show(liveBool(func() bool { return !picker.busy && !picker.sending && !picker.single && len(picker.now) > 0 }), func() {
				ui.Text(live(func() string { return trf("%d chosen", len(picker.now)) })).Style(muted, smallText(1))
			})
		}, func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closePicker))
			navPrimaryButton(tr(picker.save)).Disabled(liveBool(func() bool { return picker.sending || !picker.changed() })).OnClick(handler(a.acceptPicker))
		})
	})
}

func (a *app) pickerRow(item pickItem) ui.Element {
	picker := &a.picker
	on := liveBool(func() bool { return hasPick(picker.now, item.key) })
	row := navButtonBase().Key(item.key).Role(ui.RoleCheckBox).Checked(on).Label(item.name).
		OnClick(handler(func() { picker.toggle(item) }))
	row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(hostingPickerRowHeight), s.Align(s.Center), s.Justify(s.Start), s.Padding(0, 10), s.Gap(10))
	return row.Children(func() {
		ui.Box().Style(s.Width(18), s.Height(18), cornerRadius(4), s.NoShrink(true), s.BorderWidth(1.5), s.Align(s.Center), s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				if on() {
					return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent))
				}
				return s.BorderColor(s.Palette.TextMuted)
			})).Children(func() {
			ui.Show(on, func() { ui.Icon(confirmTickIcon).Style(s.FontSize(12), s.TextColor(s.Palette.AccentText)) })
		})
		switch {
		case item.label != nil:
			ui.Box().Style(s.MinWidth(0)).Children(func() { styledLabel(item.name, *item.label) })
		case item.icon != nil:
			ui.Icon(item.icon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			ui.Text(item.name).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		default:
			a.personAvatar(item.person.Username, item.person.Avatar)
			ui.Text(item.name).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			if item.person.Team {
				pickerBadge(tr("Team"))
			}
		}
		if item.detail != "" {
			ui.Text(item.detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1))
		}
	})
}
