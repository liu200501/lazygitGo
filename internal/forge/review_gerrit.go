package forge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// ErrOwnEdit is a change that already has an edit of the account's, which the
// one of a suggestion would be mixed with.
const ErrOwnEdit = Notice("You have an edit of this change in Gerrit that is not published. Publish or delete it there first")

func (a gerritAdapter) review(ctx context.Context, request ChangeRequest, review Review) error {
	body := map[string]any{}
	if review.Body != "" {
		body["message"] = review.Body
	}
	switch review.Verdict {
	case VerdictApprove:
		body["labels"] = map[string]any{gerritReviewLabel: 2}
	case VerdictChanges:
		body["labels"] = map[string]any{gerritReviewLabel: -1}
	}
	comments := map[string][]any{}
	for _, comment := range review.Comments {
		comments[comment.Line.Path] = append(comments[comment.Line.Path], gerritLineComment(comment.Line, comment.Body))
	}
	if len(comments) > 0 {
		body["comments"] = comments
	}
	return a.post(ctx, gerritChangePath(request.Number)+"/revisions/"+review.HeadSHA+"/review", body)
}

// gerritLineComment is a comment on the diff as a review input has it.
func gerritLineComment(line LineTarget, body string) map[string]any {
	first, last := line.span()
	fields := map[string]any{"message": body, "unresolved": true, "line": last}
	if line.oldSide() {
		fields["side"] = "PARENT"
	}
	if line.several() {
		// A range ends at a character, which Gerrit counts as Java does.
		end := 0
		for at := range diffLines(line.Patch) {
			if line.oldSide() && at.old == last || !line.oldSide() && at.new == last {
				end = len(utf16.Encode([]rune(at.text)))
				break
			}
		}
		fields["range"] = map[string]any{"start_line": first, "start_character": 0, "end_line": last, "end_character": end}
	}
	return fields
}

// gerritCandidates is how many accounts are read to choose from.
const gerritCandidates = 200

func (a gerritAdapter) reviewerCandidates(ctx context.Context, request ChangeRequest, text string) ([]Person, bool, error) {
	root, _, _ := a.c.gerritTarget(ctx)
	type account struct {
		gerritAccount
		More bool `json:"_more_accounts"`
	}
	var accounts []account
	listErr := a.get(ctx, "accounts/?q=is:active&n="+strconv.Itoa(gerritCandidates)+"&o=DETAILS", &accounts)
	more := len(accounts) > 0 && accounts[len(accounts)-1].More
	var people []Person
	add := func(account gerritAccount) {
		person := account.person(root)
		if person.ID != "" && !strings.EqualFold(person.Username, request.Author) && account.displayName() != request.Author &&
			!slices.ContainsFunc(people, func(p Person) bool { return p.ID == person.ID }) {
			people = append(people, person)
		}
	}
	for _, account := range accounts {
		add(account.gerritAccount)
	}
	people = matching(people, text)
	// The server's own search finds those beyond the list, by the names it
	// knows them by.
	if listErr != nil || more && text != "" {
		var suggested []struct {
			Account *gerritAccount `json:"account"`
		}
		query := url.Values{"q": {text}, "n": {"50"}}
		if err := a.get(ctx, gerritChangePath(request.Number)+"/suggest_reviewers?"+query.Encode(), &suggested); err != nil {
			return people, more, err
		}
		for _, found := range suggested {
			if found.Account != nil {
				add(*found.Account)
			}
		}
	}
	return people, more, nil
}

func (a gerritAccount) person(root string) Person {
	username := a.Username
	if username == "" {
		username = a.displayName()
	}
	name := a.Name
	if name == "" {
		name = username
	}
	person := Person{Username: username, Name: name, Avatar: a.avatar(root)}
	if a.AccountID > 0 {
		person.ID = strconv.Itoa(a.AccountID)
	}
	return person
}

func (a gerritAdapter) setReviewers(ctx context.Context, request ChangeRequest, change ReviewerChange) error {
	path := gerritChangePath(request.Number) + "/reviewers"
	key := func(person Person) string {
		if person.ID != "" {
			return person.ID
		}
		return person.Username
	}
	for _, person := range change.Remove {
		if err := a.post(ctx, path+"/"+url.PathEscape(key(person))+"/delete", map[string]any{}); err != nil {
			return err
		}
	}
	for _, person := range change.Add {
		data, err := json.Marshal(map[string]any{"reviewer": key(person)})
		if err != nil {
			return err
		}
		var answer struct {
			Error string     `json:"error"`
			Added []struct{} `json:"reviewers"`
		}
		if err := a.c.run(ctx, gerritTool, []string{"api", "--method", http.MethodPost, path, "--body", string(data)}, &answer); err != nil {
			return err
		}
		if answer.Error != "" {
			return errors.New("gerrit: " + answer.Error)
		}
		if len(answer.Added) > 0 {
			continue
		}
		// One who was a reviewer already is asked again by saying that it is
		// their turn.
		turn := map[string]any{"user": key(person), "reason": "Asked to review again"}
		if err := a.post(ctx, gerritChangePath(request.Number)+"/attention", turn); err != nil {
			return err
		}
	}
	return nil
}

