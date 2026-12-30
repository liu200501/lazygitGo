package forge

import (
	"regexp"
	"strings"
)

// CheckLogText is a check's log made ready to read.
type CheckLogText struct {
	Text string
	// Errors are the lines that report a failure, numbered from zero.
	Errors []int
	// Cut says only the end of the log is here.
	Cut bool
}

// checkLogLimit is how much of the end of a log is shown.
const checkLogLimit = 4 << 20

var (
	// GitLab puts the stream after the time, with a + where the line goes on
	// from the one before.
	logTime     = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z(?: \d\d[OE]([ +])| |$)`)
	logSection  = regexp.MustCompile(`section_(?:start|end):\d+:[^\r\n\x1b]*\r?(?:\x1b\[0K)?`)
	logEscape   = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])`)
	logCommand  = regexp.MustCompile(`^(?:##\[([a-z-]+)\]|::([a-z-]+)(?: [^:]*(?::[^:]+)*?)?::)(.*)$`)
	logFailures = regexp.MustCompile(`^\s*(?i:error|fatal|panic)(?:\[\w+\])?:|:\s(?:fatal )?error:|^\s*--- FAIL:|^FAIL\b|^npm (?:ERR!|error)|^\s*(?:\w+\.)*\w*(?:Error|Exception): |^Traceback \(most recent call last\)`)
)

// ParseCheckLog takes the times, the colours and the hosts' own marks out of a
// log, and finds the lines that say what failed.
func ParseCheckLog(raw string) CheckLogText {
	var result CheckLogText
	if len(raw) > checkLogLimit {
		raw, result.Cut = raw[len(raw)-checkLogLimit:], true
		if i := strings.IndexByte(raw, '\n'); i >= 0 {
			raw = raw[i+1:]
		}
	}
	raw = strings.ToValidUTF8(strings.TrimPrefix(raw, "\ufeff"), "\ufffd")
	var lines []string
	failed := map[int]bool{}
	for line := range strings.SplitSeq(strings.TrimRight(raw, "\r\n"), "\n") {
		joined := false
		if at := logTime.FindStringSubmatchIndex(line); at != nil {
			joined = at[2] >= 0 && line[at[2]:at[3]] == "+"
			line = line[at[1]:]
		}
		marked := logSection.MatchString(line)
		line = logSection.ReplaceAllString(line, "")
		line = logEscape.ReplaceAllString(line, "")
		// A progress line is written over itself; its last state is kept.
		line = strings.TrimRight(line, "\r")
		if i := strings.LastIndexByte(line, '\r'); i >= 0 {
			line = line[i+1:]
		}
		line = strings.Map(func(r rune) rune {
			if r < ' ' && r != '\t' || r == 0x7f {
				return -1
			}
			return r
		}, line)
		if marked && line == "" {
			continue
		}
		isError := false
		if match := logCommand.FindStringSubmatch(line); match != nil {
			switch match[1] + match[2] {
			case "endgroup", "add-mask", "stop-commands":
				continue
			case "error":
				line, isError = "Error: "+match[3], true
			case "warning", "notice":
				line = strings.ToUpper((match[1] + match[2])[:1]) + (match[1] + match[2])[1:] + ": " + match[3]
			case "group", "section", "command", "debug":
				line = match[3]
			}
		}
		if joined && len(lines) > 0 && !marked {
			lines[len(lines)-1] += line
		} else {
			lines = append(lines, line)
		}
		if last := len(lines) - 1; isError || logFailures.MatchString(lines[last]) {
			failed[last] = true
		}
	}
	for i := range lines {
		if failed[i] {
			result.Errors = append(result.Errors, i)
		}
	}
	result.Text = strings.Join(lines, "\n")
	return result
}
