package repository

import (
	"fmt"
	"slices"
	"strings"
)

// inTheWayOf are the paths an action that writes the named files takes the
// place of: the files themselves, and a file where one of their folders goes.
func (s *gitSession) inTheWayOf(names []string) ([]string, error) {
	paths := slices.Clone(names)
	seen := make(map[string]bool)
	for _, name := range names {
		for at := strings.LastIndexByte(name, '/'); at > 0; at = strings.LastIndexByte(name, '/') {
			name = name[:at]
			if seen[name] {
				break
			}
			seen[name] = true
			paths = append(paths, name)
		}
	}
	files, err := s.lstatWorkspaceFiles(paths)
	if err != nil {
		return nil, err
	}
	kept := paths[:len(names):len(names)]
	for i := len(names); i < len(paths); i++ {
		if files[i].info != nil && !files[i].info.IsDir() {
			kept = append(kept, paths[i])
		}
	}
	return kept, nil
}

// lostToCheckout are the paths whose work a forced checkout of the first of
// revisions that exists throws away: every tracked file that is not as HEAD has
// it, and what is on disk where the new commit has a file Git does not track now.
func (s *gitSession) lostToCheckout(revisions ...string) ([]string, error) {
	target := ""
	for _, revision := range revisions {
		if hash, err := s.gitText("rev-parse", "--verify", "--quiet", revision+"^{commit}"); err == nil && strings.TrimSpace(hash) != "" {
			target = strings.TrimSpace(hash)
			break
		}
	}
	if target == "" {
		return nil, fmt.Errorf("%s was not found", revisions[len(revisions)-1])
	}
	list := func(args ...string) ([]string, error) {
		output, err := s.cmd.New(append([]string{"git"}, args...)).DontLog().RunWithOutput()
		if err != nil {
			return nil, fmt.Errorf("list the files at risk: %w: %s", err, strings.TrimSpace(output))
		}
		return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
	}
	lost, err := list("diff-files", "--name-only", "-z")
	if err != nil {
		return nil, err
	}
	if _, head, err := s.currentOperationIdentity(); err != nil {
		return nil, err
	} else if head != "" {
		staged, err := list("diff-index", "--cached", "--no-renames", "--name-only", "-z", head)
		if err != nil {
			return nil, err
		}
		lost = append(lost, staged...)
	}
	// Compared with the index, these are the files the new commit adds.
	arriving, err := list("diff-index", "--cached", "--no-renames", "--diff-filter=D", "--name-only", "-z", target)
	if err != nil {
		return nil, err
	}
	blocking, err := s.inTheWayOf(arriving)
	if err != nil {
		return nil, err
	}
	files, err := s.lstatWorkspaceFiles(blocking)
	if err != nil {
		return nil, err
	}
	for i, file := range files {
		if file.info != nil {
			lost = append(lost, blocking[i])
		}
	}
	slices.Sort(lost)
	return slices.Compact(lost), nil
}

// checkOutBack undoes the move of HEAD of a recorded checkout. It is an
// ordinary checkout, so Git refuses it when newer work is in the way.
func (s *gitSession) checkOutBack(record OperationRecord) error {
	if record.Kind != OperationCheckout || record.HeadBefore == "" ||
		record.Branch == record.BranchAfter && record.HeadBefore == record.HeadAfter {
		return nil
	}
	args := []string{"git", "checkout", "--detach", record.HeadBefore, "--"}
	if record.Branch != "" {
		tip, err := s.gitText("rev-parse", "--verify", "--quiet", "refs/heads/"+record.Branch)
		if err != nil || strings.TrimSpace(tip) != record.HeadBefore {
			return fmt.Errorf("branch %s moved after this operation; take the files back one by one from the Safety Journal instead", record.Branch)
		}
		args = []string{"git", "checkout", record.Branch, "--"}
	}
	if output, err := s.cmd.New(args).RunWithOutput(); err != nil {
		return fmt.Errorf("go back to the previous checkout: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}
