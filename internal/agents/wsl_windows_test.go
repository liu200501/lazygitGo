package agents

import (
	"strings"
	"testing"
)

func TestDistributionOf(t *testing.T) {
	for line, want := range map[string]string{
		"": "", "-d Ubuntu": "Ubuntu", "--distribution=Debian --cd ~": "Debian", "--cd /x --distribution Arch": "Arch", "-e tool -d x": "", "make -d": "", "-d": "",
	} {
		if got := distributionOf(strings.Fields(line)); got != want {
			t.Errorf("%q = %q, want %q", line, got, want)
		}
	}
}
