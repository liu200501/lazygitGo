package forge_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TestLiveReviews does what a reviewer and an author do with a request beyond
// talking about it, on every kind of server.
func TestLiveReviews(t *testing.T) {
	for _, target := range liveTargets(t) {
		t.Run(target.Name, func(t *testing.T) {
			t.Parallel()
			liveSteps(t, target, []liveStep{{"batch", (*live).batch}, {"verdicts", (*live).verdicts}, {"reviewers", (*live).reviewers},
				{"edit", (*live).edits}, {"suggestions", (*live).suggestions}, {"update", (*live).updates}, {"limits", (*live).limits}, {"fork", (*live).forks}})
		})
	}
}

// request opens a request that makes the changes of edit, which is given the
// lines as they are on the target.
func (l *live) request(name, path, text string) (forge.ChangeRequest, forge.Detail) {
	l.Helper()
	title := "Live " + name + " " + l.stamp
	if l.target.Provider == repository.PullRequestGerrit {
		l.git("checkout", "-q", "-B", "topic", "origin/"+l.main)
		l.write(path, text)
		r := l.push(title, l.changeID(), false)
		return r, l.detail(r)
	}
	branch := "live/" + l.stamp + "/" + name
	l.branch(branch, path, text)
	r := l.create(branch, title, false)
	l.Cleanup(func() {
		if d, err := l.client.Get(l.ctx, r); err == nil && d.State == forge.StateOpen {
			_ = l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionClose})
		}
		if l.onServer(branch) {
			l.git("push", "-q", "origin", "--delete", "refs/heads/"+branch)
		}
	})
	return r, l.prepared(r)
}

// prepared waits for a server that is still working out the diff of a request
// it has just made.
func (l *live) prepared(r forge.ChangeRequest) forge.Detail {
	l.Helper()
	var d forge.Detail
	l.eventually("the diff", func() (bool, string) {
		d = l.detail(r)
		return d.HeadSHA != "" && len(d.Files) > 0, fmt.Sprintf("head %q, %d files", d.HeadSHA, len(d.Files))
	})
	return d
}

// again adds a commit to the request's branch, or a patch set to a change.
func (l *live) again(r forge.ChangeRequest, path, text string) string {
	l.Helper()
	before := l.detail(r).HeadSHA
	if l.target.Provider == repository.PullRequestGerrit {
		l.write(path, text)
		message := l.git("log", "-1", "--format=%B")
		_, id, _ := strings.Cut(message, "Change-Id: ")
		title, _, _ := strings.Cut(message, "\n")
		l.push(title, strings.TrimSpace(id), true)
	} else {
		l.git("fetch", "-q", "origin", r.SourceBranch)
		l.git("checkout", "-q", "-B", r.SourceBranch, "FETCH_HEAD")
		l.write(path, text)
		l.commit("Change " + path + " again")
		l.git("push", "-q", "origin", "HEAD:refs/heads/"+r.SourceBranch)
	}
	head := ""
	l.eventually("the new head", func() (bool, string) {
		head = l.detail(r).HeadSHA
		return head != before && l.standing(r).Head == head, head
	})
	return head
}

// at the head of the request, a file reads as this.
func (l *live) reads(r forge.ChangeRequest, path string) string {
	l.Helper()
	text, err := l.client.(forge.FileReader).FileAt(l.ctx, path, l.detail(r).HeadSHA)
	l.must("read "+path, err)
	return text
}

func (l *live) provider() forge.Provider { return forge.Provider(l.target.Provider) }

func (l *live) patch(d forge.Detail, path string) string {
	l.Helper()
	i := slices.IndexFunc(d.Files, func(f forge.ChangedFile) bool { return f.Path == path })
	if i < 0 {
		l.Fatalf("%s is not among %+v", path, d.Files)
	}
	return d.Files[i].Patch
}

// lines names several lines of the diff, each end by its number on both sides.
func (l *live) span(d forge.Detail, path string, firstOld, firstNew, lastOld, lastNew int) forge.LineTarget {
	at := l.lineTarget(d, path, "", lastOld, lastNew)
	at.StartOldLine, at.StartNewLine, at.Patch = firstOld, firstNew, l.patch(d, path)
	return at
}

