package repository

import (
	"context"
	"fmt"
	"strings"
)

// UserIdentity is the name and email Git would commit with here. Either is
// empty when the configuration does not set it.
func (s *gitSession) UserIdentity(ctx context.Context) (name, email string, err error) {
	read := func(key string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		output, _, err := s.cmd.New([]string{"git", "config", "--default", "", "--get", key}).RunWithOutputs()
		if err != nil {
			return "", fmt.Errorf("read %s: %w", key, err)
		}
		return strings.TrimSpace(output), nil
	}
	if name, err = read("user.name"); err != nil {
		return "", "", err
	}
	if email, err = read("user.email"); err != nil {
		return "", "", err
	}
	return name, email, nil
}
