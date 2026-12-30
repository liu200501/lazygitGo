package forge

import (
	"encoding/json"
	"testing"
)

// A comment on several lines may begin at a line that is removed and end at one
// both sides have, and the other way round.
func TestGitLabCommentOnSeveralLines(t *testing.T) {
	for name, test := range map[string]struct {
		position    string
		start, line int
		old         bool
	}{
		"both sides":       {`"old_line":10,"new_line":11,"line_range":{"start":{"old_line":8,"new_line":9}}`, 9, 11, false},
		"added":            {`"old_line":null,"new_line":11,"line_range":{"start":{"old_line":null,"new_line":9}}`, 9, 11, false},
		"to a removed":     {`"old_line":9,"new_line":null,"line_range":{"start":{"old_line":8,"new_line":9}}`, 8, 9, true},
		"from a removed":   {`"old_line":10,"new_line":10,"line_range":{"start":{"old_line":9}}`, 9, 10, true},
		"removed to added": {`"old_line":null,"new_line":4,"line_range":{"start":{"old_line":9}}`, 0, 4, false},
	} {
		var note gitlabNote
		if err := json.Unmarshal([]byte(`{"id":1,"position":{"new_path":"a","old_path":"a",`+test.position+`}}`), &note); err != nil {
			t.Fatal(err)
		}
		if got := gitlabComment(note); got.StartLine != test.start || got.Line != test.line || got.OldSide != test.old {
			t.Errorf("%s: %d-%d, old %v", name, got.StartLine, got.Line, got.OldSide)
		}
	}
}
