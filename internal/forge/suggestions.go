package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Suggestion is a change of some lines that a comment proposes, in a fenced
// block whose language is "suggestion".
type Suggestion struct {
	// ID is the server's own key for it, where the server applies it itself.
	ID string
	// Index is its place among those of its comment, from 0.
	Index int
	Path  string
	// First and Last are the lines of the new version it replaces.
	First, Last int
	// Lines stand in their place; none deletes them.
	Lines   []string
	Applied bool
	// Open says it can still be applied: the commented lines are as they were.
	Open bool
}

// ErrSuggestionMoved refuses a suggestion whose lines are no longer the ones
// it was made for.
const ErrSuggestionMoved = Notice("The branch has changed since this was read. Refresh, then look at the suggestion again")

// SuggestionBlock is the text of a comment that proposes lines in place of
// count lines, which end at the commented one.
func SuggestionBlock(provider Provider, lines []string, count int) string {
	fence := "```"
	for _, line := range lines {
		for strings.Contains(line, fence) {
			fence += "`"
		}
	}
	language := "suggestion"
	if provider == GitLab {
		language = "suggestion:-" + strconv.Itoa(max(count-1, 0)) + "+0"
	}
	return fence + language + "\n" + strings.Join(append(slices.Clone(lines), fence), "\n")
}

type suggestionBlock struct {
	// above and below count further lines, which only GitLab's form names.
	ranged       bool
	above, below int
	lines        []string
	// from and to are the lines of the comment it takes, its fences included.
	from, to int
}

var (
	fenceLine      = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	suggestionInfo = regexp.MustCompile(`^suggestion(?::-(\d+)\+(\d+))?$`)
)

// suggestionBlocks finds the changes a comment proposes.
func suggestionBlocks(body string) []suggestionBlock {
	if !strings.Contains(body, "suggestion") {
		return nil
	}
	var blocks []suggestionBlock
	fence := ""
	var open *suggestionBlock
	for at, line := range bodyLines(body) {
		match := fenceLine.FindStringSubmatch(line)
		if fence == "" {
			if match == nil || match[1][0] == '`' && strings.Contains(match[2], "`") {
				continue
			}
			fence = match[1]
			word, _, _ := strings.Cut(strings.TrimSpace(match[2]), " ")
			if info := suggestionInfo.FindStringSubmatch(word); info != nil {
				open = &suggestionBlock{ranged: info[1] != "", from: at}
				open.above, _ = strconv.Atoi(info[1])
				open.below, _ = strconv.Atoi(info[2])
			}
			continue
		}
		if match != nil && match[1][0] == fence[0] && len(match[1]) >= len(fence) && strings.TrimSpace(match[2]) == "" {
			if open != nil {
				open.to = at + 1
				blocks = append(blocks, *open)
			}
			fence, open = "", nil
			continue
		}
		if open != nil {
			open.lines = append(open.lines, line)
		}
	}
	return blocks
}

func bodyLines(body string) []string {
	return strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
}

// CommentPart is a stretch of a comment: text, or one of the changes it
// proposes.
type CommentPart struct {
	Text string
	// Suggestion is the place of the change among the comment's, from 0, and -1
	// for text.
	Suggestion int
}

// CommentParts takes a comment apart at the changes it proposes.
func CommentParts(body string) []CommentPart {
	blocks := suggestionBlocks(body)
	if len(blocks) == 0 {
		return []CommentPart{{Text: body, Suggestion: -1}}
	}
	var parts []CommentPart
	lines, at := bodyLines(body), 0
	text := func(to int) {
		if said := strings.Join(lines[at:to], "\n"); strings.TrimSpace(said) != "" {
			parts = append(parts, CommentPart{Text: said, Suggestion: -1})
		}
	}
	for i, block := range blocks {
		text(block.from)
		parts = append(parts, CommentPart{Text: strings.Join(lines[block.from:block.to], "\n"), Suggestion: i})
		at = block.to
	}
	text(len(lines))
	return parts
}

