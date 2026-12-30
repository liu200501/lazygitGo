package forge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

func gerritTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if parsed, err := time.Parse("2006-01-02 15:04:05.999999999 -0700", value); err == nil {
		return parsed
	}
	parsed, _ := time.ParseInLocation("2006-01-02 15:04:05.999999999", value, time.UTC)
	return parsed
}

func gerritVotes(labels map[string]gerritLabel, root string) []LabelVote {
	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}
	sort.Strings(names)
	var votes []LabelVote
	for _, name := range names {
		current := gerritCurrentVotes(labels[name])
		accounts := make([]string, 0, len(current))
		for account := range current {
			accounts = append(accounts, account)
		}
		sort.Strings(accounts)
		byName := make(map[string]gerritAccount, len(labels[name].All))
		for _, approval := range labels[name].All {
			byName[approval.displayName()] = approval.gerritAccount
		}
		for _, account := range accounts {
			person := byName[account]
			username := person.Username
			if username == "" {
				username = account
			}
			votes = append(votes, LabelVote{
				Label: name, Score: gerritScore(current[account]),
				Person: Person{Username: username, Name: person.Name, Avatar: person.avatar(root)},
			})
		}
	}
	return votes
}

// reviewers are who is asked to review, by their vote on the code. The owner
// becomes one by answering a comment, and is left out as on Gerrit's own page.
func (change gerritChange) reviewers(root string) []Reviewer {
	votes := map[int]int{}
	for _, vote := range change.Labels[gerritReviewLabel].All {
		votes[vote.AccountID] = vote.Value
	}
	var reviewers []Reviewer
	for _, account := range change.Reviewers["REVIEWER"] {
		if account.AccountID == change.Owner.AccountID {
			continue
		}
		vote := votes[account.AccountID]
		_, turn := change.Attention[strconv.Itoa(account.AccountID)]
		reviewers = append(reviewers, Reviewer{Person: account.person(root), Approved: vote >= 2, ChangesRequested: vote < 0,
			Awaited:   turn || vote == 0,
			Requested: slices.ContainsFunc(change.Removable, func(a gerritAccount) bool { return a.AccountID == account.AccountID })})
	}
	return reviewers
}

func (c *cliClient) gerritRawAPI(ctx context.Context, endpoint string) ([]byte, error) {
	output, err := c.runner.RunHostingCommand(ctx, gerritTool, []string{"api", "--raw", endpoint})
	if err != nil {
		return nil, err
	}
	return []byte(output), nil
}

const gerritDecodedResponseLimit = 32 << 20

func gerritBase64(data []byte) ([]byte, error) {
	reader := base64.NewDecoder(base64.StdEncoding, strings.NewReader(strings.TrimSpace(string(data))))
	decoded, err := io.ReadAll(io.LimitReader(reader, gerritDecodedResponseLimit+1))
	if err != nil {
		return nil, fmt.Errorf("decode Gerrit base64 response: %w", err)
	}
	if len(decoded) > gerritDecodedResponseLimit {
		return nil, errors.New("the Gerrit response is too large")
	}
	return decoded, nil
}

// gerritPatchFilename accepts Git's a/ and b/ names, including C-style quoted
// filenames, without decoding tabs that are part of the patch itself.
func gerritPatchFilename(value string) string {
	value = strings.TrimSpace(value)
	if value == "/dev/null" {
		return ""
	}
	if unquoted, err := strconv.Unquote(value); err == nil {
		value = unquoted
	}
	value = strings.TrimPrefix(value, "a/")
	value = strings.TrimPrefix(value, "b/")
	return value
}

func gerritDiffHeaderPaths(line string) (string, string) {
	rest := strings.TrimSpace(strings.TrimPrefix(line, "diff --git "))
	if rest == "" {
		return "", ""
	}
	if rest[0] == '"' {
		// Two adjacent quoted paths can contain spaces and escaped quotes.
		read := func(value string) (name, remaining string, ok bool) {
			escaped := false
			for index := 1; index < len(value); index++ {
				switch {
				case escaped:
					escaped = false
				case value[index] == '\\':
					escaped = true
				case value[index] == '"':
					name, err := strconv.Unquote(value[:index+1])
					return name, strings.TrimSpace(value[index+1:]), err == nil
				}
			}
			return "", "", false
		}
		oldPath, remaining, ok := read(rest)
		if ok {
			newPath, _, newOK := read(remaining)
			if newOK {
				return gerritPatchFilename(oldPath), gerritPatchFilename(newPath)
			}
		}
	}
	// For an ordinary add/modify/delete the same name appears twice, so the
	// correct separator is the one which makes both sides equal. Rename headers
	// are refined from their explicit rename from/to lines below.
	separator := -1
	for index := 0; index < len(rest); index++ {
		if strings.HasPrefix(rest[index:], " b/") {
			oldPath := gerritPatchFilename(rest[:index])
			newPath := gerritPatchFilename(rest[index+1:])
			if oldPath == newPath {
				return oldPath, newPath
			}
			separator = index
		}
	}
	if separator >= 0 {
		return gerritPatchFilename(rest[:separator]), gerritPatchFilename(rest[separator+1:])
	}
	return "", ""
}

