package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// copyCommitMarkdown reads the commit's full message and changed files, which
// the view it is asked from may not hold, and copies the commit as Markdown.
func (a *app) copyCommitMarkdown(commit repository.Commit) {
	if a.session == nil {
		return
	}
	session := a.session
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		history := requireHistorySession(session)
		message, err := history.CommitMessage(ctx, commit)
		// Without the list the rest is still worth copying.
		files, filesErr := history.CommitFiles(ctx, commit)
		if filesErr != nil {
			files = nil
		}
		a.updateChanged(func() bool {
			if err != nil {
				a.notify("error", tr("Could not read the commit message"), safeError(err))
				return true
			}
			a.copyToClipboard("commit as Markdown", commitMarkdown(commit, message.Description, files))
			return true
		})
	}()
}

// commitMarkdown is a commit as a document to paste into a note, an issue or a
// chat: its subject, what Git records of it, its message and the files it
// changed. The diff is left out.
func commitMarkdown(commit repository.Commit, description string, files []repository.CommitFile) string {
	person := func(name, email string) string {
		switch {
		case name == "":
			return email
		case email == "":
			return name
		}
		return name + " <" + email + ">"
	}
	var b strings.Builder
	b.WriteString("# " + commit.Subject + "\n\n")
	fact := func(label, value string) {
		if value != "" {
			b.WriteString("- **" + label + ":** " + value + "\n")
		}
	}
	fact("Commit", "`"+commit.Hash+"`")
	fact("Change ID", commit.ChangeID())
	parents := make([]string, len(commit.Parents))
	for i, parent := range commit.Parents {
		parents[i] = "`" + parent + "`"
	}
	fact("Parents", strings.Join(parents, ", "))
	fact("Author", person(commit.AuthorName, commit.AuthorEmail))
	others := commitCoAuthors(description)
	names := make([]string, len(others))
	for i, other := range others {
		names[i] = person(other.Name, other.Email)
	}
	fact("Co-authors", strings.Join(names, ", "))
	if commit.UnixTimestamp > 0 {
		fact("Date", time.Unix(commit.UnixTimestamp, 0).Format("2006-01-02 15:04 -07:00"))
	}
	fact("Tags", strings.Join(commit.Tags(), ", "))
	var refs []string
	for _, ref := range commit.Refs() {
		if ref.Kind == repository.CommitRefBranch || ref.Kind == repository.CommitRefRemote {
			refs = append(refs, ref.Name)
		}
	}
	fact("Branches", strings.Join(refs, ", "))
	if body := strings.TrimSpace(description); body != "" {
		b.WriteString("\n" + body + "\n")
	}
	if len(files) > 0 {
		fmt.Fprintf(&b, "\n## Changed files (%d)\n\n", len(files))
		for _, file := range files {
			path := "`" + file.Path + "`"
			if file.PreviousPath != "" && file.PreviousPath != file.Path {
				path = "`" + file.PreviousPath + "` → " + path
			}
			b.WriteString("- " + file.Status + " " + path)
			if !file.LinesSkipped {
				fmt.Fprintf(&b, " (+%d −%d)", file.LinesAdded, file.LinesDeleted)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}