// findSuggestions reads the changes the comments on the diff propose. Where
// the server has read them itself, its word stands.
func (d *Detail) findSuggestions() {
	for i := range d.Discussions {
		discussion := &d.Discussions[i]
		if discussion.Path == "" || discussion.Line <= 0 || discussion.OldSide || discussion.System {
			continue
		}
		if discussion.Suggestions == nil {
			discussion.Suggestions = discussion.suggestions(discussion.Body)
		}
		for j := range discussion.Replies {
			if reply := &discussion.Replies[j]; reply.Suggestions == nil {
				reply.Suggestions = discussion.suggestions(reply.Body)
			}
		}
	}
}

// suggestions reads the changes one comment of the thread proposes.
func (d Discussion) suggestions(body string) []Suggestion {
	var found []Suggestion
	for i, block := range suggestionBlocks(body) {
		first := d.Line
		if d.StartLine > 0 {
			first = d.StartLine
		}
		last := d.Line
		if block.ranged {
			first, last = max(d.Line-block.above, 1), d.Line+block.below
		}
		found = append(found, Suggestion{Index: i, Path: d.Path, First: first, Last: last, Lines: block.lines, Open: !d.Outdated})
	}
	return found
}

func (s gitlabSuggestion) suggestion(path string, index int) Suggestion {
	suggestion := Suggestion{ID: strconv.FormatInt(s.ID, 10), Index: index, Path: path,
		First: s.FromLine, Last: s.ToLine, Applied: s.Applied, Open: s.CanApply}
	if text := strings.TrimSuffix(s.ToContent, "\n"); s.ToContent != "" {
		suggestion.Lines = strings.Split(text, "\n")
	}
	return suggestion
}

// SuggestionChoice is one suggestion to apply, in the comment it is in.
type SuggestionChoice struct {
	Suggestion
	Discussion Discussion
	// CommentID is the comment of the thread that proposes it.
	CommentID string
	// Message is the commit message; empty keeps the server's, or the app's.
	Message string
	// HeadSHA is the commit the reader saw it at.
	HeadSHA string
}

func (c *cliClient) ApplySuggestion(ctx context.Context, request ChangeRequest, choice SuggestionChoice) error {
	switch {
	case choice.Applied:
		return Notice("This suggestion was already applied")
	case !choice.Open:
		return ErrSuggestionMoved
	case choice.Path == "" || choice.First <= 0 || choice.Last < choice.First:
		return errors.New("a file and line are required")
	case choice.HeadSHA == "":
		return errors.New("the commit being changed is unknown; refresh the request")
	}
	choice.Message = strings.TrimSpace(choice.Message)
	return c.change(ctx, request, func(a adapter) error { return a.applySuggestion(ctx, request, choice) })
}

// message is the commit message to use where the app makes the commit.
func (c SuggestionChoice) message() string {
	if c.Message != "" {
		return c.Message
	}
	return "Apply suggestion to " + c.Path
}

// apply gives the file's text with the suggestion in it.
func (s Suggestion) apply(content string) (string, error) {
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if s.First <= 0 || s.Last < s.First || s.Last > len(lines) {
		return "", ErrSuggestionMoved
	}
	ending := "\n"
	if strings.HasSuffix(lines[s.First-1], "\r\n") {
		ending = "\r\n"
	}
	var changed []string
	for _, line := range s.Lines {
		changed = append(changed, strings.TrimSuffix(line, "\r")+ending)
	}
	// The file keeps an end without a line break, where it had one.
	unended := !strings.HasSuffix(lines[len(lines)-1], "\n")
	text := strings.Join(slices.Concat(lines[:s.First-1], changed, lines[s.Last:]), "")
	if unended && s.Last == len(lines) {
		text = strings.TrimSuffix(text, ending)
	}
	if text == content {
		return "", Notice("The file already reads as suggested")
	}
	return text, nil
}

func base64Text(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }
