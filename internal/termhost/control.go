package termhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// What the commands of the app do with a shell without a window: read what it
// shows, and type into it. They follow herdr's src/app/api_helpers.rs.

// PaneVariable tells the programs in a kept shell its ID.
const PaneVariable = "LAZYGITGO_PANE_ID"

// WorkspaceVariable tells them the root it was opened for, and ProgramVariable
// the app's program, for its commands.
const (
	WorkspaceVariable = "LAZYGITGO_WORKSPACE_ID"
	ProgramVariable   = "LAZYGITGO_BIN"
)

// MaxLines is the most that is read at once.
const MaxLines = 1000

// Input is what to type into a shell.
type Input struct {
	// Text is pasted, for a program that asks pastes to be marked, or is sent
	// as it is if Raw.
	Text string `json:"text,omitempty"`
	Raw  bool   `json:"raw,omitempty"`
	// Before are bytes that go ahead of the text.
	Before []byte `json:"before,omitempty"`
	// After are bytes that follow it at once.
	After []byte `json:"after,omitempty"`
	// Wait is the time between the text and the keys: an agent may take an Enter
	// that comes with a paste for part of it.
	Wait time.Duration `json:"wait,omitempty"`
	Keys []string      `json:"keys,omitempty"`
}

// ErrOldHost is returned for a shell whose host is of a version that cannot do
// what is asked.
var ErrOldHost = errors.New("this terminal was started by an older version of lazygitGo, which cannot do this; open a new terminal")

func paneEnvironment(environment []string, id, root, token string) []string {
	kept := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if name, _, _ := strings.Cut(entry, "="); name != PaneVariable && name != WorkspaceVariable && name != resumeVariable {
			kept = append(kept, entry)
		}
	}
	return append(kept, PaneVariable+"="+id, WorkspaceVariable+"="+root, resumeVariable+"="+token)
}

// LastLines are the last lines of a text, and whether there were more.
func LastLines(text string, count int) (string, bool) {
	text = strings.TrimRight(text, "\r\n")
	at := len(text)
	for range count {
		if at = strings.LastIndexByte(text[:at], '\n'); at < 0 {
			return text, false
		}
	}
	return text[at+1:], true
}

func (s *session) read(lines int, ansi bool) (string, bool, error) {
	body, err := s.screen.get(screenQuery{Op: askRead, Lines: lines, ANSI: ansi}, queryWait)
	var read screenText
	if err == nil {
		err = json.Unmarshal(body, &read)
	}
	return read.Text, read.Cut, err
}

// errInputFull is returned for a program that does not read what is typed.
var errInputFull = errors.New("the program in the terminal does not read what is typed")

// typeIn types into the shell, whether a window shows it or not.
func (s *session) typeIn(in Input) error {
	var modes screenModes
	if body, err := s.screen.get(screenQuery{Op: askModes}, queryWait); err == nil {
		_ = json.Unmarshal(body, &modes)
	}
	var keys []byte
	for _, key := range in.Keys {
		typed, ok := keyBytes(key, modes.Arrows)
		if !ok {
			return fmt.Errorf("unsupported key %s", key)
		}
		keys = append(keys, typed...)
	}
	text := append([]byte(nil), in.Before...)
	switch {
	case in.Text == "":
	case !in.Raw && modes.Paste:
		// The text cannot end the paste itself.
		text = append(text, "\x1b[200~"+strings.ReplaceAll(in.Text, "\x1b[201~", "")+"\x1b[201~"...)
	default:
		text = append(text, in.Text...)
	}
	text = append(text, in.After...)
	if in.Wait <= 0 {
		return typed(s.input.push(append(text, keys...)))
	}
	if err := typed(s.input.push(text)); err != nil {
		return err
	}
	time.Sleep(min(in.Wait, 2*time.Second))
	return typed(s.input.push(keys))
}

func typed(ok bool) error {
	if ok {
		return nil
	}
	return errInputFull
}

var namedKeys = map[string]string{
	"enter": "\r", "return": "\r", "tab": "\t", "esc": "\x1b", "escape": "\x1b", "space": " ", "plus": "+", "minus": "-",
	"backspace": "\x7f", "bs": "\x7f", "backtab": "\x1b[Z", "shift+tab": "\x1b[Z", "delete": "\x1b[3~", "del": "\x1b[3~", "insert": "\x1b[2~",
	"pageup": "\x1b[5~", "pagedown": "\x1b[6~", "ctrl+space": "\x00",
	"f1": "\x1bOP", "f2": "\x1bOQ", "f3": "\x1bOR", "f4": "\x1bOS", "f5": "\x1b[15~", "f6": "\x1b[17~", "f7": "\x1b[18~", "f8": "\x1b[19~",
	"f9": "\x1b[20~", "f10": "\x1b[21~", "f11": "\x1b[23~", "f12": "\x1b[24~",
}

