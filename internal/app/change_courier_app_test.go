package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChangeCourierPreviewsAndAppliesThroughTargetSession(t *testing.T) {
	calls := &callRecorder{}
	target := &courierTargetSession{fakeSession: fakeSession{calls: calls}, preview: repository.PatchPreview{
		Clean: true, Files: []repository.PatchFile{{Path: "one.txt", Additions: 1, Deletions: 1}},
	}}
	h, calls := courierTestApp(t, target, nil)
	h.app.openChangeCourier(fakeWorkingTreePatch, "Custom Patch · 1 file")
	h.waitFor(t, "destination preview", func() bool { return h.app.courier.preview != nil })
	if h.app.courier.preview == nil || !h.app.courier.preview.Clean || h.app.courier.destination != "/work/feature" {
		t.Fatalf("courier preview = %#v at %q", h.app.courier.preview, h.app.courier.destination)
	}
	for _, call := range []string{"courier-open:/work/feature", "courier-target-preview:" + fakeWorkingTreePatch} {
		if !calls.has(call) {
			t.Fatalf("missing %q in %v", call, calls.all())
		}
	}
	if err := h.tester.Click("Send as unstaged changes"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "courier apply", func() bool { return !h.app.actionBusy && !h.app.courier.open })
	if !calls.has("courier-target-apply:" + fakeWorkingTreePatch) {
		t.Fatalf("target did not apply frozen patch: %v", calls.all())
	}
	if h.app.courier.open || h.app.actionBusy {
		t.Fatalf("courier did not finish: %#v", h.app.courier)
	}
	for _, call := range calls.all() {
		if call == "custom-apply:"+fakeWorkingTreePatch {
			t.Fatal("source session applied the courier patch")
		}
	}
}

func TestChangeCourierConflictHasNoApplyAction(t *testing.T) {
	calls := &callRecorder{}
	target := &courierTargetSession{fakeSession: fakeSession{calls: calls}, preview: repository.PatchPreview{
		Clean: false, Diagnostic: "one.txt already changed",
	}}
	h, calls := courierTestApp(t, target, nil)
	h.app.openChangeCourier(fakeWorkingTreePatch, "Current hunk · one.txt")
	h.waitFor(t, "conflicted destination", func() bool { return h.app.courier.preview != nil })
	if !h.tester.HasText("Destination conflicts with these changes") || h.tester.HasText("Send as unstaged changes") {
		t.Fatal("conflicted destination did not restrict the dialog to dismissal")
	}
	h.app.beginCourierApply()
	h.settle(t)
	for _, call := range calls.all() {
		if call == "courier-target-apply:"+fakeWorkingTreePatch {
			t.Fatal("conflicted preview reached ApplyPatch")
		}
	}
}