// batch sends one review of several comments and a text.
func (l *live) batch() {
	path := "live/lines.txt"
	r, d := l.request("batch", path, strings.Replace(strings.Replace(liveText, "two\n", "TWO\nTWO and a half\n", 1), "nine\n", "", 1))
	several := l.standing(r).SeveralLines
	comments := []forge.LineComment{
		{Line: l.lineTarget(d, path, "", 0, 2), Body: "Batch added " + l.stamp},
		{Line: l.lineTarget(d, path, "", 9, 0), Body: "Batch removed " + l.stamp},
		{Line: l.lineTarget(d, path, "", 4, 5), Body: "Batch unchanged " + l.stamp},
	}
	if several {
		comments = append(comments,
			forge.LineComment{Line: l.span(d, path, 0, 2, 4, 5), Body: "Batch several " + l.stamp},
			// From a line that is there on both sides to one that is removed,
			// and the other way round.
			forge.LineComment{Line: l.span(d, path, 8, 9, 9, 0), Body: "Batch to a removed one " + l.stamp},
			forge.LineComment{Line: l.span(d, path, 9, 0, 10, 10), Body: "Batch from a removed one " + l.stamp},
		)
	}
	check := func(comments []forge.LineComment, body string) {
		l.Helper()
		if body != "" {
			l.discussed(r, body)
		}
		for _, comment := range comments {
			thread, line := l.discussed(r, comment.Body), comment.Line
			old := line.NewLine <= 0 || line.StartOldLine > 0 && line.StartNewLine <= 0
			last := line.NewLine
			if old {
				last = line.OldLine
			}
			first := line.StartNewLine
			if old {
				first = line.StartOldLine
			}
			if thread.Path != path || thread.Line != last || thread.OldSide != old || thread.StartLine != first && !(thread.StartLine == 0 && first == 0) {
				l.Errorf("%s: at %s:%d-%d old %v, want %d-%d old %v", comment.Body, thread.Path, thread.StartLine, thread.Line, thread.OldSide, first, last, old)
			}
		}
	}
	l.must("a review", l.client.Review(l.ctx, r, forge.Review{Verdict: forge.VerdictComment, Body: "Summary 总结 " + l.stamp, Comments: comments, HeadSHA: d.HeadSHA}))
	check(comments, "Summary 总结 "+l.stamp)
	// Comments alone, and one alone.
	l.must("a review without a text", l.client.Review(l.ctx, r, forge.Review{Verdict: forge.VerdictComment, HeadSHA: d.HeadSHA,
		Comments: []forge.LineComment{{Line: l.lineTarget(d, path, "", 1, 1), Body: "Batch alone " + l.stamp}}}))
	check([]forge.LineComment{{Line: l.lineTarget(d, path, "", 1, 1), Body: "Batch alone " + l.stamp}}, "")

	if l.reviewer != nil {
		more := []forge.LineComment{{Line: l.lineTarget(d, path, "", 0, 3), Body: "Batch verdict " + l.stamp}}
		l.must("a review with a verdict", l.reviewer.Review(l.ctx, r, forge.Review{Verdict: forge.VerdictChanges, Body: "Needs work " + l.stamp, Comments: more, HeadSHA: d.HeadSHA}))
		check(more, "Needs work "+l.stamp)
		l.answered(r, false, true)
	}

	// Nothing may be left of a review the server cannot take whole.
	before := len(l.detail(r).Discussions)
	bad := []forge.LineComment{{Line: l.lineTarget(d, path, "", 1, 1), Body: "Batch half " + l.stamp}, {Line: l.lineTarget(d, path, "", 0, 4000), Body: "Batch nowhere " + l.stamp}}
	err := l.client.Review(l.ctx, r, forge.Review{Verdict: forge.VerdictComment, Body: "Half " + l.stamp, Comments: bad, HeadSHA: d.HeadSHA})
	l.Logf("a review with a line beyond the file says: %v", err)
	if _, half := l.discussion(r, "Batch half "+l.stamp); err != nil && half {
		var partly *forge.PartlySentError
		if !errors.As(err, &partly) {
			l.Errorf("a refused review left a part behind: %d discussions, before %d", len(l.detail(r).Discussions), before)
		}
	}

	// The branch moved after it was read.
	l.again(r, path, liveText+"eleven\n")
	err = l.client.Review(l.ctx, r, forge.Review{Verdict: forge.VerdictComment, Body: "Late " + l.stamp, HeadSHA: d.HeadSHA,
		Comments: []forge.LineComment{{Line: l.lineTarget(d, path, "", 0, 2), Body: "Batch late " + l.stamp}}})
	l.Logf("a review of an earlier commit says: %v", err)
}

// answered waits for the request to show an approval or a request for changes.
func (l *live) answered(r forge.ChangeRequest, approved, changes bool) {
	l.Helper()
	l.eventually(fmt.Sprintf("approved %v, changes %v", approved, changes), func() (bool, string) {
		reviewers := l.detail(r).Side.Reviewers
		any := func(is func(forge.Reviewer) bool) bool { return slices.ContainsFunc(reviewers, is) }
		return any(func(p forge.Reviewer) bool { return p.Approved }) == approved &&
			any(func(p forge.Reviewer) bool { return p.ChangesRequested }) == changes, fmt.Sprintf("%+v", reviewers)
	})
}

