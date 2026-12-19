package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"strconv"
	"strings"
)

// JJPushPreview binds an accepted dry run to a single named bookmark,
// remote, destination URL and operation. It never contains raw credentials.
type JJPushPreview struct {
	Summary                string
	Added, Removed         []JJPushCommit
	MoreAdded, MoreRemoved bool
	bookmark, remote       string
	view                   jjView
	destination            [32]byte
}

type JJPushCommit struct {
	Hash, Subject string
}

type JJPushSession interface {
	PreviewJJPush(context.Context, string, string) (JJPushPreview, error)
	PushJJBookmark(context.Context, JJPushPreview) error
}

func (p JJPushPreview) args() []string {
	return []string{"--ignore-working-copy", "git", "push", "--remote", "exact:" + jjQuote(p.remote), "--bookmark", "exact:" + jjQuote(p.bookmark)}
}

func (s *gitSession) jjPushDestination(ctx context.Context, remote string) (string, error) {
	command, err := s.commandContext(ctx, []string{"git", "remote", "get-url", "--push", "--all", "--", remote})
	if err != nil {
		return "", err
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	url := strings.TrimSpace(output)
	if err != nil {
		return "", safeNetworkError(err, false)
	}
	if url == "" || strings.ContainsAny(url, "\r\n") {
		return "", errors.New("choose a remote with one push URL")
	}
	return url, nil
}

func (s *gitSession) PreviewJJPush(ctx context.Context, remote, bookmark string) (JJPushPreview, error) {
	var empty JJPushPreview
	if !s.jj.enabled() {
		return empty, errJJOnly
	}
	view, ok := ctx.Value(repositoryViewKey{}).(jjView)
	if !ok || view.operation == "" {
		return empty, ErrJJOperationChanged
	}
	if !jjValidName(bookmark) || !jjValidName(remote) || remote == "git" {
		return empty, errors.New("choose a remote and bookmark")
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if err := s.checkJJOperation(ctx, view); err != nil {
		return empty, err
	}
	url, err := s.jjPushDestination(ctx, remote)
	if err != nil {
		return empty, err
	}
	// A missing local bookmark can mean a remote deletion. This action only
	// publishes an existing, unambiguous local target.
	entries, err := s.jjLog(ctx, "bookmarks(exact:"+jjQuote(bookmark)+")", 2)
	if err != nil {
		return empty, err
	}
	if len(entries) != 1 {
		return empty, errors.New("choose a bookmark with one target")
	}
	p := JJPushPreview{bookmark: bookmark, remote: remote, view: view, destination: sha256.Sum256([]byte(url))}
	stdout, stderr, err := s.jjOutputs(ctx, append(p.args(), "--dry-run")...)
	if err != nil {
		return empty, safeNetworkError(err, false)
	}
	target := entries[0].commit()
	if err := s.jjPushRange(ctx, &p, target.Hash); err != nil {
		return empty, err
	}
	label := target.ShortHash
	if target.WorkingCopy {
		label = "@ " + label
	}
	p.Summary = RedactSecrets(url + "\n" + label + " " + target.Subject + "\n\n" + strings.TrimSpace(stdout+"\n"+stderr))
	return p, nil
}

// Compare with the same bookmark on this remote. For a first publication,
// exclude everything reachable from other bookmarks known on that remote.
// The reverse range shows which commits the bookmark would stop reaching.
func (s *gitSession) jjPushRange(ctx context.Context, p *JJPushPreview, target string) error {
	remote := "remote=exact:" + jjQuote(p.remote)
	old := "remote_bookmarks(exact:" + jjQuote(p.bookmark) + ", " + remote + ")"
	base := "coalesce(" + old + ", remote_bookmarks(" + remote + "), root())"
	id := jjIDRevset(target)
	var err error
	p.Added, p.MoreAdded, err = s.jjPushCommits(ctx, base+".."+id)
	if err != nil {
		return err
	}
	p.Removed, p.MoreRemoved, err = s.jjPushCommits(ctx, id+".."+old)
	return err
}

const jjPushPreviewLimit = 100

func (s *gitSession) jjPushCommits(ctx context.Context, revset string) ([]JJPushCommit, bool, error) {
	const template = `"{\"hash\":" ++ json(commit_id) ++ ",\"subject\":" ++ json(description.first_line()) ++ "}\n"`
	output, err := s.jjRead(ctx, "log", "--no-graph", "-r", revset, "-n", strconv.Itoa(jjPushPreviewLimit+1), "-T", template)
	if err != nil {
		return nil, false, err
	}
	rows, err := parseJSONLines[JJPushCommit](output)
	if err != nil {
		return nil, false, err
	}
	more := len(rows) > jjPushPreviewLimit
	rows = rows[:min(len(rows), jjPushPreviewLimit)]
	for i := range rows {
		rows[i].Subject = RedactSecrets(rows[i].Subject)
	}
	return rows, more, nil
}

func (s *gitSession) PushJJBookmark(ctx context.Context, p JJPushPreview) error {
	if !s.jj.enabled() {
		return errJJOnly
	}
	if p.view.operation == "" || p.bookmark == "" || p.remote == "" {
		return ErrJJOperationChanged
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if err := s.checkJJOperation(ctx, p.view); err != nil {
		return err
	}
	url, err := s.jjPushDestination(ctx, p.remote)
	if err != nil {
		return err
	}
	if sha256.Sum256([]byte(url)) != p.destination {
		return ErrJJOperationChanged
	}
	_, err = s.jjOutput(ctx, p.args()...)
	return safeNetworkError(err, false)
}
