package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// hostingRefusedError is what the server said when it refused a call of gh or
// glab, in place of its JSON.
type hostingRefusedError struct {
	words string
	cause error
}

func (e *hostingRefusedError) Error() string { return e.words }
func (e *hostingRefusedError) Unwrap() error { return e.cause }

var hostingStatus = regexp.MustCompile(`\(HTTP \d{3}\)`)

// hostingRefusal reads the reasons in a refused call's output: the server's
// JSON, which the CLI follows with a line of its own. It is empty for output of
// another shape.
func hostingRefusal(output string) string {
	var answer map[string]any
	at := strings.Index(output, "{")
	if at < 0 || json.NewDecoder(strings.NewReader(output[at:])).Decode(&answer) != nil {
		return ""
	}
	var reasons []string
	add := func(reason string) {
		reason = strings.Join(strings.Fields(reason), " ")
		if reason != "" && !slices.Contains(reasons, reason) {
			reasons = append(reasons, reason)
		}
	}
	// GitHub gives the field and a code where it has no sentence; GitLab maps
	// each field to its reasons.
	var read func(field string, value any)
	read = func(field string, value any) {
		switch value := value.(type) {
		case string:
			add(field + " " + value)
		case []any:
			for _, item := range value {
				read(field, item)
			}
		case map[string]any:
			message, _ := value["message"].(string)
			name, _ := value["field"].(string)
			code, _ := value["code"].(string)
			switch {
			case message != "" && code == "custom" && name == "":
				add(message)
			case message != "":
				add(name + " " + message)
			case name != "" && code != "":
				add(name + " is " + strings.ReplaceAll(code, "_", " "))
			default:
				for _, key := range slices.Sorted(maps.Keys(value)) {
					read(strings.TrimSpace(field+" "+strings.ReplaceAll(key, "_", " ")), value[key])
				}
			}
		}
	}
	read("", answer["errors"])
	// GitHub's "Validation Failed" says nothing beside the reasons.
	if message, ok := answer["message"].(string); !ok || message != "Validation Failed" || len(reasons) == 0 {
		read("", answer["message"])
	}
	read("", answer["error"])
	read("", answer["error_description"])
	if len(reasons) == 0 {
		return ""
	}
	words := strings.Join(reasons, "; ")
	if runes := []rune(words); len(runes) > 400 {
		words = string(runes[:400]) + "…"
	}
	if status := hostingStatus.FindString(output); status != "" {
		return fmt.Sprintf("%s %s", words, status)
	}
	return words
}

// hostingRetryLimit is the longest a call waits for a rate limit to pass; a
// longer one is reported.
const hostingRetryLimit = 30 * time.Second

var hostingRetry = regexp.MustCompile(`(?i)HTTP 429[\s\S]*retry after (\d+)s`)

// hostingRetryAfter is how long a turned away call asks to wait, or 0.
func hostingRetryAfter(output string) time.Duration {
	match := hostingRetry.FindStringSubmatch(output)
	if match == nil {
		return 0
	}
	seconds, err := strconv.Atoi(match[1])
	wait := time.Duration(seconds+1) * time.Second
	if err != nil || wait > hostingRetryLimit {
		return 0
	}
	return wait
}

// waitHostingRetry waits, and says no at once where ctx would end first. It is
// a seam for tests.
var waitHostingRetry = func(ctx context.Context, wait time.Duration) bool {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait {
		return false
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
