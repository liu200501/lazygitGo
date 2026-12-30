package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"strconv"
	"strings"
)

// JJPushPreview binds an accepted dry run to a single named bookmark, or to a
// change without one, and to the remote, destination URL and operation. It
// never contains raw credentials.
type JJPushPreview struct {
	Summary                string
	Added, Removed         []JJPushCommit
	MoreAdded, MoreRemoved bool
	// Deletes says the push takes the bookmark off the remote. Removed are
	// then the commits no other bookmark of that remote holds.
	Deletes          bool
	bookmark, remote string
	change           string // full commit ID, when jj names the bookmark itself
	many             jjPushMany
	view             jjView
	destination      [32]byte
}

type JJPushCommit struct {
	Hash, Subject string
}

// Many reports a push of several bookmarks at once.
func (p JJPushPreview) Many() bool { return p.many != 0 }

type JJPushSession interface {
	PreviewJJPush(context.Context, string, string) (JJPushPreview, error)
	// PreviewJJPushDeletion reads what deleting a bookmark on the remote does,
	// once it was deleted here.
	PreviewJJPushDeletion(ctx context.Context, remote, bookmark string) (JJPushPreview, error)
	// PreviewJJPushChange reads what publishing a change without a bookmark
	// does. jj makes one, named after the change.
	PreviewJJPushChange(ctx context.Context, remote, commit string) (JJPushPreview, error)
	// PreviewJJPushBookmarks reads what publishing every local bookmark does, or
	// only those the remote already has.
	PreviewJJPushBookmarks(ctx context.Context, remote string, all bool) (JJPushPreview, error)
	// PushJJBookmark runs any of the previews above.
	PushJJBookmark(context.Context, JJPushPreview) error
}

func (p JJPushPreview) args() []string {
	args := []string{"--ignore-working-copy", "git", "push", "--remote", "exact:" + jjQuote(p.remote)}
	if p.change != "" {
		return append(args, "--change", "visible() & "+jjIDRevset(p.change))
	}
	switch p.many {
	case jjPushAll:
		return append(args, "--bookmark", "glob:\"*\"")
	case jjPushTracked:
		return append(args, "--tracked")
	}
	// The same form deletes the remote bookmark when the local one is gone.
	return append(args, "--bookmark", "exact:"+jjQuote(p.bookmark))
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
	if !jjValidName(bookmark) {
		return JJPushPreview{}, errors.New("choose a remote and bookmark")
	}
	return s.previewJJPush(ctx, JJPushPreview{remote: remote, bookmark: bookmark}, func(p *JJPushPreview) (string, error) {
		// A missing local bookmark can mean a remote deletion. This action only
		// publishes an existing, unambiguous local target.
		target, err := s.jjPushTarget(ctx, "bookmarks(exact:"+jjQuote(bookmark)+")", "choose a bookmark with one target")
		if err != nil {
			return "", err
		}
		return jjPushLabel(target), s.jjPushRange(ctx, p, target.Hash)
	})
}

func (s *gitSession) PreviewJJPushChange(ctx context.Context, remote, commit string) (JJPushPreview, error) {
	if !validHistoryPatchSHA(commit) {
		return JJPushPreview{}, errors.New("invalid jj target")
	}
	return s.previewJJPush(ctx, JJPushPreview{remote: remote, change: commit}, func(p *JJPushPreview) (string, error) {
		target, err := s.jjPushTarget(ctx, "visible() & "+jjIDRevset(commit), "invalid jj target")
		if err != nil {
			return "", err
		}
		return jjPushLabel(target), s.jjPushRange(ctx, p, target.Hash)
	})
}

func (s *gitSession) PreviewJJPushDeletion(ctx context.Context, remote, bookmark string) (JJPushPreview, error) {
	if !jjValidName(bookmark) {
		return JJPushPreview{}, errors.New("choose a remote and bookmark")
	}
	return s.previewJJPush(ctx, JJPushPreview{remote: remote, bookmark: bookmark, Deletes: true}, func(p *JJPushPreview) (string, error) {
		// With a local bookmark of this name the same command would publish it.
		_, remotes, err := s.jjBookmarks(ctx, nil)
		if err != nil {
			return "", err
		}
		target := ""
		for _, r := range remotes {
			for _, b := range r.Branches {
				if r.Name == remote && b.Name == bookmark && b.JJBookmark.PendingDeletion {
					target = b.JJBookmark.Target
				}
			}
		}
		if target == "" {
			return "", errors.New("choose a remote bookmark that is waiting to be deleted")
		}
		name, on := "exact:"+jjQuote(bookmark), "remote=exact:"+jjQuote(remote)
		p.Removed, p.MoreRemoved, err = s.jjPushCommits(ctx,
			"remote_bookmarks(~"+name+", "+on+").."+jjIDRevset(target))
		return "− " + bookmark + "@" + remote + " " + target[:min(len(target), 12)], err
	})
}

func jjPushLabel(target Commit) string {
	label := target.ShortHash
	if target.WorkingCopy {
		label = "@ " + label
	}
	return label + " " + target.Subject
}

// jjPushTarget reads the one commit a push publishes.
func (s *gitSession) jjPushTarget(ctx context.Context, revset, problem string) (Commit, error) {
	entries, err := s.jjLog(ctx, revset, 2)
	if err != nil {
		return Commit{}, err
	}
	if len(entries) != 1 {
		return Commit{}, errors.New(problem)
	}
	return entries[0].commit(), nil
}

// previewJJPush does the dry run of p. read fills in the commits p adds and
// drops, and names what is pushed.
func (s *gitSession) previewJJPush(ctx context.Context, p JJPushPreview, read func(*JJPushPreview) (string, error)) (JJPushPreview, error) {
	var empty JJPushPreview
	if !s.jj.enabled() {
		return empty, errJJOnly
	}
	view, ok := ctx.Value(repositoryViewKey{}).(jjView)
	if !ok || view.operation == "" {
		return empty, ErrJJOperationChanged
	}
	if !jjValidName(p.remote) || p.remote == "git" {
		return empty, errors.New("choose a remote and bookmark")
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if err := s.checkJJOperation(ctx, view); err != nil {
		return empty, err
	}
	url, err := s.jjPushDestination(ctx, p.remote)
	if err != nil {
		return empty, err
	}
	p.view, p.destination = view, sha256.Sum256([]byte(url))
	label, err := read(&p)
	if err != nil {
		return empty, err
	}
	stdout, stderr, err := s.jjOutputs(ctx, append(p.args(), "--dry-run")...)
	if err != nil {
		return empty, safeNetworkError(err, false)
	}
	p.Summary = RedactSecrets(url + "\n" + label + "\n\n" + strings.TrimSpace(stdout+"\n"+stderr))
	return p, nil
}

// Compare with the same bookmark on this remote. For a first publication,
// exclude everything reachable from other bookmarks known on that remote.
// The reverse range shows which commits the bookmark would stop reaching.
func (s *gitSession) jjPushRange(ctx context.Context, p *JJPushPreview, target string) error {
	remote := "remote=exact:" + jjQuote(p.remote)
	if p.change != "" {
		var err error
		p.Added, p.MoreAdded, err = s.jjPushCommits(ctx, "coalesce(remote_bookmarks("+remote+"), root()).."+jjIDRevset(target))
		return err
	}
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
	if p.view.operation == "" || p.bookmark == "" && p.change == "" && p.many == 0 || p.remote == "" {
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
