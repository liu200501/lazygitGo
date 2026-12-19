package app

import (
	"strings"
	"testing"
)

func TestThemeJSONRejectsUnsupportedFieldsAndNames(t *testing.T) {
	a := newApp(nil)
	a.openThemeEditor()
	for _, test := range []struct{ text, problem string }{
		{`{`, "Enter valid theme JSON"},
		{`{"name":"Sample","base":"dark","colors":{"accent":"#123456"},"typo":true}`, "Enter valid theme JSON"},
		{`{"name":"Sample","base":"dark","colors":{"accent":"#123456"}} {}`, "Enter valid theme JSON"},
		{`{"name":"Sample","base":"blue","colors":{"accent":"#123456"}}`, "Base must be"},
		{`{"name":"Sample","base":"dark","colors":{"accented":"#123456"}}`, "Unknown theme color"},
		{`{"name":"Sample","base":"dark","colors":{}}`, "Provide at least one"},
		{`{"name":"System","base":"dark","colors":{"accent":"#123456"}}`, "built-in theme"},
	} {
		if _, problem := a.validateThemeJSON(test.text); !strings.Contains(problem, test.problem) {
			t.Errorf("validateThemeJSON(%s) = %q, want %q", test.text, problem, test.problem)
		}
	}
}
