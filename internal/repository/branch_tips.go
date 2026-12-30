package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// BranchTip is the commit a branch points at, as much of it as filtering the
// branch list needs.
type BranchTip struct {
	Hash   string
	Author string
	Email  string
	// CoAuthors are the tip's Co-authored-by identities, as written.
	CoAuthors []string
	Subject   string
	// Unix is when the tip was committed.
	Unix int64
}

// BranchTipsSession is an optional extension of Session: the tip of every
// local and remote-tracking branch.
type BranchTipsSession interface {
	// BranchTips reads the tips of all branches in one command, keyed by the
	// name the lists use: main for a local branch, origin/main for a remote one.
	BranchTips(context.Context) (map[string]BranchTip, error)
}

// The Co-authored-by trailers sit before the subject, which may hold anything:
// for-each-ref joins them with the byte it is given, not an escape.
const branchTipFormat = "--format=%(refname)%1f%(objectname)%1f%(authorname)%1f%(authoremail)%1f%(committerdate:unix)%1f" +
	"%(trailers:key=Co-authored-by,valueonly=true,unfold=true,separator=\x1e)%1f%(subject)"

// BranchTips reads every branch's tip with one for-each-ref, which stays quick
// with thousands of remote branches.
func (s *gitSession) BranchTips(ctx context.Context) (map[string]BranchTip, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	output, err := s.cmd.New([]string{"git", "for-each-ref", branchTipFormat, "refs/heads", "refs/remotes"}).RunWithOutput()
	if err != nil {
		return nil, fmt.Errorf("read branch tips: %w: %s", err, strings.TrimSpace(output))
	}
	return parseBranchTips(output), nil
}

func parseBranchTips(output string) map[string]BranchTip {
	tips := make(map[string]BranchTip)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(line, "\x1f", 7)
		if len(fields) < 7 {
			continue
		}
		var name string
		switch ref := fields[0]; {
		case strings.HasPrefix(ref, "refs/heads/"):
			name = strings.TrimPrefix(ref, "refs/heads/")
		case strings.HasPrefix(ref, "refs/remotes/"):
			name = strings.TrimPrefix(ref, "refs/remotes/")
			// A remote's HEAD is a pointer to one of its branches.
			if strings.HasSuffix(name, "/HEAD") {
				continue
			}
		default:
			continue
		}
		unix, _ := strconv.ParseInt(strings.TrimSpace(fields[4]), 10, 64)
		var coAuthors []string
		for _, person := range strings.Split(fields[5], "\x1e") {
			if person = strings.TrimSpace(person); person != "" {
				coAuthors = append(coAuthors, person)
			}
		}
		tips[name] = BranchTip{
			Hash: fields[1], Author: fields[2], Email: strings.Trim(fields[3], "<>"), Unix: unix,
			CoAuthors: coAuthors, Subject: fields[6],
		}
	}
	return tips
}
