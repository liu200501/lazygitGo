package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// serverStopWait is how long the background process has to end, as herdr's.
const serverStopWait = 15 * time.Second

const serverUsage = `usage: lazygitgo server stop              end the background terminals and their process
       lazygitgo status server [--json]   show the background process and its terminals
`

const appUsage = `Usage: lazygitgo [<repository-path>]      open a repository, or the app
       lazygitgo <command>

Commands for the terminals that lazygitGo keeps in the background:
  agent         list, get, start, read, wait, prompt, send-keys, rename, focus
  pane          list, get, current, read, run, send-text, send-keys, wait-output,
                split, layout, focus, resize, swap, move, zoom, rename, close
  tab           list, create, get, focus, rename, close
  workspace     list, create, get, focus, rename, close
  integration   status, install, uninstall
  notification  show
  status        server [--json]   show the background process and its terminals
  server        stop              end the background terminals and their process

"lazygitgo agent --help" and "lazygitgo pane --help" have the rest.
`

// runHelpCommand answers --help, which opens no window. The command of macOS,
// resources/darwin/lazygitgo, has the same text.
func runHelpCommand(args []string, stdout, stderr io.Writer) (code int, handled bool) {
	if len(args) != 1 || args[0] != "--help" && args[0] != "-h" {
		return 0, false
	}
	stdout, _, done := commandOutput(stdout, stderr)
	defer done()
	fmt.Fprint(stdout, appUsage)
	return 0, true
}

// runServerCommand handles `server stop` and `status server`, which are named
// and answer as herdr's: 0 for done, 1 for a failure, as when there is nothing
// to stop, and 2 for a command that is none. One word alone is a folder to open.
func runServerCommand(args []string, stdout, stderr io.Writer) (code int, handled bool) {
	if len(args) < 2 || args[0] != "server" && args[0] != "status" {
		return 0, false
	}
	stdout, stderr, done := commandOutput(stdout, stderr)
	defer done()
	command := strings.Join(args, " ")
	switch command {
	case "server stop", "status server", "status server --json":
	case "server help", "server --help", "server -h", "status help", "status --help", "status -h":
		fmt.Fprint(stdout, serverUsage)
		return 0, true
	default:
		fmt.Fprint(stderr, serverUsage)
		return 2, true
	}
	dir, err := datadir.ResolveDataDir("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1, true
	}
	store := termhost.Store{Dir: filepath.Join(dir, "terminals")}
	if command == "server stop" {
		return stopServer(store, stdout, stderr), true
	}
	return tellServer(store, command != "status server", stdout, stderr), true
}

func stopServer(store termhost.Store, stdout, stderr io.Writer) int {
	// This may run in one of the terminals it ends.
	termhost.OutliveHangup()
	ctx, cancel := context.WithTimeout(context.Background(), serverStopWait)
	defer cancel()
	hosts, left := store.Stop(ctx)
	switch {
	case hosts == 0:
		fmt.Fprintf(stderr, "server is not running: no background terminals in %s\n", store.Dir)
		return 1
	case len(left) > 0:
		for _, host := range left {
			fmt.Fprintf(stderr, "server did not stop: %s\n", store.Path(host))
		}
		return 1
	}
	fmt.Fprintln(stdout, "server stopped")
	return 0
}

// serverStatus is what `status server --json` prints.
type serverStatus struct {
	Status    string           `json:"status"`
	Running   bool             `json:"running"`
	Sockets   []string         `json:"sockets"`
	Silent    []string         `json:"unreachable"`
	Terminals []serverTerminal `json:"terminals"`
}

type serverTerminal struct {
	Folder  string    `json:"folder"`
	Title   string    `json:"title"`
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
}

func tellServer(store termhost.Store, asJSON bool, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), serverStopWait)
	defer cancel()
	hosts, shells, silent := store.Hosts(ctx)
	status := serverStatus{Status: "not running", Running: len(hosts)+len(silent) > 0, Sockets: []string{}, Silent: []string{}, Terminals: []serverTerminal{}}
	if status.Running {
		status.Status = "running"
	}
	for _, host := range hosts {
		status.Sockets = append(status.Sockets, store.Path(host))
	}
	for _, host := range silent {
		status.Silent = append(status.Silent, store.Path(host))
	}
	for _, info := range shells {
		status.Terminals = append(status.Terminals, serverTerminal{info.Dir, info.Title, info.PID, info.Started})
	}
	if asJSON {
		out := json.NewEncoder(stdout)
		out.SetIndent("", "  ")
		if err := out.Encode(status); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	fmt.Fprintln(stdout, "status:", status.Status)
	for _, socket := range status.Sockets {
		fmt.Fprintln(stdout, "socket:", socket)
	}
	for _, socket := range status.Silent {
		fmt.Fprintln(stdout, "socket:", socket, "(does not answer)")
	}
	fmt.Fprintln(stdout, "terminals:", len(shells))
	for _, info := range shells {
		// What a program calls itself must not write to this terminal.
		fmt.Fprintln(stdout, "  "+strings.TrimSpace(printable(info.Dir)+"  "+printable(info.Title)))
	}
	return 0
}

func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, text)
}