// verdicts asks for changes, approves, and takes both back.
func (l *live) verdicts() {
	r, d := l.request("verdicts", "live/lines.txt", strings.Replace(liveText, "two\n", "TWO "+l.stamp+"\n", 1))
	who, whose := l.reviewer, "the reviewer"
	if who == nil {
		who, whose = l.client, "the author"
	}
	standing := func() forge.Standing {
		s, err := who.Standing(l.ctx, r)
		l.must("standing", err)
		return s
	}
	review := func(verdict forge.Verdict, body string) error {
		return who.Review(l.ctx, r, forge.Review{Verdict: verdict, Body: body, HeadSHA: d.HeadSHA})
	}
	// What is not offered must not work either.
	for kind, verdict := range map[forge.ActionKind]forge.Verdict{forge.ActionRequestChanges: forge.VerdictChanges, forge.ActionApprove: forge.VerdictApprove} {
		s, err := l.client.Standing(l.ctx, r)
		l.must("standing", err)
		offer, ok := s.Offer(kind)
		if ok && offer.Blocked == "" {
			continue
		}
		err = l.client.Review(l.ctx, r, forge.Review{Verdict: verdict, Body: "Mine " + l.stamp, HeadSHA: d.HeadSHA})
		if err == nil {
			l.Errorf("%s is blocked by %q for the author, and the server takes it", verdict, offer.Blocked)
		}
		l.Logf("%s by the author: blocked by %q, the server says: %v", verdict, offer.Blocked, err)
	}
	for _, step := range []struct {
		verdict forge.Verdict
		kind    forge.ActionKind
		body    string
	}{
		{forge.VerdictChanges, forge.ActionRequestChanges, "Please change it " + l.stamp},
		{forge.VerdictApprove, forge.ActionApprove, ""},
		{forge.VerdictChanges, forge.ActionRequestChanges, "Change it again " + l.stamp},
		{forge.VerdictApprove, forge.ActionApprove, "Good now " + l.stamp},
	} {
		if offer, ok := standing().Offer(step.kind); !ok || offer.Blocked != "" {
			if l.reviewer != nil {
				l.Errorf("%s is not offered to %s: %+v", step.kind, whose, offer)
			}
			continue
		}
		l.must(string(step.verdict), review(step.verdict, step.body))
		approves := step.verdict == forge.VerdictApprove
		l.answered(r, approves, !approves)
		if step.body != "" {
			l.discussed(r, step.body)
		}
		s := standing()
		if s.Verdict != step.verdict {
			l.Errorf("after %s, the standing of %s says %q", step.verdict, whose, s.Verdict)
		}
		if _, ok := s.Offer(forge.ActionWithdraw); !ok {
			l.Logf("%s cannot be taken back here", step.verdict)
			continue
		}
		l.must("withdraw", who.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationWithdraw, Verdict: s.Verdict}))
		l.answered(r, false, false)
		if got := standing().Verdict; got != "" {
			l.Errorf("after withdrawing %s, the standing says %q", step.verdict, got)
		}
		if step.body != "" {
			l.discussed(r, step.body)
		}
	}
}

// reviewers asks someone to review, asks again, and takes them off.
func (l *live) reviewers() {
	r, d := l.request("reviewers", "live/lines.txt", strings.Replace(liveText, "two\n", "TWO "+l.stamp+"\n", 1))
	people, _, err := l.client.ReviewerCandidates(l.ctx, r, "")
	l.must("candidates", err)
	names := []string{}
	for _, person := range people {
		names = append(names, person.Username)
	}
	l.Logf("candidates: %q", names)
	if l.reviewer == nil {
		if slices.Contains(names, r.Author) && l.target.Provider != repository.PullRequestGitLab {
			l.Errorf("the author is among the candidates")
		}
		return
	}
	s, err := l.reviewer.Standing(l.ctx, r)
	l.must("the reviewer's standing", err)
	reviewer := s.Viewer
	i := slices.IndexFunc(people, func(p forge.Person) bool { return p.Username == reviewer })
	if i < 0 {
		l.Fatalf("%q is not among the candidates %q", reviewer, names)
	}
	if found, _, err := l.client.ReviewerCandidates(l.ctx, r, reviewer[:4]); err != nil || !slices.ContainsFunc(found, func(p forge.Person) bool { return p.Username == reviewer }) {
		l.Errorf("searching %q finds %+v, %v", reviewer[:4], found, err)
	}
	if found, _, err := l.client.ReviewerCandidates(l.ctx, r, "nobody-has-this-name"); err != nil || len(found) != 0 {
		l.Errorf("searching for nobody finds %+v, %v", found, err)
	}
	asked := func(want bool) {
		l.Helper()
		l.eventually(fmt.Sprintf("asked = %v", want), func() (bool, string) {
			side := l.detail(r).Side.Reviewers
			return slices.ContainsFunc(side, func(p forge.Reviewer) bool { return p.Username == reviewer && p.Requested }) == want, fmt.Sprintf("%+v", side)
		})
	}
	set := func(change forge.ReviewerChange) {
		l.Helper()
		l.must("set the reviewers", l.client.SetReviewers(l.ctx, r, change))
	}
	person := []forge.Person{people[i]}
	set(forge.ReviewerChange{Add: person})
	asked(true)
	l.found(forge.Query{State: forge.FilterOpen, Reviewer: reviewer}, r.Number)
	set(forge.ReviewerChange{Remove: person})
	asked(false)
	set(forge.ReviewerChange{Add: person})
	asked(true)
	// One who has answered is asked again.
	l.must("answer", l.reviewer.Review(l.ctx, r, forge.Review{Verdict: forge.VerdictChanges, Body: "First answer " + l.stamp, HeadSHA: d.HeadSHA}))
	l.answered(r, false, true)
	if err := l.client.SetReviewers(l.ctx, r, forge.ReviewerChange{Add: person}); err != nil {
		l.Errorf("asking again: %v", err)
	}
	l.eventually("asked again", func() (bool, string) {
		side := l.detail(r).Side.Reviewers
		return slices.ContainsFunc(side, func(p forge.Reviewer) bool { return p.Username == reviewer && p.Requested && p.Awaited }), fmt.Sprintf("%+v", side)
	})
	l.discussed(r, "First answer "+l.stamp)
	err = l.client.SetReviewers(l.ctx, r, forge.ReviewerChange{Add: []forge.Person{{ID: "999999", Username: "nobody-has-this-name"}}})
	if err == nil {
		l.Error("someone who is not there was asked to review")
	}
	l.Logf("asking nobody says: %v", err)
}

