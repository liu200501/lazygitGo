package forge

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DraftFilter narrows a listing by draft status.
type DraftFilter int

const (
	DraftAny DraftFilter = iota
	DraftOnly
	DraftExclude
)

// SortField names the server-side ordering shared by the request list. GitLab
// supports every value; GitHub supports created_at and updated_at.
type SortField string

const (
	SortCreated       SortField = "created_at"
	SortUpdated       SortField = "updated_at"
	SortMerged        SortField = "merged_at"
	SortLabelPriority SortField = "label_priority"
	SortPriority      SortField = "priority"
	SortMilestoneDue  SortField = "milestone_due"
	SortPopularity    SortField = "popularity"
	SortTitle         SortField = "title"
	// SortComments is the number of comments, for issues on GitHub.
	SortComments SortField = "comments"
)

type SortDirection string

const (
	SortDescending SortDirection = "desc"
	SortAscending  SortDirection = "asc"
)

// Query is the provider-neutral search a listing can be narrowed by. Empty
// fields do not narrow. Dates are YYYY-MM-DD, whole days where the reader is, and
// apply to the last update.
type Query struct {
	State         StateFilter
	Text          string
	Author        string
	Assignee      string
	Reviewer      string
	SourceBranch  string
	TargetBranch  string
	Label         string
	UpdatedAfter  string
	UpdatedBefore string
	Draft         DraftFilter
	OrderBy       SortField
	Sort          SortDirection
	// Page is the 1-based page of the listing; zero is the first.
	Page int
}

// ValidDate reports whether value is empty or a YYYY-MM-DD date.
func ValidDate(value string) bool {
	if value == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

// updatedRange is when the first day begins and the last one ends, in UTC: a host
// takes a bare date for a day of its own. A side that is not set is zero.
func (q Query) updatedRange() (from, to time.Time) {
	if day, err := time.ParseInLocation("2006-01-02", q.UpdatedAfter, time.Local); err == nil {
		from = day.UTC()
	}
	if day, err := time.ParseInLocation("2006-01-02", q.UpdatedBefore, time.Local); err == nil {
		to = day.AddDate(0, 0, 1).Add(-time.Nanosecond).UTC()
	}
	return from, to
}

func (q Query) filtered() bool {
	return q.Text != "" || q.Author != "" || q.Assignee != "" || q.Reviewer != "" || q.SourceBranch != "" ||
		q.TargetBranch != "" || q.Label != "" || q.UpdatedAfter != "" || q.UpdatedBefore != "" || q.Draft != DraftAny ||
		q.OrderBy != "" || q.Sort != ""
}

func (q Query) sortValues() (SortField, SortDirection) {
	field := q.OrderBy
	switch field {
	case SortCreated, SortUpdated, SortMerged, SortLabelPriority, SortPriority, SortMilestoneDue, SortPopularity, SortTitle:
	default:
		field = SortUpdated
	}
	direction := q.Sort
	if direction != SortAscending && direction != SortDescending {
		direction = SortDescending
	}
	return field, direction
}

// gitlabEndpoint builds a merge-request listing of the current project. The
// response uses the same field names the glab listing parser already accepts.
func (q Query) gitlabEndpoint(filter StateFilter, limit int) string {
	values := url.Values{}
	state := "all"
	switch filter {
	case FilterOpen:
		state = "opened"
	case FilterMerged:
		state = "merged"
	case FilterClosed:
		state = "closed"
	}
	values.Set("state", state)
	values.Set("per_page", strconv.Itoa(limit))
	values.Set("with_labels_details", "true")
	if q.Page > 1 {
		values.Set("page", strconv.Itoa(q.Page))
	}
	orderBy, direction := q.sortValues()
	values.Set("order_by", string(orderBy))
	values.Set("sort", string(direction))
	set := func(key, value string) {
		if value = strings.TrimSpace(value); value != "" {
			values.Set(key, value)
		}
	}
	set("search", q.Text)
	set("author_username", strings.TrimPrefix(q.Author, "@"))
	set("assignee_username", strings.TrimPrefix(q.Assignee, "@"))
	set("reviewer_username", strings.TrimPrefix(q.Reviewer, "@"))
	set("source_branch", q.SourceBranch)
	set("target_branch", q.TargetBranch)
	set("labels", q.Label)
	from, to := q.updatedRange()
	if !from.IsZero() {
		values.Set("updated_after", from.Format(time.RFC3339))
	}
	if !to.IsZero() {
		values.Set("updated_before", to.Format(time.RFC3339))
	}
	switch q.Draft {
	case DraftOnly:
		values.Set("wip", "yes")
	case DraftExclude:
		values.Set("wip", "no")
	}
	return "projects/:fullpath/merge_requests?" + values.Encode()
}

// githubSearches are the searches that together find the query's requests, none
// of them twice. GitHub drops a reviewer from "review-requested" once they have
// reviewed, so a reviewer takes two: who is asked, and who has reviewed. An
// author who answers a review counts as reviewing, and is left out.
func (q Query) githubSearches() []string {
	reviewer := githubValue(strings.TrimPrefix(strings.TrimSpace(q.Reviewer), "@"))
	if reviewer == "" {
		return []string{q.githubSearch("")}
	}
	return []string{
		q.githubSearch("review-requested:" + reviewer + " -reviewed-by:" + reviewer),
		q.githubSearch("reviewed-by:" + reviewer + " -author:" + reviewer),
	}
}

func githubValue(value string) string {
	value = strings.TrimSpace(value)
	// A comma outside quotes means "or".
	if strings.ContainsAny(value, " \t\",") {
		value = strconv.Quote(value)
	}
	return value
}

// githubUpdated is the qualifier for the time of the last update, "" for any.
func githubUpdated(from, to time.Time) string {
	switch {
	case !from.IsZero() && !to.IsZero():
		return "updated:" + from.Format(time.RFC3339) + ".." + to.Format(time.RFC3339)
	case !from.IsZero():
		return "updated:>=" + from.Format(time.RFC3339)
	case !to.IsZero():
		return "updated:<=" + to.Format(time.RFC3339)
	}
	return ""
}

// githubSearch builds the search qualifiers gh passes to GitHub, with those that
// find the reviewer.
func (q Query) githubSearch(reviewer string) string {
	var parts []string
	if text := strings.TrimSpace(q.Text); text != "" {
		parts = append(parts, text)
	}
	add := func(qualifier, value string) {
		if value = githubValue(value); value != "" {
			parts = append(parts, qualifier+":"+value)
		}
	}
	add("author", strings.TrimPrefix(q.Author, "@"))
	add("assignee", strings.TrimPrefix(q.Assignee, "@"))
	if reviewer != "" {
		parts = append(parts, reviewer)
	}
	add("head", q.SourceBranch)
	add("base", q.TargetBranch)
	add("label", q.Label)
	if updated := githubUpdated(q.updatedRange()); updated != "" {
		parts = append(parts, updated)
	}
	switch q.Draft {
	case DraftOnly:
		parts = append(parts, "draft:true")
	case DraftExclude:
		parts = append(parts, "draft:false")
	}
	// GitHub's "closed" includes merged requests, which have their own tab.
	if q.State == FilterClosed {
		parts = append(parts, "is:unmerged")
	}
	orderBy, direction := q.sortValues()
	switch orderBy {
	case SortCreated:
		parts = append(parts, "sort:created-"+string(direction))
	case SortUpdated:
		parts = append(parts, "sort:updated-"+string(direction))
	}
	return strings.Join(parts, " ")
}
