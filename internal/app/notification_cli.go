package app

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// `notification show` asks the open window, which has the settings and the
// system's leave to show notifications. It listens on a socket beside those of
// the background terminals, in a folder that only the user can enter.

const (
	noticeCommandGap  = time.Second
	noticeCommandWait = 5 * time.Second
)

type noticeCommand struct {
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Sound string `json:"sound,omitempty"`
	// Pane is the terminal it was asked for in, for the click.
	Pane string `json:"pane,omitempty"`
	// Do is a command for the terminals instead (terminal_cli_window.go).
	Do *windowCommand `json:"do,omitempty"`
}

type noticeCommandAnswer struct {
	Type   string `json:"type"`
	Shown  bool   `json:"shown"`
	Reason string `json:"reason"`
}

func noticeAnswer(reason string) noticeCommandAnswer {
	return noticeCommandAnswer{"notification_show", reason == "shown", reason}
}

func noticeCommandSocket(data string) string {
	return filepath.Join(data, "terminals", "window.notify")
}

func (c terminalCLI) notify(args cliArgs) (any, error) {
	// The system puts its notifications where the user has them.
	_, wrong := args.choice("position", "top-left", "top-right", "bottom-left", "bottom-right")
	sound, err := args.choice("sound", "none", "done", "request")
	if err = errors.Join(wrong, err); err != nil {
		return nil, errCLIUsage{err}
	}
	ask := noticeCommand{Title: args.operands[0], Sound: sound, Pane: os.Getenv(termhost.PaneVariable)}
	ask.Body, _ = args.last("body")
	if noticeText(ask.Title) == "" {
		return nil, cliFail("invalid_params", "notification title is empty")
	}
	conn, err := net.DialTimeout("unix", noticeCommandSocket(c.data), noticeCommandWait)
	if err != nil {
		return noticeAnswer("no_foreground_client"), nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * noticeCommandWait))
	var answer noticeCommandAnswer
	if err = json.NewEncoder(conn).Encode(ask); err == nil {
		err = json.NewDecoder(conn).Decode(&answer)
	}
	if err != nil {
		return nil, cliFail("server_unavailable", "the window did not answer: %s", err.Error())
	}
	return answer, nil
}

// answerNotificationCommands takes the notifications that commands ask for,
// until the window closes.
func (s *shell) answerNotificationCommands() {
	if s.pathUserData == "" {
		return
	}
	path := noticeCommandSocket(s.pathUserData)
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		conn.Close()
		return // another window has these data
	}
	// What a window that ended without tidying up left.
	_ = os.Remove(path)
	listener, err := net.Listen("unix", path)
	if err != nil {
		return // as where the path is too long for a socket
	}
	s.stopNoticeCommands = func() { listener.Close() }
	go func() {
		defer safego.Recover()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.answerNotificationCommand(conn)
		}
	}()
}

func (s *shell) answerNotificationCommand(conn net.Conn) {
	defer safego.Recover()
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * noticeCommandWait))
	var ask noticeCommand
	if json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&ask) != nil {
		return
	}
	if ask.Do != nil {
		_ = conn.SetDeadline(time.Now().Add(windowCommandWait + noticeCommandWait))
		_ = json.NewEncoder(conn).Encode(s.answerWindowCommand(*ask.Do))
		return
	}
	answers := make(chan noticeCommandAnswer, 1)
	s.postMain(func() { answers <- noticeAnswer(s.showCommandNotice(ask)) })
	answer := noticeAnswer("busy")
	select {
	case answer = <-answers:
	case <-time.After(noticeCommandWait):
	}
	_ = json.NewEncoder(conn).Encode(answer)
}

// showCommandNotice shows a notification a command asks for, and says "shown",
// or why not.
func (s *shell) showCommandNotice(ask noticeCommand) string {
	n := s.notices
	if s.currentSettings().DesktopNotificationsOff || !n.supported() || n.status == noticeStatusDenied {
		return "disabled"
	}
	if time.Since(s.noticeCommanded) < noticeCommandGap {
		return "rate_limited"
	}
	if n.waiting >= maxNoticesWaiting {
		return "busy"
	}
	s.noticeCommanded = time.Now()
	id := noticeCommandKind + ":" + ask.Pane
	for _, entry := range s.terminals.shellEntries() {
		if ask.Pane != "" && entry.ref.ID == ask.Pane {
			id = noticeTerminal + ":" + entry.key
		}
	}
	n.show(desktopNotice{id: id, group: id, title: ask.Title, body: strings.TrimSpace(ask.Body)})
	switch ask.Sound {
	case "done":
		s.soundAgentNews(newsDone)
	case "request":
		s.soundAgentNews(newsWaiting)
	}
	return "shown"
}
