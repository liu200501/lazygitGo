package app

import (
	"reflect"
	"testing"
)

func TestCommitCoAuthorsReadsTheTrailerParagraph(t *testing.T) {
	message := "Fix the thing\n\nLonger explanation.\nCo-authored-by: Not A Trailer <no@example.com>\n\nCo-authored-by: Ada Lovelace <ada@example.com>\nco-authored-by: Grace Hopper <grace@example.com>\nSigned-off-by: Me <me@example.com>\n"
	want := []coAuthor{{"Ada Lovelace", "ada@example.com"}, {"Grace Hopper", "grace@example.com"}}
	if got := commitCoAuthors(message); !reflect.DeepEqual(got, want) {
		t.Fatalf("co-authors = %#v, want %#v", got, want)
	}
}

func TestCommitCoAuthorsKeepsEachPersonOnceAndSkipsWhatIsNotAnAddress(t *testing.T) {
	message := "Subject\n\nCo-authored-by: Ada <ada@example.com>\nCo-authored-by: Ada <ADA@example.com>\nCo-authored-by: not an address\nCo-authored-by: <bare@example.com>"
	want := []coAuthor{{"Ada", "ada@example.com"}, {"", "bare@example.com"}}
	if got := commitCoAuthors(message); !reflect.DeepEqual(got, want) {
		t.Fatalf("co-authors = %#v, want %#v", got, want)
	}
}

func TestCommitCoAuthorsOfAMessageWithoutTrailers(t *testing.T) {
	for _, message := range []string{"", "Subject only", "Subject\n\nA body without trailers.\r\n"} {
		if got := commitCoAuthors(message); len(got) != 0 {
			t.Errorf("%q: co-authors = %#v, want none", message, got)
		}
	}
	if got := commitCoAuthors("Subject\r\n\r\nCo-authored-by: Ada <ada@example.com>\r\n"); len(got) != 1 {
		t.Errorf("CRLF message: co-authors = %#v, want one", got)
	}
}

func TestCoAuthorLabel(t *testing.T) {
	for p, want := range map[coAuthor]string{
		{"Ada", "ada@example.com"}: "Ada <ada@example.com>",
		{"", "ada@example.com"}:    "ada@example.com",
		{"Ada", ""}:                "Ada",
	} {
		if got := p.label(); got != want {
			t.Errorf("%#v label = %q, want %q", p, got, want)
		}
	}
}
