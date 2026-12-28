package app

import (
	"bytes"
	"testing"
)

func TestRewriteShiftEnter(t *testing.T) {
	press := []byte("\x1b[13;0;13;1;16;1_")
	release := []byte("\x1b[13;0;13;0;16;1_")
	cases := []struct {
		name string
		in   []byte
		want []byte
	}{
		{"press becomes raw line feed", press, []byte("\n")},
		{"release is dropped", release, nil},
		{"press and release together", append(append([]byte(nil), press...), release...), []byte("\n")},
		{"plain enter is untouched", []byte("\x1b[13;0;13;1;0;1_\x1b[13;0;13;0;0;1_"), []byte("\x1b[13;0;13;1;0;1_\x1b[13;0;13;0;0;1_")},
		{"ordinary text is untouched", []byte("hello\r\n"), []byte("hello\r\n")},
	}
	for _, tc := range cases {
		if got := rewriteShiftEnter(tc.in); !bytes.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
