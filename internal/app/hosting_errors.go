package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// hostingWriteLimit bounds one change on the hosting server.
const hostingWriteLimit = 5 * time.Minute

// hostingWriteContext outlives the page: a change that was asked for is not
// stopped half way because its reader went on to something else. upload is the
// time its files may take besides.
func hostingWriteContext(page context.Context, upload time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(page), hostingWriteLimit+upload)
}

// notifyLeftWrite tells of a change that failed after its page was left, where
// nothing else would. It reports whether there was something to tell.
func (a *app) notifyLeftWrite(title, what string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case forge.PostedWithoutFiles(err):
		title = "Posted, but its files were not added"
	case errors.Is(err, forge.ErrBranchNotDeleted):
		title = "Merged, but the branch was not deleted"
	}
	a.notify("error", title, what+": "+safeError(err))
	return true
}

// unreadParts names the parts of a request or an issue that could not be read, and why.
func unreadParts(unread []forge.UnreadPart) string {
	var lines []string
	for _, part := range unread {
		reason := safeError(part.Err)
		var skipped *forge.SkippedError
		if errors.As(part.Err, &skipped) {
			reason = skippedCountText(skipped.Count)
		}
		lines = append(lines, tr(part.Part)+": "+reason)
	}
	return strings.Join(lines, "\n")
}

// unreadPartsText stays on the request's page while a part is missing, which
// would otherwise look as if there were none.
func (a *app) unreadPartsText() string {
	detail := a.changeRequests.detail
	if detail == nil || len(detail.Unread) == 0 {
		return ""
	}
	return tr("Part of this request could not be read.") + "\n" + unreadParts(detail.Unread)
}

// missingParts is how many parts are missing altogether. Entries left out do not
// count: reading them again leaves out the same.
func missingParts(detail forge.Detail) int {
	count := 0
	for _, part := range detail.Unread {
		var skipped *forge.SkippedError
		if !errors.As(part.Err, &skipped) {
			count++
		}
	}
	return count
}

// notifyUnreadParts tells of the missing parts, once for the same reason: a
// token that may not read checks may not read those of the next request either.
func (a *app) notifyUnreadParts(item forge.ChangeRequest, detail forge.Detail) {
	reasons := unreadParts(detail.Unread)
	if reasons == "" || reasons == a.changeRequests.unreadTold {
		return
	}
	a.changeRequests.unreadTold = reasons
	a.notify("warning", "Part of the request could not be read", requestNumberText(item)+" "+item.Title+"\n"+reasons)
}

// readCapabilities asks what the credentials allow, while the list is read. A
// failure counts as no answer: the calls that matter tell it.
func readCapabilities(ctx context.Context, client forge.Client) <-chan forge.Capabilities {
	answer := make(chan forge.Capabilities, 1)
	safego.Go(func() {
		caps, err := client.Capabilities(ctx)
		if err != nil {
			caps = forge.Capabilities{}
		}
		answer <- caps
	})
	return answer
}
