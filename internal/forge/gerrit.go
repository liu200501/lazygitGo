package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const gerritTool = "gerrit"

// gerritTargetRunner provides web addresses which ChangeInfo does not contain.
// The repository implements this without exposing its credentials to forge.
type gerritTargetRunner interface {
	GerritTarget(context.Context) (serverURL, project string, err error)
}

func (c *cliClient) gerritTarget(ctx context.Context) (string, string, error) {
	target, ok := c.runner.(gerritTargetRunner)
	if !ok {
		return "", "", errors.New("gerrit target resolution is unavailable")
	}
	return target.GerritTarget(ctx)
}

type gerritAccount struct {
	AccountID int            `json:"_account_id"`
	Name      string         `json:"name"`
	Username  string         `json:"username"`
	Email     string         `json:"email"`
	Avatars   []gerritAvatar `json:"avatars"`
}

type gerritAvatar struct {
	URL    string `json:"url"`
	Height int    `json:"height"`
}

func (a gerritAccount) displayName() string {
	for _, candidate := range []string{a.Username, a.Name, a.Email} {
		if candidate = strings.TrimSpace(candidate); candidate != "" {
			return candidate
		}
	}
	if a.AccountID != 0 {
		return strconv.Itoa(a.AccountID)
	}
	return ""
}

func (a gerritAccount) avatar(root string) string {
	chosen := ""
	for _, avatar := range a.Avatars {
		if avatar.URL != "" {
			chosen = avatar.URL
			if avatar.Height == 64 {
				break
			}
		}
	}
	if chosen == "" {
		return ""
	}
	if parsed, err := url.Parse(chosen); err == nil && !parsed.IsAbs() {
		if base, baseErr := url.Parse(strings.TrimRight(root, "/") + "/"); baseErr == nil {
			chosen = base.ResolveReference(parsed).String()
		}
	}
	return safeWebURL(chosen)
}

type gerritApproval struct {
	gerritAccount
	Value int `json:"value"`
}

type gerritLabel struct {
	All []gerritApproval `json:"all"`
	// These identify accounts whose vote reaches the label's configured
	// approval/rejection thresholds; Code-Review +1 is not automatically approval.
	Approved    *gerritAccount    `json:"approved"`
	Rejected    *gerritAccount    `json:"rejected"`
	Recommended *gerritAccount    `json:"recommended"`
	Disliked    *gerritAccount    `json:"disliked"`
	Values      map[string]string `json:"values"`
}

type gerritChange struct {
	ID                    string                    `json:"id"`
	Project               string                    `json:"project"`
	Branch                string                    `json:"branch"`
	ChangeID              string                    `json:"change_id"`
	Subject               string                    `json:"subject"`
	Status                string                    `json:"status"`
	WorkInProgress        bool                      `json:"work_in_progress"`
	Hashtags              []string                  `json:"hashtags"`
	Created               string                    `json:"created"`
	Updated               string                    `json:"updated"`
	Submitted             string                    `json:"submitted"`
	Submittable           bool                      `json:"submittable"`
	MoreChanges           bool                      `json:"_more_changes"`
	Number                int                       `json:"_number"`
	Owner                 gerritAccount             `json:"owner"`
	CurrentRevision       string                    `json:"current_revision"`
	CurrentRevisionNumber int                       `json:"current_revision_number"`
	Labels                map[string]gerritLabel    `json:"labels"`
	Revisions             map[string]gerritRevision `json:"revisions"`
	Messages              []gerritMessage           `json:"messages"`
	// Reviewers are listed by how they take part: REVIEWER or CC. Removable
	// are those the account may take off.
	Reviewers map[string][]gerritAccount `json:"reviewers"`
	Removable []gerritAccount            `json:"removable_reviewers"`
	// Attention has those whose turn it is, by their account's number.
	Attention map[string]struct{} `json:"attention_set"`
}

type gerritRevision struct {
	Number   int                   `json:"_number"`
	Ref      string                `json:"ref"`
	Created  string                `json:"created"`
	Uploader gerritAccount         `json:"uploader"`
	Commit   gerritCommit          `json:"commit"`
	Files    map[string]gerritFile `json:"files"`
}