type gerritPatchPart struct {
	path, previousPath string
	patch              string
}

// splitGerritPatch drops the mbox commit-message envelope and returns one
// patch per current file path for joining with CURRENT_FILES metadata.
func splitGerritPatch(text string) map[string]gerritPatchPart {
	lines := strings.SplitAfter(text, "\n")
	end := len(lines)
	if end > 0 && lines[end-1] == "" {
		// SplitAfter preserves the empty item after a final newline.
		end--
	}
	if end >= 2 && strings.TrimRight(lines[end-2], "\r\n") == "-- " {
		lines = lines[:end-2]
	}
	result := map[string]gerritPatchPart{}
	var current gerritPatchPart
	var body strings.Builder
	inside := false
	flush := func() {
		if !inside {
			return
		}
		if current.path == "" {
			current.path = current.previousPath
		}
		if current.previousPath == current.path {
			current.previousPath = ""
		}
		current.patch = body.String()
		if current.path != "" {
			// Key only by the new name: swap-renames also exist, and mapping old
			// names as aliases would overwrite one side with the other.
			result[current.path] = current
		}
		body.Reset()
	}
	for _, raw := range lines {
		line := strings.TrimRight(raw, "\r\n")
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			inside = true
			current = gerritPatchPart{}
			current.previousPath, current.path = gerritDiffHeaderPaths(line)
			body.WriteString(raw)
			continue
		}
		if !inside {
			continue
		}
		body.WriteString(raw)
		switch {
		case strings.HasPrefix(line, "rename from ") || strings.HasPrefix(line, "copy from "):
			current.previousPath = strings.TrimSpace(line[strings.Index(line, " from ")+len(" from "):])
		case strings.HasPrefix(line, "rename to ") || strings.HasPrefix(line, "copy to "):
			current.path = strings.TrimSpace(line[strings.Index(line, " to ")+len(" to "):])
		case strings.HasPrefix(line, "--- "):
			if path := gerritPatchFilename(strings.TrimPrefix(line, "--- ")); path != "" {
				current.previousPath = path
			}
		case strings.HasPrefix(line, "+++ "):
			if path := gerritPatchFilename(strings.TrimPrefix(line, "+++ ")); path != "" {
				current.path = path
			}
		}
	}
	flush()
	return result
}

func gerritFileStatus(status string) string {
	switch strings.ToUpper(status) {
	case "A":
		return "Added"
	case "D":
		return "Deleted"
	case "R":
		return "Renamed"
	case "C":
		return "Copied"
	case "W":
		return "Rewritten"
	default:
		return "Modified"
	}
}

type gerritComment struct {
	ID              string              `json:"id"`
	Path            string              `json:"path"`
	Side            string              `json:"side"`
	Line            int                 `json:"line"`
	InReplyTo       string              `json:"in_reply_to"`
	Message         string              `json:"message"`
	Updated         string              `json:"updated"`
	Author          gerritAccount       `json:"author"`
	Tag             string              `json:"tag"`
	Unresolved      bool                `json:"unresolved"`
	PatchSet        int                 `json:"patch_set"`
	CommitID        string              `json:"commit_id"`
	ChangeMessageID string              `json:"change_message_id"`
	Range           *gerritCommentRange `json:"range"`
}

type gerritCommentRange struct {
	StartLine int `json:"start_line"`
	StartChar int `json:"start_character"`
	EndLine   int `json:"end_line"`
	EndChar   int `json:"end_character"`
}

type gerritCommentWithPath struct {
	path string
	gerritComment
}

func specialGerritCommentPath(path string) string {
	switch path {
	case "/COMMIT_MSG":
		return "Commit message"
	case "/MERGE_LIST":
		return "Merge list"
	}
	return ""
}

// parentsFirst keeps the order of time but never puts a reply before the
// comment it answers: Gerrit's times are whole seconds, so they tie.
func parentsFirst(comments []gerritCommentWithPath) []gerritCommentWithPath {
	index := make(map[string]int, len(comments))
	for i, c := range comments {
		index[c.ID] = i
	}
	placed := make([]bool, len(comments))
	ordered := make([]gerritCommentWithPath, 0, len(comments))
	var place func(int)
	place = func(i int) {
		if placed[i] {
			return
		}
		placed[i] = true
		if parent, ok := index[comments[i].InReplyTo]; ok {
			place(parent)
		}
		ordered = append(ordered, comments[i])
	}
	for i := range comments {
		place(i)
	}
	return ordered
}

