package termhost

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The reports are those that the protocol's own description has.
func TestResumeReports(t *testing.T) {
	now := time.Unix(1795543200, 0)
	const set = "pid=90412:time=1795543200:argv=cmVzdW1lLXdyYXA=,c3No,ZGV2Ym94:mac=e76149d0ba54a83570ffab0583867dacdfa23928ba9d18604f0badea88b62b65"
	const clears = "pid=74877:time=1795543200:clear=1:mac=c30603369f98fef581a4098be889175b0c74f0641e49f8b25f4326cb38f97c93"
	const vim = "pid=74877:time=1795543200:argv=bnZpbQ==,LVM=,L2hvbWUvdXNlci8ubG9jYWwvc3RhdGUvbnZpbS9zZXNzaW9ucy84ZjJjMWQudmlt:mac=9dbb99bfb856749a87563839d7ce9062818d78cf25909db93f309e0cd3b1909b"
	fresh := func() *resumeReports { return &resumeReports{token: "dummy-token-replace-me"} }
	for _, end := range []string{"\a", "\x1b\\"} {
		text := "\x1b[1mout\x1b]0;x\x1b]7577;" + set + end + "more"
		for split := range len(text) {
			r := fresh()
			r.feed([]byte(text[:split]), now)
			r.feed([]byte(text[split:]), now)
			if len(r.list) != 1 || r.list[0].PID != 90412 || !slices.Equal(r.list[0].Command, []string{"resume-wrap", "ssh", "devbox"}) {
				t.Fatalf("split at %d: %+v", split, r.list)
			}
		}
	}
	r := fresh()
	r.feed([]byte("\x1b]7577;"+vim+"\a\x1b]7577;"+set+"\a"), now)
	if len(r.list) != 2 || r.list[0].Command[0] != "nvim" {
		t.Fatalf("both: %+v", r.list)
	}
	if !r.feed([]byte("\x1b]7577;"+clears+"\a"), now) || len(r.list) != 1 || r.list[0].PID != 90412 {
		t.Fatalf("cleared: %+v", r.list)
	}
	if r = fresh(); r.feed([]byte("\x1b]7577;"+set+"\a"), now.Add(2*time.Minute)) {
		t.Error("an old one counts")
	}
	if r = (&resumeReports{token: "another"}); r.feed([]byte("\x1b]7577;"+set+"\a"), now) {
		t.Error("one without the secret counts")
	}
	if r = fresh(); r.feed([]byte("\x1b]7577;"+set+"\x18"), now) {
		t.Error("one that was broken off counts")
	}
	if r = fresh(); r.feed([]byte("\x1b]7577;"+strings.Repeat("a", 3*resumeLimit)), now) || len(r.part) != 0 {
		t.Errorf("%d bytes are kept of one without an end", len(r.part))
	}
	dir := base64.StdEncoding.EncodeToString([]byte(t.TempDir()))
	for fields, want := range map[string]bool{
		"argv=Yg==": true, "argv=Yg,LA==,": true, "argv=Yg==:cwd=" + dir: true, "argv=Yg==:unused=abc": true,
		"argv=Yg==:argv=Yg==": false, "argv=Yg==:need=later": false, "argv=": false, "argv=LWE=": false, "argv=Li9h": false,
		"argv=Yg==,AA==": false, "argv=Yg==:cwd=cmVs": false, "argv=Yh==": false, "argv=Yg" + strings.Repeat(",YQ", 64): false,
	} {
		r = fresh()
		body := fmt.Sprintf("pid=5:time=%d:%s", now.Unix(), fields)
		sum := sha256.Sum256([]byte(body + ":" + r.token))
		r.feed([]byte("\x1b]7577;"+body+":mac="+hex.EncodeToString(sum[:])+"\a"), now)
		if (len(r.list) == 1) != want {
			t.Errorf("%s: %+v", fields, r.list)
		}
		if want && strings.Contains(fields, "cwd") && !filepath.IsAbs(r.list[0].Folder) {
			t.Errorf("%s: in %q", fields, r.list[0].Folder)
		}
	}
}