// edits changes the title, the description, the target, and a comment.
func (l *live) edits() {
	r, d := l.request("edit", "live/lines.txt", strings.Replace(liveText, "two\n", "TWO "+l.stamp+"\n", 1))
	l.offered(r, forge.ActionEdit, "")
	wasTitle, wasBody := forge.RequestText(r, d)
	title, body := "Edited \"title\" & 标题 "+l.stamp, "Edited *text* 说明\n\n- [x] done\n\n```go\nx := 1\n```\n\n"+strings.Repeat("Long. ", 2000)+l.stamp
	edit := forge.RequestEdit{Title: title, Body: body, WasTitle: wasTitle, WasBody: wasBody}
	l.must("edit", l.client.EditRequest(l.ctx, r, edit))
	var now forge.ChangeRequest
	l.eventually("the edited texts", func() (bool, string) {
		now = l.found(forge.Query{State: forge.FilterOpen}, r.Number)
		_, gotBody := forge.RequestText(now, l.detail(now))
		return now.Title == title && strings.HasPrefix(strings.ReplaceAll(gotBody, "\r\n", "\n"), "Edited *text* 说明\n\n- [x] done") && strings.Contains(gotBody, l.stamp),
			fmt.Sprintf("%q, %.200q", now.Title, gotBody)
	})
	// Someone else changed it meanwhile.
	err := l.client.EditRequest(l.ctx, r, forge.RequestEdit{Title: "Third", Body: wasBody, WasTitle: wasTitle, WasBody: wasBody})
	if !errors.Is(err, forge.ErrEditedMeanwhile) {
		l.Errorf("an edit of an older title says: %v", err)
	}
	// Only the text, which leaves the title as it is.
	_, gotBody := forge.RequestText(now, l.detail(now))
	l.must("edit the text alone", l.client.EditRequest(l.ctx, now, forge.RequestEdit{Title: title, Body: "Short " + l.stamp, WasTitle: title, WasBody: gotBody}))
	l.eventually("the shorter text", func() (bool, string) {
		_, got := forge.RequestText(now, l.detail(now))
		return strings.HasPrefix(got, "Short "+l.stamp), got
	})
	if got := l.found(forge.Query{State: forge.FilterOpen}, r.Number); got.Title != title {
		l.Errorf("title = %q", got.Title)
	}
	if l.target.Provider != repository.PullRequestGerrit {
		other := "live/" + l.stamp + "/target"
		l.git("push", "-q", "origin", "origin/"+l.main+":refs/heads/"+other)
		_, short := forge.RequestText(now, l.detail(now))
		retarget := func(to, from string) {
			l.must("change the target to "+to, l.client.EditRequest(l.ctx, now, forge.RequestEdit{Title: title, Body: short, WasTitle: title, WasBody: short, Target: to, WasTarget: from}))
			l.eventually("the target "+to, func() (bool, string) {
				got := l.found(forge.Query{State: forge.FilterOpen}, r.Number)
				return got.TargetBranch == to, got.TargetBranch
			})
		}
		retarget(other, l.main)
		retarget(l.main, other)
		l.git("push", "-q", "origin", "--delete", "refs/heads/"+other)
	}
	if l.target.Provider == repository.PullRequestGerrit {
		return
	}
	// Comments of one's own: on the conversation, on a line, and a reply.
	d = l.detail(r)
	l.mutate(r, forge.Mutation{Kind: forge.MutationComment, Body: "Typo " + l.stamp})
	l.mutate(r, forge.Mutation{Kind: forge.MutationLineComment, Body: "Line typo " + l.stamp, HeadSHA: d.HeadSHA, Line: l.lineTarget(d, "live/lines.txt", "", 0, 2)})
	thread := l.discussed(r, "Line typo "+l.stamp)
	l.mutate(r, forge.Mutation{Kind: forge.MutationReply, Body: "Reply typo " + l.stamp, Discussion: thread, HeadSHA: d.HeadSHA})
	for _, was := range []string{"Typo ", "Line typo "} {
		l.mutate(r, forge.Mutation{Kind: forge.MutationEdit, Body: "Fixed " + was + l.stamp, Discussion: l.discussed(r, was+l.stamp)})
		l.discussed(r, "Fixed "+was+l.stamp)
	}
	l.eventually("the reply", func() (bool, string) {
		thread = l.discussed(r, "Fixed Line typo "+l.stamp)
		return len(thread.Replies) == 1, fmt.Sprintf("%+v", thread)
	})
	reply := thread
	reply.CommentID, reply.ReviewID, reply.Body = thread.Replies[0].ID, thread.Replies[0].ReviewID, thread.Replies[0].Body
	l.mutate(r, forge.Mutation{Kind: forge.MutationEdit, Body: "Fixed reply " + l.stamp, Discussion: reply})
	l.eventually("the edited reply", func() (bool, string) {
		thread = l.discussed(r, "Fixed Line typo "+l.stamp)
		return len(thread.Replies) == 1 && thread.Replies[0].Body == "Fixed reply "+l.stamp, fmt.Sprintf("%+v", thread.Replies)
	})
	l.mutate(r, forge.Mutation{Kind: forge.MutationDelete, Discussion: reply})
	l.eventually("deleting the reply", func() (bool, string) {
		thread = l.discussed(r, "Fixed Line typo "+l.stamp)
		return len(thread.Replies) == 0, fmt.Sprintf("%+v", thread.Replies)
	})
}

