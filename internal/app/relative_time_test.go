package app

import (
	"testing"
	"time"
)

func TestRelativeTimesSayFuture(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		ahead time.Duration
		want  string
	}{{30 * time.Second, "just now"}, {time.Hour, "in the future"}} {
		at := now.Add(c.ahead)
		for name, got := range map[string]string{
			"relTime":               relTime(at.Unix()),
			"relativeTime":          relativeTime(at),
			"codeBlameRelativeTime": codeBlameRelativeTime(at.Unix()),
		} {
			if got != c.want {
				t.Errorf("%s(now+%v) = %q, want %q", name, c.ahead, got, c.want)
			}
		}
	}
}
