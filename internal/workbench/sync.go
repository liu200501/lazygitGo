package workbench

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// syncTimeout bounds one fetch and one update of the files.
const syncTimeout = 10 * time.Minute

// SyncOutcome is how a fetch or a pull of one repository ended without an
// error.
type SyncOutcome uint8

const (
	// SyncFetched means the remotes were read.
	SyncFetched SyncOutcome = iota
	// SyncUpdated means the branch moved forward to its upstream.
	SyncUpdated
	// SyncCurrent means the upstream had nothing new.
	SyncCurrent

	// The rest left the repository's branch and files alone.

	SyncNoRemote
	SyncNoUpstream
	SyncUpstreamGone
	SyncDetached
	SyncChanged
	SyncDiverged
	SyncBare
)

// Skipped says the repository was not fetched or updated, for a reason that is
// no failure.
func (o SyncOutcome) Skipped() bool { return o >= SyncNoRemote }

// SyncResult is an outcome, with how many commits an update brought.
type SyncResult struct {
	Outcome SyncOutcome
	Commits int
}

// Fetch reads every remote of the repository at dir. It never asks for a
// password: a remote that needs one is a failure.
func (g Git) Fetch(ctx context.Context, dir string) (SyncResult, error) {
	if _, err := os.Stat(dir); err != nil {
		return SyncResult{}, err
	}
	remotes, err := g.output(ctx, dir, "remote")
	if err != nil {
		return SyncResult{}, err
	}
	if len(strings.TrimSpace(string(remotes))) == 0 {
		return SyncResult{Outcome: SyncNoRemote}, nil
	}
	return SyncResult{Outcome: SyncFetched}, g.fetch(ctx, dir, "--all")
}

// Pull fetches the upstream of the branch checked out in the repository's main
// worktree and moves the branch forward to it. It never merges or rebases: a
// branch with commits of its own, or files with changes, is left as it is.
func (g Git) Pull(ctx context.Context, dir string) (SyncResult, error) {
	if _, err := os.Stat(dir); err != nil {
		return SyncResult{}, err
	}
	list, err := g.output(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return SyncResult{}, err
	}
	worktrees := ParseWorktrees(list)
	if len(worktrees) == 0 {
		return SyncResult{}, ErrNotRepository
	}
	main := worktrees[0]
	switch {
	case main.Bare:
		return SyncResult{Outcome: SyncBare}, nil
	case main.Branch == "":
		return SyncResult{Outcome: SyncDetached}, nil
	}
	dir = repository.HostPath(dir, main.Path)
	ref := "refs/heads/" + main.Branch
	before, err := g.upstream(ctx, dir, ref)
	if err != nil {
		return SyncResult{}, err
	}
	if before.ref == "" {
		return SyncResult{Outcome: SyncNoUpstream}, nil
	}
	if status, err := g.ReadStatus(ctx, dir); err != nil {
		return SyncResult{}, err
	} else if status.Changed > 0 {
		return SyncResult{Outcome: SyncChanged}, nil
	}
	// A branch can follow another one of the same repository.
	if before.remote != "." {
		if err := g.fetch(ctx, dir, "--", before.remote); err != nil {
			return SyncResult{}, err
		}
	}
	now, err := g.upstream(ctx, dir, ref)
	if err != nil {
		return SyncResult{}, err
	}
	switch {
	case now.gone:
		return SyncResult{Outcome: SyncUpstreamGone}, nil
	case now.behind == 0:
		return SyncResult{Outcome: SyncCurrent}, nil
	case now.ahead > 0:
		return SyncResult{Outcome: SyncDiverged}, nil
	}
	if err := ctx.Err(); err != nil {
		return SyncResult{}, err
	}
	// The fetch may have taken minutes: another branch can be checked out now.
	head, err := g.output(ctx, dir, "symbolic-ref", "--quiet", "HEAD")
	if err != nil || strings.TrimSpace(string(head)) != ref {
		return SyncResult{Outcome: SyncDetached}, nil
	}
	// Once Git writes files it is left to finish: a stop would leave half of
	// them. It refuses by itself to overwrite changes made meanwhile.
	g.Timeout = syncTimeout
	if _, err := g.output(context.WithoutCancel(ctx), dir, "merge", "--quiet", "--ff-only", now.ref); err != nil {
		return SyncResult{}, err
	}
	return SyncResult{Outcome: SyncUpdated, Commits: int(now.behind)}, nil
}

type upstreamState struct {
	ref, remote   string
	gone          bool
	ahead, behind int32
}

func (g Git) upstream(ctx context.Context, dir, ref string) (upstreamState, error) {
	data, err := g.output(ctx, dir, "for-each-ref", "--format=%(upstream)%00%(upstream:remotename)%00%(upstream:track)", ref)
	if err != nil {
		return upstreamState{}, err
	}
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Split(line, "\x00")
	if len(fields) != 3 || fields[0] == "" || fields[1] == "" {
		return upstreamState{}, nil
	}
	state := upstreamState{ref: fields[0], remote: fields[1], gone: strings.Contains(fields[2], "gone")}
	state.ahead, state.behind = parseTrack([]byte(fields[2]))
	return state, nil
}

func (g Git) fetch(ctx context.Context, dir string, what ...string) (err error) {
	args := append([]string{"fetch", "--quiet", "--no-write-fetch-head"}, what...)
	defer func() { g.begin(dir, args)(err) }()
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	// Several repositories are fetched at once with nobody at each of them, so
	// no helper may open a window or wait for an answer.
	quiet := []string{"-c", "credential.interactive=never", "-c", "core.askPass="}
	if os.Getenv("GIT_SSH") == "" && os.Getenv("GIT_SSH_COMMAND") == "" {
		if own, err := g.output(ctx, dir, "config", "--get", "core.sshCommand"); err != nil || len(strings.TrimSpace(string(own))) == 0 {
			quiet = append(quiet, "-c", "core.sshCommand=ssh -o BatchMode=yes")
		}
	}
	cmd := g.command(ctx, dir, append(quiet, args...)...)
	if cmd.Dir == "" {
		cmd.Dir = dir
	}
	cmd.Env = append(cmd.Env, "GIT_ASKPASS=", "SSH_ASKPASS=", "SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never")
	err = repository.RunNetworkGit(ctx, cmd)
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("git fetch took longer than " + strconv.Itoa(int(syncTimeout.Minutes())) + " minutes")
	}
	return err
}
