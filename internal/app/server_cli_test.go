package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

func TestHelpCommand(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{nil, {"help"}, {"--help", "x"}} {
		if _, handled := runHelpCommand(args, &out, &out); handled {
			t.Errorf("%q is no question for help", args)
		}
	}
	if code, handled := runHelpCommand([]string{"--help"}, &out, &out); code != 0 || !handled {
		t.Fatalf("help: %d, %v", code, handled)
	}
	for _, command := range terminalCommands {
		if _, name, _ := strings.Cut(command.name, " "); !strings.Contains(out.String(), name) {
			t.Errorf("help does not name %q", command.name)
		}
	}
	launcher, err := os.ReadFile("../../resources/darwin/lazygitgo")
	if err != nil || !strings.Contains(strings.ReplaceAll(string(launcher), "\r\n", "\n"), appUsage) {
		t.Errorf("the command of macOS has another text: %v", err)
	}
}

func TestServerCommands(t *testing.T) {
	data, root := keptTerminalFolders(t)
	t.Setenv(datadir.DataDirEnvironment, data)
	run := func(args ...string) (int, string, string) {
		t.Helper()
		var out, errs bytes.Buffer
		code, handled := runServerCommand(args, &out, &errs)
		if !handled {
			t.Fatalf("%q was not taken", args)
		}
		return code, out.String(), errs.String()
	}
	for _, args := range [][]string{nil, {"."}, {"server"}, {"status"}, {"hook", "run"}} {
		if _, handled := runServerCommand(args, nil, nil); handled {
			t.Errorf("%q is no command", args)
		}
	}
	if code, _, errs := run("server", "stop", "now"); code != 2 || !strings.Contains(errs, "usage") {
		t.Errorf("a wrong command: %d, %q", code, errs)
	}
	if code, out, _ := run("server", "--help"); code != 0 || !strings.Contains(out, "server stop") {
		t.Errorf("help: %d, %q", code, out)
	}
	if code, out, _ := run("status", "server"); code != 0 || !strings.HasPrefix(out, "status: not running\n") {
		t.Errorf("with nothing running: %d, %q", code, out)
	}
	if code, _, errs := run("server", "stop"); code != 1 || !strings.Contains(errs, "not running") {
		t.Errorf("nothing to stop: %d, %q", code, errs)
	}
	store := termhost.Store{Dir: filepath.Join(data, "terminals")}
	conn, err := store.Open(context.Background(), root, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if code, out, _ := run("status", "server"); code != 0 || !strings.HasPrefix(out, "status: running\n") || !strings.Contains(out, "terminals: 1\n  "+root) {
		t.Errorf("status: %d, %q", code, out)
	}
	code, out, _ := run("status", "server", "--json")
	var status serverStatus
	if err := json.Unmarshal([]byte(out), &status); err != nil || code != 0 || !status.Running || len(status.Sockets) != 1 || len(status.Terminals) != 1 || status.Terminals[0].Folder != root {
		t.Errorf("json: %d, %v, %q", code, err, out)
	}
	if code, out, errs := run("server", "stop"); code != 0 || out != "server stopped\n" {
		t.Errorf("stop: %d, %q, %q", code, out, errs)
	}
	if hosts, _, silent := store.Hosts(context.Background()); len(hosts)+len(silent) != 0 {
		t.Errorf("still there: %v, %v", hosts, silent)
	}
}