func gerritDiscussions(input map[string][]gerritComment, currentPatch int, headSHA, root string) []Discussion {
	var comments []gerritCommentWithPath
	paths := make([]string, 0, len(input))
	for path := range input {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		for _, comment := range input[path] {
			comments = append(comments, gerritCommentWithPath{path: path, gerritComment: comment})
		}
	}
	sort.SliceStable(comments, func(i, j int) bool {
		return gerritTime(comments[i].Updated).Before(gerritTime(comments[j].Updated))
	})
	comments = parentsFirst(comments)
	var result []Discussion
	roots := map[string]int{}
	for _, item := range comments {
		comment := item.gerritComment
		path := comment.Path
		if path == "" {
			path = item.path
		}
		rootIndex, isReply := roots[comment.InReplyTo]
		if comment.InReplyTo == "" || !isReply {
			special := specialGerritCommentPath(path)
			kind := DiscussionCode
			if special != "" {
				// These are not ordinary source files: don't ask the diff pane to
				// find source lines from magic Gerrit paths.
				path = ""
				kind = DiscussionGeneral
			} else if comment.Line == 0 {
				kind = DiscussionThread
			}
			discussion := Discussion{
				ID: comment.ID, PatchSet: comment.PatchSet, Kind: kind, Author: comment.Author.displayName(),
				AuthorAvatar: comment.Author.avatar(root), Body: comment.Message, CreatedAt: gerritTime(comment.Updated),
				System:   strings.HasPrefix(comment.Tag, "autogenerated:"),
				Resolved: !comment.Unresolved, Path: path, Line: comment.Line, OldSide: comment.Side == "PARENT",
				Outdated: currentPatch > 0 && comment.PatchSet > 0 && comment.PatchSet < currentPatch ||
					headSHA != "" && comment.CommitID != "" && comment.CommitID != headSHA,
			}
			if special != "" {
				discussion.State = special
			}
			if lines := comment.Range; lines != nil && lines.StartLine > 0 && lines.StartLine < comment.Line {
				discussion.StartLine = lines.StartLine
			}
			discussion.Resolvable = !discussion.System
			result = append(result, discussion)
			rootIndex = len(result) - 1
			roots[comment.ID] = rootIndex
			continue
		}
		rootDiscussion := &result[rootIndex]
		rootDiscussion.Replies = append(rootDiscussion.Replies, Comment{
			ID: comment.ID, Author: comment.Author.displayName(), AuthorAvatar: comment.Author.avatar(root),
			Body: comment.Message, CreatedAt: gerritTime(comment.Updated),
		})
		rootDiscussion.PatchSet = comment.PatchSet
		// Gerrit stores a thread's resolution in its chronologically last comment.
		rootDiscussion.Resolved = !comment.Unresolved
		rootDiscussion.ResolvedBy = comment.Author.displayName()
		rootDiscussion.ResolvedAt = gerritTime(comment.Updated)
		roots[comment.ID] = rootIndex
	}
	return result
}

type gerritMessage struct {
	ID             string        `json:"id"`
	Tag            string        `json:"tag"`
	Author         gerritAccount `json:"author"`
	RealAuthor     gerritAccount `json:"real_author"`
	Date           string        `json:"date"`
	Message        string        `json:"message"`
	RevisionNumber int           `json:"_revision_number"`
}

func gerritMessageDiscussion(message gerritMessage, currentPatch int, root string) Discussion {
	author := message.RealAuthor
	if author.displayName() == "" {
		author = message.Author
	}
	return Discussion{
		ID: message.ID, Kind: DiscussionGeneral, Author: author.displayName(), AuthorAvatar: author.avatar(root),
		Body: gerritPatchSetLine.ReplaceAllString(message.Message, ""), CreatedAt: gerritTime(message.Date), System: strings.HasPrefix(message.Tag, "autogenerated:"),
		Outdated: currentPatch > 0 && message.RevisionNumber > 0 && message.RevisionNumber < currentPatch,
	}
}