// suggestions proposes lines, and commits what was proposed.
func (l *live) suggestions() {
	path := "live/suggest-" + l.stamp + ".txt"
	r, d := l.request("suggestions", path, liveText+"no line break at the end")
	l.offered(r, forge.ActionSuggestion, "")
	propose := func(name string, first, last int, lines ...string) forge.Discussion {
		l.Helper()
		d = l.detail(r)
		at := l.lineTarget(d, path, "", 0, last)
		if first < last {
			at = l.span(d, path, 0, first, 0, last)
		}
		text := "Suggest " + name + " " + l.stamp
		l.mutate(r, forge.Mutation{Kind: forge.MutationLineComment, HeadSHA: d.HeadSHA, Line: at,
			Body: text + "\n\n" + forge.SuggestionBlock(l.provider(), lines, last-first+1)})
		thread := l.discussed(r, text)
		if len(thread.Suggestions) != 1 {
			l.Fatalf("%s: suggestions = %+v of %q", name, thread.Suggestions, thread.Body)
		}
		if s := thread.Suggestions[0]; s.First != first || s.Last != last || !slices.Equal(s.Lines, lines) || !s.Open || s.Applied || s.Path != path {
			l.Errorf("%s: suggestion = %+v, want lines %d to %d", name, s, first, last)
		}
		return thread
	}
	choose := func(thread forge.Discussion, message string) forge.SuggestionChoice {
		return forge.SuggestionChoice{Suggestion: thread.Suggestions[0], Discussion: thread, CommentID: thread.CommentID, Message: message, HeadSHA: l.detail(r).HeadSHA}
	}
	apply := func(name string, thread forge.Discussion, message, want string) {
		l.Helper()
		before := l.detail(r).HeadSHA
		if err := l.client.ApplySuggestion(l.ctx, r, choose(thread, message)); err != nil {
			l.Errorf("apply %s: %v", name, err)
			return
		}
		l.eventually("the commit of "+name, func() (bool, string) { head := l.detail(r).HeadSHA; return head != before, head })
		if got := l.reads(r, path); got != want {
			l.Errorf("%s: the file reads %q, want %q", name, got, want)
		}
		l.eventually("the suggestion "+name+" is done with", func() (bool, string) {
			thread = l.discussed(r, "Suggest "+name+" "+l.stamp)
			s := thread.Suggestions[0]
			return s.Applied || !s.Open || thread.Resolved, fmt.Sprintf("%+v", thread)
		})
	}
	text := liveText + "no line break at the end"
	text = strings.Replace(text, "two\n", "2 建议\n", 1)
	apply("one line", propose("one line", 2, 2, "2 建议"), "", text)
	if l.standing(r).SeveralLines {
		text = strings.Replace(text, "four\nfive\n", "4\n4.5 `tick`\n5\n", 1)
		apply("several lines", propose("several lines", 4, 5, "4", "4.5 `tick`", "5"), "A message of its own "+l.stamp, text)
		if log := l.headMessage(r); l.target.Provider != repository.PullRequestGerrit && !strings.Contains(log, "A message of its own "+l.stamp) {
			l.Errorf("commit message = %q", log)
		}
	}
	text = strings.Replace(text, "seven\n", "", 1)
	seven := slices.Index(strings.Split(l.reads(r, path), "\n"), "seven") + 1
	apply("a deletion", propose("a deletion", seven, seven), "", text)
	last := len(strings.Split(text, "\n"))
	text = strings.Replace(text, "no line break at the end", "still none", 1)
	apply("the last line", propose("the last line", last, last, "still none"), "", text)

	// One whose line has changed since must not be applied to another line.
	late := propose("too late", 1, 1, "uno")
	choice := choose(late, "")
	l.again(r, path, "zero\n"+text)
	want := "zero\n" + text
	if err := l.client.ApplySuggestion(l.ctx, r, choice); err != nil {
		l.Logf("a suggestion for an earlier commit says: %v", err)
	} else if want = strings.Replace(want, "one\n", "uno\n", 1); l.provider() != forge.GitLab {
		// GitLab itself follows a line that only moved.
		l.Error("a suggestion for an earlier commit was applied")
	}
	l.eventually("the file reads as it should", func() (bool, string) { got := l.reads(r, path); return got == want, got })
}

