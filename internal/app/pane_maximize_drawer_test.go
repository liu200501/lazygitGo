package app

import "testing"

func TestMaximizeInFileHistoryDrawerFoldsOnlyTheDrawerColumns(t *testing.T) {
	t.Parallel()
	a := &app{workspaceTab: sectionHistory, fileHistoryOpen: true}
	a.fileHistoryFilesCollapsed = true
	a.toggleMaximizePane()
	if a.navPaneCollapsed || a.workspacePaneCollapsed[sectionHistory] {
		t.Fatal("the page behind the drawer was folded")
	}
	if !a.fileHistoryCommitsCollapsed || !a.fileHistoryFilesCollapsed {
		t.Fatal("the drawer's columns were not folded")
	}
	a.toggleMaximizePane()
	if a.fileHistoryCommitsCollapsed || !a.fileHistoryFilesCollapsed {
		t.Fatal("restore did not return each column to its earlier state")
	}
}