func (c *cliClient) getGerrit(ctx context.Context, request ChangeRequest) (Detail, error) {
	root, _, err := c.gerritTarget(ctx)
	if err != nil {
		return Detail{}, err
	}
	base := "changes/" + strconv.Itoa(request.Number)
	options := []string{"CURRENT_REVISION", "CURRENT_COMMIT", "CURRENT_FILES", "LABELS", "DETAILED_LABELS", "DETAILED_ACCOUNTS", "MESSAGES", "SUBMITTABLE"}
	query := url.Values{}
	for _, option := range options {
		query.Add("o", option)
	}
	data, err := c.api(ctx, gerritTool, base+"/detail?"+query.Encode())
	if err != nil {
		return Detail{}, fmt.Errorf("load Gerrit change detail: %w", err)
	}
	var change gerritChange
	changeErr := json.Unmarshal(data, &change)
	if changeErr != nil && !misfit(changeErr) {
		return Detail{}, fmt.Errorf("decode Gerrit change detail: %w", changeErr)
	}
	revision, ok := change.Revisions[change.CurrentRevision]
	if !ok {
		return Detail{}, errors.New("Gerrit did not return the current revision")
	}
	patchSet := change.CurrentRevisionNumber
	if patchSet == 0 {
		patchSet = revision.Number
	}
	detail := Detail{
		Description: revision.Commit.Message,
		HeadSHA:     revision.Commit.Commit, ChangeID: change.ChangeID, PatchSet: patchSet,
		Votes: gerritVotes(change.Labels, root),
		Side:  Sidebar{ApprovalsLeft: -1},
	}
	detail.Side.Reviewers = change.reviewers(root)
	if detail.Description == "" {
		detail.Description = change.Subject
	}
	if detail.HeadSHA == "" {
		detail.HeadSHA = change.CurrentRevision
	}
	if err := detail.missFields(changeErr); err != nil {
		return Detail{}, fmt.Errorf("decode Gerrit change detail: %w", err)
	}
	if len(revision.Commit.Parents) > 0 {
		detail.BaseSHA, detail.StartSHA = revision.Commit.Parents[0].Commit, revision.Commit.Parents[0].Commit
	}
	if change.Submittable {
		detail.MergeStatus = "Submittable"
	}
	detail.Commits = []ReviewCommit{{
		SHA: detail.HeadSHA, Title: revision.Commit.Subject,
		Author: revision.Commit.Author.Name, AuthoredAt: gerritTime(revision.Commit.Author.Date),
	}}
	if detail.Commits[0].Title == "" {
		detail.Commits[0].Title = change.Subject
	}

	parts := map[string]gerritPatchPart{}
	patchData, patchErr := c.gerritRawAPI(ctx, base+"/revisions/current/patch")
	if patchErr != nil && ctx.Err() != nil {
		return Detail{}, ctx.Err()
	}
	detail.miss(PartChanges, patchErr)
	if patchErr == nil {
		patch, err := gerritBase64(patchData)
		if err == nil {
			parts = splitGerritPatch(string(patch))
		}
	}
	// A patch is optional compared with the review itself. Its endpoint can be
	// unavailable on an older server, too large, or hidden by server rules.
	// Keep the detail usable and mark every missing file patch as truncated.
	// Transport failures are retained in the shared hosting command log.
	paths := make([]string, 0, len(revision.Files))
	for path := range revision.Files {
		if strings.HasPrefix(path, "/") {
			// /COMMIT_MSG and /MERGE_LIST are Gerrit magic review locations,
			// not files in the source tree.
			continue
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		metadata := revision.Files[path]
		part, found := parts[path]
		previousPath := metadata.OldPath
		if previousPath == "" {
			previousPath = part.previousPath
		}
		status := metadata.Status
		if status == "" && previousPath != "" {
			status = "R"
		}
		file := ChangedFile{
			Path: path, PreviousPath: previousPath, Status: gerritFileStatus(status),
			Additions: metadata.LinesInserted, Deletions: metadata.LinesDeleted,
			Truncated: !found && metadata.LinesInserted+metadata.LinesDeleted > 0,
		}
		if found {
			file.Patch = part.patch
			if file.Additions == 0 && file.Deletions == 0 && !metadata.Binary {
				file.Additions, file.Deletions = patchStats(file.Patch)
			}
		}
		detail.Files = append(detail.Files, file)
	}

	commentsData, err := c.api(ctx, gerritTool, base+"/comments")
	if err != nil {
		return Detail{}, fmt.Errorf("load Gerrit comments: %w", err)
	}
	var lists map[string]partialList[gerritComment]
	detail.miss(PartDiscussions, json.Unmarshal(commentsData, &lists))
	comments := make(map[string][]gerritComment, len(lists))
	for path, list := range lists {
		comments[path] = list.items
		detail.miss(PartDiscussions, list.missed())
	}
	detail.Checks = gerritChecks(change.Messages, patchSet)
	detail.Discussions = gerritDiscussions(comments, patchSet, detail.HeadSHA, root)
	for _, message := range change.Messages {
		detail.Discussions = append(detail.Discussions, gerritMessageDiscussion(message, patchSet, root))
	}
	sort.SliceStable(detail.Discussions, func(i, j int) bool {
		return detail.Discussions[i].CreatedAt.Before(detail.Discussions[j].CreatedAt)
	})
	return detail, nil
}

// gerritPatchSetLine is what Gerrit puts above a comment, and leaves out on its
// own pages. A vote follows it on the same line and is kept.
var gerritPatchSetLine = regexp.MustCompile(`^Patch Set \d+:\n\n`)