type gerritCommit struct {
	Commit    string               `json:"commit"`
	Parents   []gerritCommitParent `json:"parents"`
	Author    gerritGitPerson      `json:"author"`
	Committer gerritGitPerson      `json:"committer"`
	Subject   string               `json:"subject"`
	Message   string               `json:"message"`
	WebLinks  []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"web_links"`
}

type gerritCommitParent struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
}

type gerritGitPerson struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Date  string `json:"date"`
}

type gerritFile struct {
	Status        string `json:"status"`
	Binary        bool   `json:"binary"`
	OldPath       string `json:"old_path"`
	LinesInserted int    `json:"lines_inserted"`
	LinesDeleted  int    `json:"lines_deleted"`
	SizeDelta     int64  `json:"size_delta"`
	Size          int64  `json:"size"`
}

func gerritState(status string) State {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "MERGED":
		return StateMerged
	case "ABANDONED":
		return StateClosed
	default:
		return StateOpen
	}
}

func gerritScore(value int) string {
	if value > 0 {
		return "+" + strconv.Itoa(value)
	}
	return strconv.Itoa(value)
}

// gerritCurrentVotes keeps the last current vote per account, including the
// zero-value removals Gerrit can report, then summarizes the label's range.
func gerritCurrentVotes(label gerritLabel) map[string]int {
	votes := map[string]int{}
	for index, approval := range label.All {
		name := approval.displayName()
		if name == "" {
			name = "#" + strconv.Itoa(index)
		}
		votes[name] = approval.Value
	}
	for name, value := range votes {
		if value == 0 {
			delete(votes, name)
		}
	}
	return votes
}

func gerritReviewDecision(labels map[string]gerritLabel) string {
	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}
	sort.Strings(names)
	var parts []string
	for _, name := range names {
		low, high := 0, 0
		for _, value := range gerritCurrentVotes(labels[name]) {
			low, high = min(low, value), max(high, value)
		}
		value := high
		if low < 0 {
			value = low
		}
		if value != 0 {
			parts = append(parts, name+" "+gerritScore(value))
		}
	}
	return strings.Join(parts, " · ")
}

func gerritChangeURL(root, project string, number int) string {
	if root == "" || project == "" || number <= 0 {
		return ""
	}
	return safeWebURL(strings.TrimRight(root, "/") + "/c/" + url.PathEscape(project) + "/+/" + strconv.Itoa(number))
}

func (change gerritChange) changeRequest(root string) ChangeRequest {
	project := change.Project
	// Project comes from the selected Gerrit response, rather than assuming a
	// cross-server query cannot return another project's change.
	return ChangeRequest{
		Provider: Gerrit, Number: change.Number, Title: change.Subject,
		State: gerritState(change.Status), Draft: change.WorkInProgress, PatchSet: change.CurrentRevisionNumber,
		URL:    gerritChangeURL(root, project, change.Number),
		Author: change.Owner.displayName(), AuthorAvatar: change.Owner.avatar(root),
		TargetBranch:   change.Branch,
		ReviewDecision: gerritReviewDecision(change.Labels),
		Labels:         append([]string(nil), change.Hashtags...),
		CreatedAt:      gerritTime(change.Created),
		UpdatedAt:      gerritTime(change.Updated),
		EndedAt:        gerritTime(change.Submitted),
	}
}

func gerritQueryValue(value string) string {
	return strconv.Quote(strings.TrimSpace(value))
}

// gerritChangeQuery builds one server-scoped Gerrit query. Unsupported fields
// are rejected, never silently discarded to return a misleadingly broad list.
func gerritChangeQuery(query Query, project string, limit int) (string, error) {
	if query.Assignee != "" {
		return "", errors.New("gerrit: assignee filtering is not supported by this version")
	}
	if query.SourceBranch != "" {
		return "", errors.New("gerrit changes have a destination branch, not a source branch")
	}
	if query.Label != "" && strings.TrimSpace(query.Label) == "" {
		return "", errors.New("gerrit: a hashtag filter cannot be blank")
	}
	order, direction := query.sortValues()
	if order != SortUpdated || direction != SortDescending {
		return "", errors.New("gerrit: only newest-first updated ordering is supported")
	}
	parts := []string{"project:" + gerritQueryValue(project)}
	state := query.State
	if state == "" {
		state = FilterAll
	}
	switch state {
	case FilterOpen:
		parts = append(parts, "status:open")
	case FilterMerged:
		parts = append(parts, "status:merged")
	case FilterClosed:
		// status:closed also includes merged changes, unlike the app's Closed tab.
		parts = append(parts, "status:abandoned")
	default:
		parts = append(parts, "(status:open OR status:closed)")
	}
	add := func(operator, value string) {
		if value = strings.TrimSpace(value); value != "" {
			parts = append(parts, operator+":"+gerritQueryValue(value))
		}
	}
	add("message", query.Text)
	add("owner", strings.TrimPrefix(query.Author, "@"))
	add("reviewer", strings.TrimPrefix(query.Reviewer, "@"))
	add("branch", query.TargetBranch)
	add("hashtag", query.Label)
	from, to := query.updatedRange()
	if !from.IsZero() {
		add("after", from.Format("2006-01-02 15:04:05 -0700"))
	}
	if !to.IsZero() {
		add("before", to.Format("2006-01-02 15:04:05.000 -0700"))
	}
	switch query.Draft {
	case DraftOnly:
		parts = append(parts, "is:wip")
	case DraftExclude:
		parts = append(parts, "-is:wip")
	}
	values := url.Values{
		"q": {strings.Join(parts, " ")},
		"n": {strconv.Itoa(limit)},
		"o": {"LABELS", "DETAILED_LABELS", "DETAILED_ACCOUNTS"},
	}
	if page := max(query.Page, 1); page > 1 {
		values.Set("S", strconv.Itoa((page-1)*limit))
	}
	return "changes/?" + values.Encode(), nil
}

func (c *cliClient) searchGerrit(ctx context.Context, query Query, limit int) ([]ChangeRequest, error) {
	root, project, err := c.gerritTarget(ctx)
	if err != nil {
		return nil, err
	}
	if project == "" {
		return nil, errors.New("gerrit could not determine the project; set it in Git setup")
	}
	if query.State == "" {
		query.State = FilterAll
	}
	endpoint, err := gerritChangeQuery(query, project, limit)
	if err != nil {
		return nil, err
	}
	data, err := c.api(ctx, gerritTool, endpoint)
	if err != nil {
		return nil, err
	}
	changes, _, err := decodeList[gerritChange](ctx, data)
	if err != nil {
		return nil, fmt.Errorf("decode Gerrit changes: %w", err)
	}
	requests := make([]ChangeRequest, 0, len(changes))
	for _, change := range changes {
		requests = append(requests, change.changeRequest(root))
	}
	return requests, nil
}
