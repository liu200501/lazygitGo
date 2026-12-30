package repository

import "testing"

func TestUnsetJJAuthorBlanksOnlyThePlaceholder(t *testing.T) {
	if unsetJJAuthor("JJ_EMPTY_STRING") != "" {
		t.Fatal("placeholder should become empty")
	}
	if unsetJJAuthor("Ada") != "Ada" {
		t.Fatal("real names must pass through")
	}
}
