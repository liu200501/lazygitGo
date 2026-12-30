package app

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type tagActionsSession struct{ fakeSession }

func (s tagActionsSession) CreateTag(_ context.Context, name, ref, message string, annotated bool) error {
	s.calls.record(fmt.Sprintf("create-tag:%s|%s|%s|%t", name, ref, message, annotated))
	return nil
}

func (s tagActionsSession) PushTag(_ context.Context, remote, name string) error {
	s.calls.record("push-tag:" + remote + ":" + name)
	return nil
}

func (s tagActionsSession) DeleteTag(_ context.Context, name string) error {
	s.calls.record("delete-tag:" + name)
	return nil
}

func tagActionsTestApp(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.session = tagActionsSession{fakeSession: h.app.session.(fakeSession)}
	h.app.workspaceTab = sectionTags
	h.refresh()
	return h, calls
}

func TestTagCreateFormSubmitsLightweightAndAnnotatedTags(t *testing.T) {
	for _, variant := range []struct {
		name, ref, message string
		annotated          bool
	}{
		{name: "v3.0.0", ref: "HEAD"},
		{name: "v3.1.0", ref: "feature", message: "Release notes", annotated: true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			h, calls := tagActionsTestApp(t)
			h.clickButton(t, "Create tag")
			if !h.app.showTagForm || h.app.tagRef != "HEAD" {
				t.Fatalf("create form open=%t target=%q, want HEAD", h.app.showTagForm, h.app.tagRef)
			}
			checkSubmit := func(disabled bool) {
				t.Helper()
				button, found := h.tester.AccessByRole(ui.RoleButton, "Create tag")
				if !found || button.Disabled != disabled {
					t.Fatalf("Create tag button found=%t disabled=%t, want disabled=%t", found, button.Disabled, disabled)
				}
			}
			checkSubmit(true)
			h.tester.Type(variant.name)
			h.refresh()
			if variant.annotated {
				h.clickAndSettle(t, "Target ref")
				h.tester.Key(ui.Cmd, ui.KeyA)
				h.tester.Type(variant.ref)
				h.refresh()
				h.clickAndSettle(t, "Annotated tag")
				checkSubmit(true)
				h.clickAndSettle(t, "Tag message")
				h.tester.Type(variant.message)
				h.refresh()
			}
			checkSubmit(false)
			h.clickButton(t, "Create tag")
			call := fmt.Sprintf("create-tag:%s|%s|%s|%t", variant.name, variant.ref, variant.message, variant.annotated)
			if h.app.confirm != nil {
				t.Fatal("creating the tag asked for a second confirmation after its form")
			}
			h.waitForCall(t, calls, call)
		})
	}
}

func TestTagToolbarAndMenuConfirmActions(t *testing.T) {
	for _, action := range []struct {
		item, submit, confirm, call string
		inMenu                      bool
	}{
		{"Push tag", "Push selected tag", "Continue", "push-tag:origin:build/interim", true},
		{"Delete tag", "", "Delete", "delete-tag:build/interim", true},
		{"Delete remote tag", "Delete remote tag", "Delete remote tag", "delete-remote-tag:origin:build/interim", true},
		{"Push tag", "Push selected tag", "Continue", "push-tag:origin:build/interim", false},
		{"Delete tag", "", "Delete", "delete-tag:build/interim", false},
		{"Delete remote tag", "Delete remote tag", "Delete remote tag", "delete-remote-tag:origin:build/interim", false},
		{"Push all tags", "", "Continue", "push-all-tags", false},
	} {
		entry := "toolbar"
		if action.inMenu {
			entry = "menu"
		}
		t.Run(entry+"/"+action.item, func(t *testing.T) {
			h, calls := tagActionsTestApp(t)
			if action.inMenu {
				h.rightClick(t, "build/interim")
				h.chooseMenuItem(t, action.item)
			} else {
				h.clickAndSettle(t, "build/interim")
				h.clickButton(t, action.item)
			}
			if action.submit != "" {
				if h.app.tagRemote != "origin" {
					t.Fatalf("remote = %q, want origin", h.app.tagRemote)
				}
				h.clickButton(t, action.submit)
			}
			if h.app.confirm == nil || calls.has(action.call) {
				t.Fatalf("%s did not wait for confirmation", action.item)
			}
			h.clickButton(t, action.confirm)
			h.waitForCall(t, calls, action.call)
		})
	}
}

