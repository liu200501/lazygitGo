package repository

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

func (s *gitSession) AddSubmodule(ctx context.Context, name string, path string, url string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	path = strings.TrimSpace(path)
	url = strings.TrimSpace(url)
	if name == "" || path == "" || url == "" {
		return fmt.Errorf("submodule name, path, and URL are required")
	}
	if urlContainsCredentials(url) {
		return fmt.Errorf("add submodule: %w", ErrCredentialsInURL)
	}
	if err := s.git.Submodule.Add(name, path, url); err != nil {
		return fmt.Errorf("add submodule: %w", err)
	}
	return nil
}

func (s *gitSession) UpdateSubmodule(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.git.Submodule.Update(path); err != nil {
		return fmt.Errorf("update submodule: %w", err)
	}
	return nil
}

// UpdateSubmodules updates many submodules in one git call. Empty paths
// updates every submodule. A remote update checks out the remote-tracking
// tip of each submodule's default branch instead of the recorded sha.
func (s *gitSession) UpdateSubmodules(ctx context.Context, paths []string, recursive bool, remote bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	args := []string{"git", "submodule", "update", "--init"}
	if recursive {
		args = append(args, "--recursive")
	}
	if remote {
		args = append(args, "--remote")
	}
	paths = trimmedPaths(paths)
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	if out, err := s.cmd.New(args).PromptOnCredentialRequest(nil).RunWithOutput(); err != nil {
		return fmt.Errorf("update submodules: %w%s", err, commandOutputSummary(out))
	}
	return nil
}

// SyncSubmodules re-reads .gitmodules and rewrites the submodule URLs recorded
// in each submodule's config, picking up URL changes.
func (s *gitSession) SyncSubmodules(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	args := []string{"git", "submodule", "sync", "--recursive"}
	paths = trimmedPaths(paths)
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	if out, err := s.cmd.New(args).RunWithOutput(); err != nil {
		return fmt.Errorf("sync submodules: %w%s", err, commandOutputSummary(out))
	}
	return nil
}

func trimmedPaths(paths []string) []string {
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if trimmed := strings.TrimSpace(path); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func (s *gitSession) DeleteSubmodule(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	configs, err := s.submoduleConfigs(nil)
	if err != nil {
		return fmt.Errorf("load submodule: %w", err)
	}
	for _, config := range configs {
		if config.FullPath() == path {
			if err := s.deleteSubmodule(config); err != nil {
				return fmt.Errorf("delete submodule: %w", err)
			}
			return nil
		}
	}
	return fmt.Errorf("delete submodule: path %s is no longer configured", path)
}

// ignoreRule is the repository-rooted, escaped form Git expects in ignore
// files. In particular a leading # or ! must not become a comment or negation.
func ignoreRule(path string) string {
	var rule strings.Builder
	rule.Grow(len(path) + 4)
	rule.WriteByte('/')
	for i := 0; i < len(path); i++ {
		char := path[i]
		if (i == 0 && (char == '#' || char == '!')) || strings.ContainsRune("[]*", rune(char)) {
			rule.WriteByte('\\')
		}
		rule.WriteByte(char)
	}
	return rule.String()
}

// appendIgnoreRule writes beside the repository, never relative to lazygitGo's
// process working directory. Lazygit's high-level Ignore helper uses the
// latter, which is correct in its terminal process but not in this desktop one.
func (s *gitSession) appendIgnoreRule(filename, filePath string) error {
	content, err := s.fileService().ReadFile(filename)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	file, err := s.fileService().OpenAppend(filename, 0o600)
	if err != nil {
		return err
	}
	text := ignoreRule(filePath) + "\n"
	if len(content) > 0 && content[len(content)-1] != '\n' {
		text = "\n" + text
	}
	_, writeErr := io.WriteString(file, text)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func (s *gitSession) IgnoreFile(ctx context.Context, file File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if file.Tracked || file.Staged {
		return fmt.Errorf("ignore untracked, unstaged file: %s is tracked or staged", file.Path)
	}
	filename := s.joinPath(s.git.RepoPaths.WorktreePath(), ".gitignore")
	return s.mutateFile(ctx, OperationIgnore, "Ignore "+file.Path, filename, func() error {
		if err := s.appendIgnoreRule(filename, file.Path); err != nil {
			return fmt.Errorf("ignore file: %w", err)
		}
		return nil
	})
}

func (s *gitSession) ExcludeFile(ctx context.Context, file File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if file.Tracked || file.Staged {
		return fmt.Errorf("exclude untracked, unstaged file: %s is tracked or staged", file.Path)
	}
	infoDir := s.joinPath(s.git.RepoPaths.RepoGitDirPath(), "info")
	if err := s.fileService().MkdirAll(infoDir, 0o755); err != nil {
		return fmt.Errorf("exclude file: %w", err)
	}
	exclude := s.joinPath(infoDir, "exclude")
	return s.mutateFile(ctx, OperationExclude, "Exclude "+file.Path, exclude, func() error {
		if err := s.appendIgnoreRule(exclude, file.Path); err != nil {
			return fmt.Errorf("exclude file: %w", err)
		}
		return nil
	})
}