// RequestText is a request's title and description as they are edited. A
// Gerrit change has neither: it has its commit's message.
func RequestText(request ChangeRequest, detail Detail) (title, body string) {
	if request.Provider != Gerrit || detail.Description == "" {
		return request.Title, detail.Description
	}
	return gerritText(detail.Description)
}

func gerritText(message string) (subject, body string) {
	subject, body, _ = strings.Cut(strings.ReplaceAll(strings.TrimSpace(message), "\r\n", "\n"), "\n")
	return strings.TrimSpace(subject), strings.TrimSpace(body)
}

var (
	gerritFooter   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*: \S`)
	gerritIDFooter = regexp.MustCompile(`(?mi)^Change-Id: I[0-9a-f]{40}\s*$`)
)

// gerritCommitMessage puts a commit message together, with the Change-Id the change
// has: Gerrit refuses a message without it.
func gerritCommitMessage(subject, body, was string) string {
	id := strings.TrimSpace(gerritIDFooter.FindString(was))
	if id != "" && strings.TrimSpace(gerritIDFooter.FindString(body)) != id {
		body = strings.TrimSpace(gerritIDFooter.ReplaceAllString(body, ""))
		// It goes under the other footers, which are the last paragraph.
		last := body[strings.LastIndex(body, "\n\n")+1:]
		footers := body != ""
		for line := range strings.SplitSeq(strings.TrimSpace(last), "\n") {
			footers = footers && gerritFooter.MatchString(line)
		}
		separator := "\n\n"
		if footers {
			separator = "\n"
		}
		body = strings.TrimSpace(body + separator + id)
	}
	if body == "" {
		return subject + "\n"
	}
	return subject + "\n\n" + body + "\n"
}

func (a gerritAdapter) edit(ctx context.Context, request ChangeRequest, edit RequestEdit) error {
	var change gerritChange
	path := gerritChangePath(request.Number)
	if err := a.get(ctx, path+"?o=CURRENT_REVISION&o=CURRENT_COMMIT", &change); err != nil {
		return err
	}
	message := change.Revisions[change.CurrentRevision].Commit.Message
	if message == "" {
		return errors.New("Gerrit did not return the current revision")
	}
	subject, body := gerritText(message)
	newTitle, newBody, err := edit.changed(subject, body)
	if err != nil || !newTitle && !newBody {
		return err
	}
	if newTitle {
		subject = edit.Title
	}
	if newBody {
		body = edit.Body
	}
	data, err := json.Marshal(map[string]any{"message": gerritCommitMessage(subject, body, message)})
	if err != nil {
		return err
	}
	return a.c.run(ctx, gerritTool, []string{"api", "--method", http.MethodPut, path + "/message", "--body", string(data)}, nil)
}

// applySuggestion makes the change as an edit and publishes it, which is a new
// patch set, as Gerrit's own page does.
func (a gerritAdapter) applySuggestion(ctx context.Context, request ChangeRequest, choice SuggestionChoice) error {
	path := gerritChangePath(request.Number)
	var change gerritChange
	if err := a.get(ctx, path+"?o=CURRENT_REVISION", &change); err != nil {
		return err
	}
	if change.CurrentRevision != choice.HeadSHA {
		return ErrSuggestionMoved
	}
	// Its answer is empty where there is no edit.
	if edit, err := a.c.api(ctx, gerritTool, path+"/edit"); err != nil {
		return err
	} else if strings.TrimSpace(string(edit)) != "" {
		return ErrOwnEdit
	}
	content, err := a.c.FileAt(ctx, choice.Path, choice.HeadSHA)
	if err != nil {
		return err
	}
	changed, err := choice.apply(content)
	if err != nil {
		return err
	}
	fix := map[string]any{"fix_replacement_infos": []any{gerritReplacement(choice.Path, content, changed)}}
	if err := a.post(ctx, path+"/revisions/"+choice.HeadSHA+"/fix:apply", fix); err != nil {
		return err
	}
	if err := a.post(ctx, path+"/edit:publish", map[string]any{"notify": "OWNER"}); err != nil {
		_ = a.c.run(context.WithoutCancel(ctx), gerritTool, []string{"api", "--method", http.MethodDelete, path + "/edit"}, nil)
		return err
	}
	a.c.settle(ctx, a, request, choice.Discussion)
	return nil
}

// gerritReplacement names what differs between two texts of a file: from the
// start of the first line that does to the end of the last one.
func gerritReplacement(path, from, to string) map[string]any {
	was, now := strings.SplitAfter(from, "\n"), strings.SplitAfter(to, "\n")
	first := 0
	for first < len(was)-1 && first < len(now)-1 && was[first] == now[first] {
		first++
	}
	tail := 0
	for tail < len(was)-1-first && tail < len(now)-1-first && was[len(was)-1-tail] == now[len(now)-1-tail] {
		tail++
	}
	end := len(was) - 1 - tail
	last := strings.TrimSuffix(was[end], "\n")
	// Both keep the line break that ends their last line.
	text := strings.Join(now[first:len(now)-tail], "")
	if strings.HasSuffix(was[end], "\n") {
		text = strings.TrimSuffix(text, "\n")
	}
	return map[string]any{"path": path, "replacement": text, "range": map[string]any{
		"start_line": first + 1, "start_character": 0,
		"end_line": end + 1, "end_character": len(utf16.Encode([]rune(last))),
	}}
}
