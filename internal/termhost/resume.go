package termhost

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A program may tell its terminal by which command it is taken up again where it
// is now (OSC 7577, as Pi does). What a terminal shows may come from anywhere, so
// a report counts only with a code made from a secret that the shell was given.
// The form is that of herdr-core (https://github.com/herdrdev/herdr-core,
// src/resume/protocol.rs, Apache License 2.0), rewritten in Go. A report starts
// nothing by itself.

// resumeVariable has the secret.
const resumeVariable = "OSC7577_TOKEN"

const (
	resumeOpen = "\x1b]7577;"
	// resumeLimit bounds a whole report, resumeWords the words of its command.
	resumeLimit = 8192
	resumeWords = 64
	// resumeClock is how far the program's clock may be from this one.
	resumeClock = 60 * time.Second
	// maxResumes is how many programs of one shell are remembered.
	maxResumes = 32
)

// ResumeReport is how the program of a process is taken up again.
type ResumeReport struct {
	PID     int      `json:"pid"`
	Command []string `json:"command"`
	Folder  string   `json:"folder,omitempty"`
}

// resumeReports follows the output of one shell.
type resumeReports struct {
	token string
	// part is a report that has not come whole yet.
	part []byte
	list []ResumeReport
	// said is the time of each process's last report: an older one is a replay.
	said map[int]int64
}

// feed looks through output, and says whether the list became another.
func (r *resumeReports) feed(p []byte, now time.Time) bool {
	if r.token == "" || len(r.part) == 0 && bytes.IndexByte(p, 0x1b) < 0 {
		return false
	}
	changed := false
	data := append(r.part, p...)
	r.part = nil
	for {
		at := bytes.IndexByte(data, 0x1b)
		if at < 0 {
			return changed
		}
		data = data[at:]
		if len(data) < len(resumeOpen) {
			if strings.HasPrefix(resumeOpen, string(data)) {
				r.part = bytes.Clone(data)
				return changed
			}
			data = data[1:]
			continue
		}
		if string(data[:len(resumeOpen)]) != resumeOpen {
			data = data[1:]
			continue
		}
		body := data[len(resumeOpen):]
		end := bytes.IndexAny(body, "\x07\x18\x1a\x1b")
		if end < 0 || body[end] == 0x1b && end+1 == len(body) {
			if len(data) <= resumeLimit {
				r.part = bytes.Clone(data)
			}
			return changed
		}
		whole := body[end] == 0x07 || body[end] == 0x1b && body[end+1] == '\\'
		if whole && end <= resumeLimit && r.take(string(body[:end]), now) {
			changed = true
		}
		data = body[end:]
		if data[0] != 0x1b {
			data = data[1:]
		} else if whole {
			data = data[2:]
		}
	}
}

// take adds one report.
func (r *resumeReports) take(body string, now time.Time) bool {
	text, sent, ok := cutLast(body, ":mac=")
	sum := sha256.Sum256([]byte(text + ":" + r.token))
	if !ok || subtle.ConstantTimeCompare([]byte(sent), []byte(hex.EncodeToString(sum[:]))) != 1 {
		return false
	}
	fields, valid := map[string]string{}, true
	for field := range strings.SplitSeq(text, ":") {
		name, value, ok := strings.Cut(field, "=")
		if _, twice := fields[name]; twice || !ok {
			valid = false
			continue
		}
		fields[name] = value
	}
	pid, err := strconv.Atoi(fields["pid"])
	at, timeErr := strconv.ParseInt(fields["time"], 10, 64)
	if err != nil || timeErr != nil || pid <= 0 || now.Sub(time.Unix(at, 0)).Abs() > resumeClock || at < r.said[pid] {
		return false
	}
	report := ResumeReport{PID: pid}
	for name := range fields {
		// What is needed to take it up and not known here makes it useless.
		valid = valid && name != "need" && name != "" && strings.Trim(name, "abcdefghijklmnopqrstuvwxyz") == ""
	}
	_, clears := fields["clear"]
	if command, ok := fields["argv"]; ok && valid && !clears {
		words := strings.Split(command, ",")
		valid = len(words) <= resumeWords
		for _, word := range words {
			plain, ok := resumeText(word)
			valid = valid && ok
			report.Command = append(report.Command, plain)
		}
		valid = valid && plainCommand(report.Command[0])
	} else {
		valid = false
	}
	if folder, ok := fields["cwd"]; ok && valid {
		report.Folder, valid = resumeText(folder)
		valid = valid && filepath.IsAbs(report.Folder)
	}
	if r.said == nil || len(r.said) > 256 {
		r.said = map[int]int64{}
	}
	r.said[pid] = at
	before := len(r.list)
	r.list = slices.DeleteFunc(slices.Clone(r.list), func(one ResumeReport) bool { return one.PID == pid })
	if !valid {
		return len(r.list) != before
	}
	if len(r.list) >= maxResumes {
		r.list = r.list[1:]
	}
	r.list = append(r.list, report)
	return true
}

func cutLast(text, separator string) (before, after string, ok bool) {
	at := strings.LastIndex(text, separator)
	if at < 0 {
		return "", "", false
	}
	return text[:at], text[at+len(separator):], true
}

func resumeText(encoded string) (string, bool) {
	data, err := base64.RawStdEncoding.Strict().DecodeString(strings.TrimRight(encoded, "="))
	if err != nil || !utf8.Valid(data) || strings.ContainsFunc(string(data), unicode.IsControl) {
		return "", false
	}
	return string(data), true
}

// plainCommand is a program by its name or its whole path, and no flag.
func plainCommand(name string) bool {
	return filepath.IsAbs(name) || name != "" && name != "." && name != ".." && name[0] != '-' && !strings.ContainsAny(name, `/\`)
}