// headMessage is the message of the request's last commit.
func (l *live) headMessage(r forge.ChangeRequest) string {
	l.Helper()
	l.git("fetch", "-q", "origin", r.SourceBranch)
	return l.git("log", "-1", "--format=%B", "FETCH_HEAD")
}

// updates brings a branch up to date with its target on the server.
func (l *live) updates() {
	if l.target.Provider == repository.PullRequestGerrit {
		l.updatesChange()
		return
	}
	old := l.git("rev-parse", "origin/"+l.main)
	ahead := l.advance("live/ahead-"+l.stamp+".txt", "ahead\n", "Ahead "+l.stamp)
	open := func(name string) (forge.ChangeRequest, string) {
		branch := "live/" + l.stamp + "/" + name
		l.git("checkout", "-q", "-B", branch, old)
		l.write("live/"+name+"-"+l.stamp+".txt", "behind\n")
		l.commit("Behind " + name)
		l.git("push", "-q", "origin", "HEAD:refs/heads/"+branch)
		r := l.create(branch, "Live "+name+" "+l.stamp, false)
		l.Cleanup(func() {
			_ = l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionClose})
			l.git("push", "-q", "origin", "--delete", "refs/heads/"+branch)
		})
		return r, branch
	}
	r, branch := open("update-0")
	l.offered(r, forge.ActionUpdateBranch, "")
	methods := l.standing(r).UpdateMethods
	l.Logf("ways to update: %q", methods)
	for i, method := range methods {
		if i > 0 {
			r, branch = open(fmt.Sprintf("update-%d", i))
			l.offered(r, forge.ActionUpdateBranch, "")
		}
		if err := l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionUpdateBranch, Method: method, ExpectedHead: old}); err == nil {
			l.Error("updated a branch with another head than the one looked at")
		} else {
			l.Logf("updating another head says: %v", err)
		}
		l.perform(r, forge.Action{Kind: forge.ActionUpdateBranch, Method: method, ExpectedHead: l.standing(r).Head})
		l.eventually("the update by "+string(method), func() (bool, string) {
			l.git("fetch", "-q", "origin", branch)
			has := l.git("rev-list", "--count", "FETCH_HEAD.."+ahead)
			return has == "0", has + " commits missing"
		})
		merges := l.git("rev-list", "--merges", "--count", ahead+"..FETCH_HEAD")
		if (merges == "0") != (method == forge.MergeRebase) {
			l.Errorf("%s made %s merge commits", method, merges)
		}
		l.eventually("nothing more to update", func() (bool, string) {
			_, ok := l.standing(r).Offer(forge.ActionUpdateBranch)
			return !ok, "still offered"
		})
	}
}

// updatesChange is updates for a Gerrit change, which the server rebases.
func (l *live) updatesChange() {
	r, _ := l.request("update", "live/update-"+l.stamp+".txt", "behind\n")
	ahead := "live/ahead-" + l.stamp + ".txt"
	l.advance(ahead, "ahead\n", "Ahead "+l.stamp)
	l.offered(r, forge.ActionUpdateBranch, "")
	head := l.standing(r).Head
	if err := l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionUpdateBranch, Method: forge.MergeRebase, ExpectedHead: strings.Repeat("a", 40)}); err == nil {
		l.Error("rebased another patch set than the one looked at")
	}
	l.perform(r, forge.Action{Kind: forge.ActionUpdateBranch, Method: forge.MergeRebase, ExpectedHead: head})
	l.eventually("the rebase", func() (bool, string) { got := l.standing(r).Head; return got != head, got })
	if got := l.reads(r, ahead); got != "ahead\n" {
		l.Errorf("the rebased change has %q", got)
	}
	if _, ok := l.standing(r).Offer(forge.ActionUpdateBranch); ok {
		l.Error("a change on its target's tip is offered to rebase")
	}
}

