package repository

import (
	"fmt"
	"strings"
)

// clearUnmadePick readies a rebase over SSH to pick a commit again that Git
// could not write, for example because its signature was refused. Git
// before 2.56 puts such a commit back into its plan but leaves the changes
// staged, and then refuses to go on. Newer versions would write whatever is
// staged by then as that commit. Lazygit deals with it by itself only on this
// computer's files.
//
// The staged changes are taken away only when they are exactly what picking the
// commit gives, so picking it again brings all of them back. Anything else is
// refused, also by a Git too old to work that out. A reword, whose new message
// would be lost, is left for remoteOperationPrecheck.
func (s *gitSession) clearUnmadePick() error {
	unmade, err := s.unmadeHistoryCommit()
	if err != nil {
		return err
	}
	if unmade == nil {
		return nil
	}
	headTree, err := s.gitText("rev-parse", "--verify", unmade.HeadSHA+"^{tree}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(headTree) == unmade.TreeSHA {
		return nil
	}
	picked, _, err := s.cmd.New([]string{"git", "merge-tree", "--write-tree", "--merge-base=" + unmade.CommitSHA + "^", unmade.HeadSHA, unmade.CommitSHA}).DontLog().RunWithOutputs()
	if err != nil || strings.TrimSpace(picked) != unmade.TreeSHA {
		return fmt.Errorf("%w: the staged files are not what commit %s, which could not be written, gives; unstage your own changes or abort", ErrOperationChanged, unmade.CommitSHA)
	}
	if err := s.cmd.New([]string{"git", "diff", "--quiet"}).DontLog().Run(); err != nil {
		return fmt.Errorf("%w: files changed after commit %s could not be written; put your own changes aside or abort", ErrOperationChanged, unmade.CommitSHA)
	}
	return s.repickUnmadeCommit(unmade)
}