var cursorKeys = map[string]string{"up": "A", "down": "B", "right": "C", "left": "D", "home": "H", "end": "F"}

// keyBytes is what a terminal sends for a key, such as "enter", "ctrl+c" or
// "y". application says the program asked for the arrows' other form.
func keyBytes(key string, application bool) ([]byte, bool) {
	key = strings.TrimSpace(key)
	if utf8.RuneCountInString(key) == 1 {
		return []byte(key), true
	}
	name := strings.ToLower(key)
	if name == "c-c" {
		name = "ctrl+c"
	}
	if typed, ok := namedKeys[name]; ok {
		return []byte(typed), true
	}
	if letter, ok := cursorKeys[name]; ok {
		if application {
			return []byte("\x1bO" + letter), true
		}
		return []byte("\x1b[" + letter), true
	}
	modifier, rest, ok := strings.Cut(name, "+")
	if !ok {
		return nil, false
	}
	switch modifier {
	case "alt", "option", "meta":
		// The key itself keeps its case.
		typed, ok := keyBytes(key[len(modifier)+1:], false)
		return append([]byte{0x1b}, typed...), ok
	case "shift":
		if len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z' {
			return []byte(strings.ToUpper(rest)), true
		}
	case "ctrl", "control":
		if len(rest) == 1 && (rest[0] >= 'a' && rest[0] <= 'z' || strings.Contains(`[\]^_`, rest)) {
			return []byte{rest[0] & 0x1f}, true
		}
	}
	for at, name := range [...]string{"shift", "alt", "", "ctrl"} {
		// Shift is 2, Alt 3 and Ctrl 5.
		if letter, ok := cursorKeys[rest]; ok && name != "" && modifier == name {
			return []byte(fmt.Sprintf("\x1b[1;%d%s", at+2, letter)), true
		}
	}
	return nil, false
}

// KnownKey says whether Input.Keys may have the key.
func KnownKey(key string) bool {
	_, ok := keyBytes(key, false)
	return ok
}

func (s Store) control(ctx context.Context, ref Ref, ask request) (reply, error) {
	ask.ID = ref.ID
	conn, _, answer, err := s.ask(ctx, ref.Host, ask)
	if err != nil {
		if strings.HasPrefix(answer.Error, "unknown request") {
			err = ErrOldHost
		}
		return answer, err
	}
	conn.Close()
	return answer, nil
}

// ReadText is the end of what a shell shows and showed before, with the lines
// it wrapped joined, or its screen for no lines. more says there was more, and
// ansi keeps the colors.
func (s Store) ReadText(ctx context.Context, ref Ref, lines int, ansi bool) (text string, more bool, err error) {
	answer, err := s.control(ctx, ref, request{Op: opRead, Lines: lines, ANSI: ansi})
	return answer.Text, answer.Cut, err
}

// Show is a shell with its screen.
func (s Store) Show(ctx context.Context, ref Ref) (Info, error) {
	shells, err := s.list(ctx, ref.Host, []string{ref.ID})
	for _, info := range shells {
		if info.Ref == ref {
			return info, nil
		}
	}
	if err == nil {
		err = ErrGone
	}
	return Info{}, err
}

// Shows are all shells with their screens, and the hosts that did not answer.
func (s Store) Shows(ctx context.Context) (all []Info, silent []string) {
	for _, host := range s.sockets() {
		shells, err := s.list(ctx, host, nil)
		if err == nil && len(shells) > 0 {
			ids := make([]string, len(shells))
			for i, info := range shells {
				ids[i] = info.ID
			}
			shells, err = s.list(ctx, host, ids)
		}
		if err != nil && !errors.Is(err, ErrGone) {
			silent = append(silent, host)
		}
		all = append(all, shells...)
	}
	return all, silent
}

// Type types into a shell.
func (s Store) Type(ctx context.Context, ref Ref, in Input) error {
	_, err := s.control(ctx, ref, request{Op: opInput, Input: &in})
	return err
}

// Name gives the agent that runs as pid in the shell a name, "" for none.
func (s Store) Name(ctx context.Context, ref Ref, name string, pid int) error {
	return s.NameStarted(ctx, ref, name, pid, "")
}

// NameStarted is Name for an agent that the one in the shell parent has started.
// A host of an older version keeps the name only.
func (s Store) NameStarted(ctx context.Context, ref Ref, name string, pid int, parent string) error {
	_, err := s.control(ctx, ref, request{Op: opName, Name: name, PID: pid, Parent: parent})
	return err
}

// Pin keeps the agent of process pid at the top of the lists for as long as it
// runs, and 0 lets go of it. Hosts of an older version cannot (ErrOldHost).
func (s Store) Pin(ctx context.Context, ref Ref, pid int) error {
	_, err := s.control(ctx, ref, request{Op: opPin, PID: pid})
	return err
}