// limits signs in with a token that may only read, and with an account of a low
// role: neither may be offered what the server refuses.
func (l *live) limits() {
	r, d := l.request("limits", "live/lines.txt", strings.Replace(liveText, "two\n", "TWO "+l.stamp+"\n", 1))
	comment := forge.Mutation{Kind: forge.MutationComment, Body: "Not allowed " + l.stamp, HeadSHA: d.HeadSHA}
	hinted := func(what string, err error) string {
		l.Helper()
		var access *forge.AccessError
		if err == nil {
			l.Errorf("%s was not refused", what)
			return ""
		}
		if !errors.As(err, &access) {
			l.Errorf("%s has no hint: %v", what, err)
			return ""
		}
		l.Logf("%s: %s | %v", what, access.Hint, access.Err)
		return access.Hint
	}
	for name, env := range map[string][]string{"read-only token": l.target.ReadOnly, "no token": l.target.Anonymous} {
		if len(env) == 0 {
			continue
		}
		client := l.open(env)
		caps, err := client.Capabilities(l.ctx)
		l.must(name+": capabilities", err)
		standing, err := client.Standing(l.ctx, r)
		if err != nil {
			l.Logf("%s: standing: %v", name, err)
		}
		if caps.ReadOnly == "" && standing.ReadOnly == "" && !l.target.MayTalk {
			l.Errorf("%s: nothing says that it only reads: %+v, %+v", name, caps, standing)
		}
		l.Logf("%s: %q, issues %q, offers %+v", name, caps.ReadOnly, caps.Issues, standing.Offers)
		if _, err := client.Search(l.ctx, forge.Query{State: forge.FilterOpen}, 20); err != nil {
			l.Logf("%s: list: %v", name, forge.Explain(err))
		}
		if !l.target.MayTalk {
			if hint := hinted(name+": comment", client.Mutate(l.ctx, r, comment)); name == "no token" && hint != forge.HintAnonymousAccess {
				l.Errorf("%s: hint = %q", name, hint)
			}
		}
		hinted(name+": merge", client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionMerge, Method: forge.MergeCommit, ExpectedHead: d.HeadSHA}))
	}
	if len(l.target.Reader) > 0 {
		client := l.open(l.target.Reader)
		standing, err := client.Standing(l.ctx, r)
		l.must("the reader's standing", err)
		l.Logf("a reader is offered %+v", standing.Offers)
		if offer, ok := standing.Offer(forge.ActionMerge); ok && offer.Blocked == "" {
			l.Error("a reader is offered to merge")
		}
		hinted("a reader merges", client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionMerge, Method: forge.MergeCommit, ExpectedHead: d.HeadSHA}))
		// What is offered works, and what is not is refused.
		for _, step := range []struct {
			kind forge.ActionKind
			do   func() error
		}{
			{forge.ActionApprove, func() error {
				return client.Mutate(l.ctx, r, forge.Mutation{Kind: forge.MutationApprove, HeadSHA: d.HeadSHA})
			}},
			{forge.ActionComment, func() error { return client.Mutate(l.ctx, r, comment) }},
			{forge.ActionEdit, func() error {
				title, body := forge.RequestText(r, d)
				return client.EditRequest(l.ctx, r, forge.RequestEdit{Title: "By a reader " + l.stamp, Body: body, WasTitle: title, WasBody: body})
			}},
			{forge.ActionClose, func() error { return client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionClose}) }},
		} {
			if offer, ok := standing.Offer(step.kind); ok && offer.Blocked == "" {
				l.must("a reader's "+string(step.kind), step.do())
			} else {
				hinted("a reader's "+string(step.kind), step.do())
			}
		}
	}
	if len(l.target.Rejected) > 0 {
		_, err := l.open(l.target.Rejected).Search(l.ctx, forge.Query{State: forge.FilterOpen}, 20)
		if hint := hinted("a wrong token lists", forge.Explain(err)); hint != "" && hint != forge.HintSignInRejected {
			l.Errorf("a wrong token: hint = %q", hint)
		}
	}
	if len(l.target.Unreachable) > 0 {
		_, err := l.open(l.target.Unreachable).Search(l.ctx, forge.Query{State: forge.FilterOpen}, 20)
		if hint := hinted("a server that is not there", forge.Explain(err)); hint != "" && hint != forge.HintUnreachable {
			l.Errorf("an unreachable server: hint = %q", hint)
		}
	}
}

// tokenEnv is the token in the variables of one way to sign in.
func tokenEnv(env []string) string {
	for _, set := range env {
		if name, value, _ := strings.Cut(set, "="); strings.HasSuffix(name, "_TOKEN") {
			return value
		}
	}
	return ""
}

// pushTo pushes HEAD as whoever the token is of. The token goes by the
// environment, so that a failure does not print it.
func (l *live) pushTo(address, account, token, ref string) {
	l.Helper()
	header := "Authorization: Bearer " + token
	if l.target.Provider != repository.PullRequestBitbucket {
		header = "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(account+":"+token))
	}
	cmd := exec.CommandContext(l.ctx, "git", "push", "-q", address, ref)
	cmd.Dir = l.dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=credential.helper", "GIT_CONFIG_VALUE_0=",
		"GIT_CONFIG_KEY_1=http.extraheader", "GIT_CONFIG_VALUE_1=", "GIT_CONFIG_KEY_2=http.extraheader", "GIT_CONFIG_VALUE_2="+header)
	if out, err := cmd.CombinedOutput(); err != nil {
		l.Fatalf("push to %s: %v: %s", address, err, out)
	}
}

