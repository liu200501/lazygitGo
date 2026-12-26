package repository

import (
	"fmt"
	"strings"
)

// clearUnmadePick readies a rebase over SSH to pick a commit again that Git
// could not write, for example because its signature was refused. Git puts such
// a commit back into its plan but leaves the changes staged, and then refuses
// to go on. Lazygit deals with it by itself only on this computer's files.
//
// The staged changes are taken away only when they are exactly what picking the
// commit gives, so picking it again brings all of them back. Anything else,
// also a Git too old to work that out, is left for remoteOperationPrecheck to
// refuse. So is a reword, whose new message would be lost.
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
		return nil
	}
	if err := s.cmd.New([]string{"git", "diff", "--quiet"}).DontLog().Run(); err != nil {
		return fmt.Errorf("%w: files changed after commit %s could not be written; put your own changes aside or abort", ErrOperationChanged, unmade.CommitSHA)
	}
	if output, err := s.cmd.New([]string{"git", "reset", "--hard", unmade.HeadSHA}).RunWithOutput(); err != nil {
		return fmt.Errorf("prepare commit %s to be picked again: %w: %s", unmade.CommitSHA, err, strings.TrimSpace(output))
	}
	return nil
}
