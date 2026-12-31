package app

import "testing"

func TestTabWidths(t *testing.T) {
	cases := []struct {
		pinned, rest int
		room         float32
		want         float32
	}{
		{0, 2, 1000, tabMaxWidth},
		{0, 8, 1000, 121.5},
		{0, 50, 1000, tabMinWidth},
		{0, 50, 0, tabMinWidth},
	}
	for _, test := range cases {
		s := &shell{}
		for i := range test.pinned + test.rest {
			s.tabs = append(s.tabs, &tab{pinned: i < test.pinned})
		}
		widths := s.tabWidths(test.room)
		if len(widths) != len(s.tabs) {
			t.Fatalf("got %d widths for %d tabs", len(widths), len(s.tabs))
		}
		for _, got := range widths {
			if got < test.want-0.01 || got > test.want+0.01 {
				t.Errorf("%d pinned and %d others in %v: width %v, want %v", test.pinned, test.rest, test.room, got, test.want)
			}
		}
	}
}

func TestRepositoryLimitStaysInItsRange(t *testing.T) {
	for chosen, want := range map[int]int{0: 50, 1: 5, 5: 5, 65: 65, 100: 100, 5000: 100} {
		if got := normalizeRepositoryLimit(chosen); got != want {
			t.Errorf("a choice of %d allows %d, want %d", chosen, got, want)
		}
	}
	s := &shell{settings: appSettings{RepositoryLimit: 20}}
	if got := s.repositoryLimit(); got != 20 {
		t.Errorf("the shell allows %d, want the chosen 20", got)
	}
}
