package repository

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
)

// openingConfigKeys are the settings the first status asks for, each of which
// would start Git and wait for it before the status itself is started.
var openingConfigKeys = []string{"status.showUntrackedFiles", "core.commentChar"}

// configAhead answers the first question for each of openingConfigKeys from one
// read made while the repository opened. A later one is asked of Git: by then
// the user may have changed the setting.
type configAhead struct {
	mu     sync.Mutex
	values map[string]string // by the key in lower case, nil when not read
	asked  map[string]bool
}

// read asks for all of them at once, from inside the repository.
func (c *configAhead) read(dir string) {
	pattern := "^(" + strings.ToLower(strings.ReplaceAll(strings.Join(openingConfigKeys, "|"), ".", `\.`)) + ")$"
	cmd := exec.Command("git", "config", "--null", "--get-regexp", pattern)
	cmd.Dir = dir
	out, err := runHiddenGitConfigCmd(cmd)
	if err != nil && !errors.Is(err, errGitConfigUnset) {
		return
	}
	values := map[string]string{}
	for entry := range strings.SplitSeq(out, "\x00") {
		// The last one counts, as with --get.
		if key, value, _ := strings.Cut(entry, "\n"); key != "" {
			values[key] = value
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values, c.asked = values, map[string]bool{}
}

// run is the runner of the session's configuration.
func (c *configAhead) run(cmd *exec.Cmd) (string, error) {
	if len(cmd.Args) == 5 && cmd.Args[2] == "--get" && cmd.Args[3] == "--null" {
		if value, set, known := c.take(cmd.Args[4]); known && set {
			return value, nil
		} else if known {
			return "", errGitConfigUnset
		}
	}
	return runHiddenGitConfigCmd(cmd)
}

func (c *configAhead) take(key string) (value string, set, known bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil || c.asked[key] {
		return "", false, false
	}
	for _, one := range openingConfigKeys {
		if one == key {
			c.asked[key] = true
			value, set = c.values[strings.ToLower(key)]
			return value, set, true
		}
	}
	return "", false, false
}
