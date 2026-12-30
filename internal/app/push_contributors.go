package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// contributor is one person in the commits a dialog reviews.
type contributor struct {
	name, email string
	authored    int
	coAuthored  int
}

// The two sides of a push or a pull: the commits only this branch has, and the
// ones only the remote has.
const (
	contributorsLocal = iota
	contributorsRemote
)

// pushContributors are the people behind one side's commits. Authors and
// Co-authored-by identities both count, most active first.
func (a *app) pushContributors(side int) []contributor {
	p := &a.pushReview
	commits := p.review.Commits
	if side == contributorsRemote {
		commits = p.review.Behind
	}
	index := map[string]int{}
	var people []contributor
	add := func(name, email string, author bool) {
		name, email = strings.TrimSpace(name), strings.TrimSpace(email)
		key := strings.ToLower(email)
		if key == "" {
			key = strings.ToLower(name)
		}
		if key == "" {
			return
		}
		i, ok := index[key]
		if !ok {
			i = len(people)
			index[key] = i
			people = append(people, contributor{name: name, email: email})
		}
		if people[i].name == "" {
			people[i].name = name
		}
		if author {
			people[i].authored++
		} else {
			people[i].coAuthored++
		}
	}
	for _, commit := range commits {
		add(commit.AuthorName, commit.AuthorEmail, true)
		for _, co := range commit.CoAuthors {
			name, email := co, ""
			if open := strings.LastIndex(co, "<"); open >= 0 {
				name = co[:open]
				email = strings.TrimSuffix(strings.TrimSpace(co[open+1:]), ">")
			}
			add(name, email, false)
		}
	}
	slices.SortStableFunc(people, func(x, y contributor) int {
		return (y.authored + y.coAuthored) - (x.authored + x.coAuthored)
	})
	return people
}

func (c contributor) label() string {
	if c.name != "" {
		return c.name
	}
	return c.email
}

// pushContributorsGroups are the header's buttons, one for each side that has
// commits: "Local · 2 contributors" for the commits only this branch has, and
// "Remote · 3 contributors" for the ones only the remote has. A branch that is
// both ahead and behind shows both, so nobody is taken for the other side's.
func (a *app) pushContributorsGroups() {
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		for side := range 2 {
			for _, person := range a.pushContributors(side) {
				fmt.Fprintf(&key, "%d|%s|%s|%d|%d\n", side, person.name, person.email, person.authored, person.coAuthored)
			}
		}
		return key.String()
	}), func(string) {
		for side := range 2 {
			if people := a.pushContributors(side); len(people) > 0 {
				a.pushContributorsGroup(side, people)
			}
		}
	})
}

// pushContributorsGroup is one side's button. Pressing it lists everyone with
// their email and how many commits they wrote or co-wrote.
func (a *app) pushContributorsGroup(side int, people []contributor) {
	name, title, color := tr("Local"), tr("Commits only on this branch"), s.Palette.Accent
	if side == contributorsRemote {
		name, title, color = tr("Remote"), tr("Commits only on the remote"), s.Palette.Warning
	}
	count := trf("%d contributors", len(people))
	if len(people) == 1 {
		count = tr("1 contributor")
	}
	label := name + " · " + count
	group := ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true), s.Padding(1, 8), cornerRadius(999),
		s.Background(color.Alpha(0.16))).
		Role(ui.RoleButton).Label(label).Tooltip(title)
	group.Children(func() {
		ui.Text(label).Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(color))
		ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(color))
	})
	group.OnClick(handler(func() { a.pushReview.peopleOpen[side] = !a.pushReview.peopleOpen[side] }))
	ui.Popover(group, bind(&a.pushReview.peopleOpen[side]), func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label(title).Style(s.Width(380), s.MaxHeight(360), s.Gap(8), s.Padding(12))
		ui.Text(title+" · "+count).Style(s.FontWeight(s.Bold), smallText(-1))
		ui.ScrollView().Style(s.MaxHeight(300)).Children(func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				for _, person := range people {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(person.label()).Style(s.FontWeight(s.Bold), s.SingleLine(true))
							if person.email != "" && person.name != "" {
								ui.Text(person.email).Selectable().Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							}
						})
						var parts []string
						if person.authored > 0 {
							parts = append(parts, trf("%d authored", person.authored))
						}
						if person.coAuthored > 0 {
							parts = append(parts, trf("%d co-authored", person.coAuthored))
						}
						ui.Text(strings.Join(parts, " · ")).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
					})
				}
			})
		})
	})
}
