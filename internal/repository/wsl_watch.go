package repository

import (
	"bufio"
	"context"

	"github.com/FleetingEcho/flit/wsl"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// wslWatchScript prints one checksum of the repository's state every two
// seconds: what Git reports, the refs, the changed files' times and sizes, and
// the Git directory's entries. Git leaves ignored folders alone, so their size
// costs nothing. It ends when nobody reads it any more.
const wslWatchScript = `export GIT_OPTIONAL_LOCKS=0 LC_ALL=C
g=$(git rev-parse --git-dir) || exit 1
while :; do
	sum=$({
		git status --porcelain=v2 --branch -z
		git for-each-ref
		git ls-files -z --modified --others --exclude-standard | xargs -0 -r stat -c '%y %s %a %n' --
		ls "$g"
		stat -L -c '%y %s' "$g/config"
	} 2>/dev/null | cksum)
	echo "$sum" || exit
	sleep 2
done`

// watchWSLRepository watches from inside the distribution, because Windows
// cannot watch a folder on its share. It needs nothing beyond Git and the
// shell's own tools.
func watchWSLRepository(ctx context.Context, distro, dir string) (<-chan struct{}, error) {
	lines, stop, err := wsl.StartScript(ctx, distro, dir, wslWatchScript, bufio.ScanLines)
	if err != nil {
		return nil, err
	}
	changes := make(chan struct{}, 1)
	go func() {
		defer safego.Recover()
		defer close(changes)
		defer stop()
		for last := lines.Text(); lines.Scan(); {
			if state := lines.Text(); state != last {
				last = state
				select {
				case changes <- struct{}{}:
				default:
				}
			}
		}
	}()
	return debounceRepositoryEvents(changes), nil
}
