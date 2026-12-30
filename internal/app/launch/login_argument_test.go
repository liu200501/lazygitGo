package launch

import (
	"slices"
	"testing"
)

func TestDetachedCopyKeepsTheLoginArgument(t *testing.T) {
	for _, test := range []struct {
		name                    string
		commandLine, args, want []string
	}{
		{"login", []string{"app", loginArgument}, nil, []string{loginArgument}},
		{"path", []string{"app", "/repo"}, []string{"/repo"}, []string{"/repo"}},
		{"plain", []string{"app"}, nil, nil},
		{"unreadable", nil, []string{"."}, []string{"."}},
		{"executable of that name", []string{loginArgument, "/repo"}, []string{"/repo"}, []string{"/repo"}},
	} {
		if got := detachedArguments(test.commandLine, test.args); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}