func TestTagMenuCopiesTheClickedTag(t *testing.T) {
	h, _ := tagActionsTestApp(t)
	h.rightClick(t, "build/interim")
	h.chooseMenuItem(t, "Copy tag name")
	if got := h.tester.Clipboard(); got != "build/interim" {
		t.Fatalf("clipboard = %q, want build/interim", got)
	}
}

// Searching tags narrows the visible list but keeps the source tag selected,
// so actions and the details pane still refer to the matching tag.
func TestTagSearchFiltersWithoutChangingTheSelectedTag(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionTags
	h.refresh()

	if err := h.tester.Click("Search repository tags"); err != nil {
		t.Fatalf("focus tag search: %v", err)
	}
	h.tester.Type("interim")
	h.refresh()

	visible := h.app.visibleTags()
	if len(visible) != 1 || visible[0].tag.Name != "build/interim" {
		t.Fatalf("tag search rows = %#v, want only build/interim", visible)
	}
	if h.app.selectedTag != 1 {
		t.Fatalf("filtered selection targets source tag %d, want 1", h.app.selectedTag)
	}
	if !h.tester.HasText("Interim build") {
		t.Fatalf("filtered tag details are missing: %q", h.texts())
	}
}

// The remote forms of a tag take the keyboard when they open and Enter sends
// them on, as the click on their button does.
func TestTagRemoteFormsTakeEnter(t *testing.T) {
	for _, action := range []struct{ item, call string }{
		{"Push tag", "push-tag:origin:build/interim"},
		{"Delete remote tag", ""},
	} {
		t.Run(action.item, func(t *testing.T) {
			h, calls := tagActionsTestApp(t)
			h.clickAndSettle(t, "build/interim")
			h.clickButton(t, action.item)
			h.refresh()
			h.tester.Key(0, ui.KeyEnter)
			h.refresh()
			if h.app.confirm == nil || calls.has(action.call) && action.call != "" {
				t.Fatalf("Enter in the %s form did not ask for confirmation", action.item)
			}
		})
	}
}

// A tag seen on a commit can be pushed from there, to the only remote or to the
// one chosen.
func TestCommitMenuPushesATag(t *testing.T) {
	for _, page := range []int{sectionHistory, sectionGraph} {
		for _, remotes := range [][]string{{"origin"}, {"origin", "backup"}, nil} {
			t.Run(fmt.Sprint(page, remotes), func(t *testing.T) {
				h, calls := tagActionsTestApp(t)
				h.openSection(t, page)
				h.app.snapshot.Remotes = nil
				for _, name := range remotes {
					h.app.snapshot.Remotes = append(h.app.snapshot.Remotes, repository.Remote{Name: name})
				}
				commits := slices.Clone(h.app.visibleCommits())
				commits[1].Marks = &repository.CommitMarks{Refs: []repository.CommitRef{{Name: "build/interim", Kind: repository.CommitRefTag}}}
				h.app.snapshot.Commits, h.app.historyFilter.matches, h.app.graphFilter.matches = commits, commits, commits
				h.refresh()
				h.rightClick(t, "Initial commit")
				path := []string{"Branches and tags", "build/interim", "Push tag"}
				if len(remotes) > 1 {
					path = append(path[:2], "Push tag to", "backup")
				}
				for i, item := range path {
					// Without a remote the last one is greyed.
					if want := i < 2 || len(remotes) > 0; clickDrawnItem(h.tester, item) != want {
						t.Fatalf("menu item %q can be chosen: %t, want %t", item, !want, want)
					}
				}
				h.refresh()
				if len(remotes) == 0 {
					if !h.tester.HasText("Push tag") || h.app.confirm != nil {
						t.Fatal("without a remote, Push tag is not shown greyed")
					}
					return
				}
				call := "push-tag:" + remotes[len(remotes)-1] + ":build/interim"
				if h.app.confirm == nil || calls.has(call) {
					t.Fatal("the push did not wait for confirmation")
				}
				h.clickButton(t, "Continue")
				h.waitForCall(t, calls, call)
			})
		}
	}
}
