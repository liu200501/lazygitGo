package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

const requestWholeFileTooltip = "Show the whole file with its changes."

// requestPatchIsWhole says a request's own patch already holds every line of
// the file, as an added or deleted file's does.
func requestPatchIsWhole(file forge.ChangedFile) bool {
	switch strings.ToLower(file.Status) {
	case "added", "deleted", "removed":
		return true
	}
	return false
}

func requestWholeFileKey(item forge.ChangeRequest, detail forge.Detail, file forge.ChangedFile) string {
	return fmt.Sprintf("%s|%s|%s|%d", changeRequestKey(item), detail.HeadSHA, file.Path, len(file.Patch))
}

// requestWholePatch returns the file's patch with the whole file around its
// changes. The first call reads the file from the host and reports not ready;
// "" stays in the cache while that read is running.
func (a *app) requestWholePatch(item forge.ChangeRequest, detail forge.Detail, file forge.ChangedFile) (string, bool) {
	key := requestWholeFileKey(item, detail, file)
	if patch, ok := a.changeRequests.wholeFiles[key]; ok {
		return patch, patch != ""
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok || detail.HeadSHA == "" {
		return "", false
	}
	reader, ok := forge.NewCLIClient(runner).(forge.FileReader)
	if !ok {
		return "", false
	}
	if a.changeRequests.wholeFiles == nil {
		a.changeRequests.wholeFiles = map[string]string{}
	}
	a.changeRequests.wholeFiles[key] = ""
	generation := a.generation
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		content, err := reader.FileAt(ctx, file.Path, detail.HeadSHA)
		var patch string
		tooLarge := err == nil && len(content) > wholeFileMaxPatch
		if err == nil && !tooLarge {
			patch, err = expandPatch(requestFullPatch(file), content)
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			if err == nil && !tooLarge {
				a.changeRequests.wholeFiles[key] = patch
				return true
			}
			// Forget the read so that turning the toggle on again retries it.
			delete(a.changeRequests.wholeFiles, key)
			a.diffWholeFile = false
			if tooLarge {
				a.notify("warning", tr("Too large to show whole"), tr("The usual lines around each change are shown instead."))
			} else {
				a.notify("warning", tr("The whole file could not be read"), safeError(err))
			}
			return true
		})
	}()
	return "", false
}

// expandPatch turns a file's patch into one hunk that holds the whole file,
// taking the unchanged lines between hunks from content, the file's new side.
// It fails when content is not the file the patch was made from.
func expandPatch(patch, content string) (string, error) {
	mismatch := errors.New("the file does not match its diff")
	var file []string
	if content != "" {
		file = strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	}
	lines := strings.Split(strings.TrimSuffix(patch, "\n"), "\n")
	first := 0
	for first < len(lines) && !strings.HasPrefix(lines[first], "@@") {
		first++
	}
	if first == len(lines) {
		return "", mismatch
	}
	var body []string
	next, oldCount, newCount := 0, 0, 0 // next is the first line of file not yet written
	context := func(end int) {
		for ; next < end; next++ {
			body = append(body, " "+file[next])
			oldCount++
			newCount++
		}
	}
	for _, line := range lines[first:] {
		if strings.HasPrefix(line, "@@") {
			fields := strings.Fields(line)
			if len(fields) < 3 {
				return "", mismatch
			}
			start, count, counted := strings.Cut(strings.TrimPrefix(fields[2], "+"), ",")
			begin, err := strconv.Atoi(start)
			if err != nil {
				return "", mismatch
			}
			// A hunk with no new lines names the line it follows.
			if !counted || count != "0" {
				begin--
			}
			if begin < next || begin > len(file) {
				return "", mismatch
			}
			context(begin)
			continue
		}
		if line == "" {
			line = " "
		}
		switch line[0] {
		case ' ', '+':
			if next >= len(file) || strings.TrimSuffix(file[next], "\r") != strings.TrimSuffix(line[1:], "\r") {
				return "", mismatch
			}
			next++
			newCount++
			if line[0] == ' ' {
				oldCount++
			}
		case '-':
			oldCount++
		}
		body = append(body, line)
	}
	if next < len(file) {
		context(len(file))
		if !strings.HasSuffix(content, "\n") {
			body = append(body, `\ No newline at end of file`)
		}
	}
	header := fmt.Sprintf("@@ -%d,%d +%d,%d @@", min(oldCount, 1), oldCount, min(newCount, 1), newCount)
	out := append(append(lines[:first:first], header), body...)
	return strings.Join(out, "\n") + "\n", nil
}
