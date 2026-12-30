package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// loadAllContainers asks every place at once and shows each answer as it
// comes, so that a machine which is slow or away holds nothing else up.
func (a *app) loadAllContainers(ctx context.Context, cancel context.CancelFunc, sequence uint64,
	list func(context.Context) ([]container.Container, error), places func(context.Context) []container.Place) {
	listAt := a.listContainersAt
	if listAt == nil {
		listAt = container.ListAt
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var around []container.Place
		if places != nil {
			around = places(ctx)
		}
		// The current ones are one answer, asked first: they win over the
		// same container reached another way. The others follow.
		var others []container.Place
		for _, place := range around {
			if !place.Current {
				others = append(others, place)
			}
		}
		results := make([][]container.Container, 1+len(others))
		answer := func(index int, label string, found []container.Container, err error) {
			a.updateChanged(func() bool {
				picker := &a.ssh.containers
				if sequence != picker.seq || !a.ssh.workspaceOpen {
					return false
				}
				results[index] = found
				picker.pending--
				picker.found = mergeContainers(results)
				switch {
				case errors.Is(err, container.ErrNoEngine):
					picker.noEngine = true
					picker.err, picker.hint = containerProblem(err)
				case err != nil:
					picker.failed = append(picker.failed, label)
					slices.Sort(picker.failed)
					if index == 0 {
						picker.err, picker.hint = containerProblem(err)
					}
				}
				picker.loading = picker.pending > 0 && len(picker.found) == 0
				if picker.pending == 0 {
					picker.cancel = nil
					// Somewhere answered with nothing: that is not a failure.
					if len(picker.failed) > 0 && len(picker.failed) < len(results) {
						picker.err, picker.hint = "", ""
					}
				}
				return true
			})
		}
		a.updateChanged(func() bool {
			if sequence != a.ssh.containers.seq {
				return false
			}
			a.ssh.containers.places, a.ssh.containers.pending = around, len(results)
			return true
		})
		// Each place must answer, a failed one too, or the list waits for it.
		ask := func(list func() ([]container.Container, error)) (found []container.Container, err error) {
			defer safego.Catch(&err)
			return list()
		}
		var asking safego.Group
		asking.Go(func() {
			found, err := ask(func() ([]container.Container, error) { return list(ctx) })
			answer(0, tr("Current context"), found, err)
		})
		for i, place := range others {
			asking.Go(func() {
				found, err := ask(func() ([]container.Container, error) { return listAt(ctx, place) })
				answer(i+1, placeLabel(place), found, err)
			})
		}
		_ = asking.Wait()
	}()
}

// mergeContainers joins the answers in their order, each container once.
func mergeContainers(results [][]container.Container) []container.Container {
	var all []container.Container
	seen := map[string]bool{}
	for _, found := range results {
		for _, one := range found {
			if !seen[one.ID] {
				seen[one.ID] = true
				all = append(all, one)
			}
		}
	}
	return all
}

// containerPlacesStatus is the line under the list of every place: who has not
// answered yet, and who could not.
func (a *app) containerPlacesStatus() {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(0, 4)).Children(func() {
		muted := s.TextColor(s.Palette.TextMuted)
		if a.ssh.containers.pending > 0 {
			ui.Spinner().Label(tr("Looking for containers…"))
			ui.Text(tr("Looking for containers…")).Style(muted, smallText(1), s.NoShrink(true))
		}
		if failed := a.ssh.containers.failed; len(failed) > 0 {
			text := trf("Could not read %s", strings.Join(failed, ", "))
			ui.Icon(warningIcon).Style(s.FontSize(13), s.NoShrink(true), s.TextColor(s.Palette.Warning))
			ui.Text(text).Tooltip(text).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		}
	})
}
