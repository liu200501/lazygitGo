package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// AuthorSource is who Git would commit as here, and which configuration says so.
type AuthorSource struct {
	Name, Email string
	// Scope is Git's name for where the email is set: local, worktree, global,
	// system or command. File is that configuration file, when it is one.
	Scope, File string
	// GitDir is the repository's own folder, which folder rules go by.
	GitDir string
	// Remotes are the addresses of its remotes, origin's first.
	Remotes []string
	// Accepted is the email the user said is right here, whatever the remotes.
	Accepted string
}

// Git ignores a section it does not know. The answer is kept here so that it
// goes with the repository.
const acceptedAuthorKey = "lazygitgo.acceptedauthor"

// AuthorSource reads the author and where it comes from with one Git command.
func (s *gitSession) AuthorSource(ctx context.Context) (AuthorSource, error) {
	source := AuthorSource{GitDir: s.git.RepoPaths.WorktreeGitDirPath()}
	command, err := s.commandContext(ctx, []string{"git", "config", "--null", "--show-scope", "--show-origin", "--get-regexp",
		`^(user\.(name|email)|remote\..*\.url|lazygitgo\.acceptedauthor)$`})
	if err != nil {
		return source, err
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	if err != nil {
		if ctx.Err() != nil {
			return source, ctx.Err()
		}
		// Git exits with 1 when none of them is set. Anything else, such as a Git
		// without --show-scope, still leaves the plain name and email.
		source.Name, source.Email, err = s.UserIdentity(ctx)
		return source, err
	}
	fields := strings.Split(output, "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		key, value, _ := strings.Cut(fields[i+2], "\n")
		switch key {
		case "user.name":
			source.Name = value
		case "user.email":
			source.Email, source.Scope, source.File = value, fields[i], ""
			if file, ok := strings.CutPrefix(fields[i+1], "file:"); ok {
				source.File = file
			}
		case acceptedAuthorKey:
			source.Accepted = value
		case "remote.origin.url":
			source.Remotes = append([]string{value}, source.Remotes...)
		default:
			source.Remotes = append(source.Remotes, value)
		}
	}
	return source, nil
}

// SetRepositoryAuthor sets the author of this repository alone. An empty
// signing key leaves signing to the other configurations.
func (s *gitSession) SetRepositoryAuthor(ctx context.Context, name, email, signingKey, signingFormat string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(email) == "" || strings.ContainsAny(name+email+signingKey+signingFormat, "\x00\r\n") {
		return errors.New("a name and an email are needed")
	}
	// A key that came with an earlier choice must not sign for this one.
	if current, err := s.AuthorSource(ctx); err == nil && current.Accepted != "" {
		if err := s.ClearRepositoryAuthor(ctx); err != nil {
			return err
		}
	}
	for _, setting := range [][2]string{{"user.name", name}, {"user.email", email}, {"user.signingkey", signingKey},
		{"gpg.format", signingFormat}, {acceptedAuthorKey, email}} {
		if setting[1] == "" {
			continue
		}
		if err := s.setLocalConfig(ctx, setting[0], setting[1]); err != nil {
			return err
		}
	}
	return nil
}

// ClearRepositoryAuthor takes the repository's own author away, so that the
// user's rules decide again.
func (s *gitSession) ClearRepositoryAuthor(ctx context.Context) error {
	signing := false
	for _, key := range []string{"user.name", "user.email", "user.signingkey", "gpg.format", acceptedAuthorKey} {
		// The format goes only with the key it was for.
		if key == "gpg.format" && !signing {
			continue
		}
		has, err := s.commandContext(ctx, []string{"git", "config", "--local", "--default", "", "--get", key})
		if err != nil {
			return err
		}
		value, err := s.runWithOutputContext(ctx, has.DontLog())
		if err != nil {
			return err
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		signing = signing || key == "user.signingkey"
		command, err := s.commandContext(ctx, []string{"git", "config", "--local", "--unset-all", key})
		if err != nil {
			return err
		}
		if _, err := s.runWithOutputContext(ctx, command); err != nil {
			return fmt.Errorf("clear %s: %w", key, err)
		}
	}
	return nil
}

// AcceptAuthor remembers that this author is right here.
func (s *gitSession) AcceptAuthor(ctx context.Context, email string) error {
	return s.setLocalConfig(ctx, acceptedAuthorKey, email)
}

func (s *gitSession) setLocalConfig(ctx context.Context, key, value string) error {
	command, err := s.commandContext(ctx, []string{"git", "config", "--local", "--replace-all", key, value})
	if err != nil {
		return err
	}
	if _, err := s.runWithOutputContext(ctx, command); err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}
	return nil
}
