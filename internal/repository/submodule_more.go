package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

// submoduleParentDir is the directory .gitmodules of config's superproject
// sits in: the worktree root, or the parent submodule's directory when the
// submodule is nested.
func (s *gitSession) submoduleParentDir(config *models.SubmoduleConfig) string {
	dir := s.git.RepoPaths.WorktreePath()
	if config.ParentModule != nil {
		dir = s.joinPath(dir, config.ParentModule.FullPath())
	}
	return dir
}

// SetSubmoduleURL writes url as the address of the submodule at path in
// .gitmodules and copies it into the submodule's own configuration, so the
// next fetch there uses it. The change is left uncommitted.
func (s *gitSession) SetSubmoduleURL(ctx context.Context, path string, url string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, url = strings.TrimSpace(path), strings.TrimSpace(url)
	if path == "" || url == "" {
		return fmt.Errorf("set submodule URL: the submodule and its URL are required")
	}
	if strings.HasPrefix(url, "-") || strings.ContainsAny(url, "\n\r") {
		return fmt.Errorf("set submodule URL: %q is not a repository address", url)
	}
	if urlContainsCredentials(url) {
		return fmt.Errorf("set submodule URL: %w", ErrCredentialsInURL)
	}
	configs, err := s.submoduleConfigs(nil)
	if err != nil {
		return fmt.Errorf("set submodule URL: %w", err)
	}
	for _, config := range configs {
		if config.FullPath() != path {
			continue
		}
		dir := s.submoduleParentDir(config)
		for _, args := range [][]string{
			{"config", "--file", ".gitmodules", "submodule." + config.Name + ".url", url},
			{"submodule", "sync", "--", config.Path},
		} {
			argv := append([]string{"git", "-C", dir}, args...)
			if output, err := s.cmd.New(argv).RunWithOutput(); err != nil {
				return fmt.Errorf("set submodule URL: %w%s", err, commandOutputSummary(output))
			}
		}
		return nil
	}
	return fmt.Errorf("set submodule URL: path %s is no longer configured", path)
}

// DeinitSubmodules empties the checkouts of the submodules at paths (every one
// when paths is empty) and drops their entries from the repository's own
// configuration, the way git submodule deinit --force does. .gitmodules and the
// recorded commits stay, so Initialize / update brings them back. Changes
// inside a submodule that were not committed are lost.
func (s *gitSession) DeinitSubmodules(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	args := []string{"git", "submodule", "deinit", "--force"}
	if paths = trimmedPaths(paths); len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	} else {
		args = append(args, "--all")
	}
	if output, err := s.cmd.New(args).RunWithOutput(); err != nil {
		return fmt.Errorf("deinitialize submodules: %w%s", err, commandOutputSummary(output))
	}
	return nil
}