// forks opens a request from a fork, as someone who may not push here, and
// asks for a review as it opens.
func (l *live) forks() {
	env := l.target.Reader
	if len(env) == 0 {
		env = l.target.Reviewer
	}
	if len(env) == 0 || !l.target.Local || l.target.Provider == repository.PullRequestGerrit {
		l.Skip("needs a second account on a server of the tests' own, which has forks")
	}
	other := l.open(env)
	options, err := other.CreateOptions(l.ctx)
	l.must("create options", err)
	l.Logf("the project: %+v", options)
	if len(l.target.Reader) > 0 && !options.NoPush {
		l.Error("a reader is not told that it may not push")
	}
	if own, err := l.client.CreateOptions(l.ctx); err != nil || own.NoPush {
		l.Errorf("the owner may not push: %+v, %v", own, err)
	}
	fork, err := other.Fork(l.ctx)
	l.must("fork", err)
	if again, err := other.Fork(l.ctx); err != nil || again != fork {
		l.Errorf("the second time the fork is %+v, %v, not %+v", again, err, fork)
	}
	address, err := forge.ForkAddress(l.git("remote", "get-url", "origin"), fork)
	l.must("the fork's address", err)
	at, err := url.Parse(address)
	l.must("the fork's address", err)
	at.User = nil
	account := strings.TrimPrefix(fork.Owner, "~")
	l.Logf("the fork %s/%s is at %s", fork.Owner, fork.Name, at)

	branch := "live/" + l.stamp + "/fork"
	l.git("checkout", "-q", "-B", branch, "origin/"+l.main)
	l.write("live/lines.txt", strings.Replace(liveText, "two\n", "FORKED "+l.stamp+"\n", 1))
	head := l.commit("Change in a fork")
	l.pushTo(at.String(), account, tokenEnv(env), "HEAD:refs/heads/"+branch)

	people, _, err := other.ReviewerCandidates(l.ctx, forge.ChangeRequest{Provider: options.Provider, Author: account}, "")
	l.must("who can be asked", err)
	var asked []forge.Person
	names := []string{}
	for _, person := range people {
		names = append(names, person.Username)
		if len(asked) == 0 && !strings.EqualFold(person.Username, account) {
			asked = append(asked, person)
		}
	}
	l.Logf("can be asked: %q", names)
	r, err := other.Create(l.ctx, forge.NewRequest{Source: branch, SourceProject: fork.Owner + "/" + fork.Name, Target: l.main,
		Title: "Live fork " + l.stamp, Body: "From a fork", Reviewers: asked})
	if err != nil && !errors.Is(err, forge.ErrReviewersNotAsked) {
		l.Fatalf("create from the fork: %v", err)
	}
	if err != nil {
		// GitLab lets only a member who may push choose them.
		if l.target.Provider != repository.PullRequestGitLab || !errors.Is(err, forge.ErrReviewersNeedAccess) {
			l.Errorf("the reviewers were not asked: %v", err)
		}
		asked = nil
	}
	l.Cleanup(func() { _ = l.client.Perform(l.ctx, r, forge.Action{Kind: forge.ActionClose}) })
	if d := l.prepared(r); d.HeadSHA != head {
		l.Errorf("head = %s, not %s", d.HeadSHA, head)
	}
	listed := l.found(forge.Query{State: forge.FilterOpen}, r.Number)
	if !listed.CrossRepo || listed.SourceBranch != branch ||
		// GitLab's list does not name the fork.
		l.target.Provider != repository.PullRequestGitLab && !strings.Contains(strings.ToLower(listed.SourceRepoURL), strings.ToLower(account)) {
		l.Errorf("listed as %+v", listed)
	}
	if len(asked) > 0 {
		l.eventually("asked "+asked[0].Username, func() (bool, string) {
			side := l.detail(r).Side.Reviewers
			return slices.ContainsFunc(side, func(p forge.Reviewer) bool { return p.Username == asked[0].Username }), fmt.Sprintf("%+v", side)
		})
	}
	// A second one of the same branch is refused, with a reason.
	if _, err := other.Create(l.ctx, forge.NewRequest{Source: branch, SourceProject: fork.Owner + "/" + fork.Name, Target: l.main, Title: "Again"}); err == nil {
		l.Error("the same branch was requested twice")
	} else {
		l.Logf("the same branch again says: %v", err)
	}
	// The owner merges it, though the branch is not in this project.
	l.offered(r, forge.ActionMerge, "")
	l.perform(r, forge.Action{Kind: forge.ActionMerge, Method: forge.MergeSquash, ExpectedHead: head})
	l.eventually("the merge", func() (bool, string) {
		d := l.detail(r)
		return d.State == forge.StateMerged, string(d.State)
	})
}
