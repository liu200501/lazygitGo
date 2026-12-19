package repository

import (
	"context"
	"sort"
	"strings"
)

// UnpushedForeignAuthors lists the author email addresses of the commits a push
// would publish that differ from the user.email in the Git configuration, so a
// push can say whose address it is about to make public. A branch with no
// upstream, or no configured email, has nothing to compare and gives none.
func (s *gitSession) UnpushedForeignAuthors(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mine, err := s.gitText("config", "user.email")
	if err != nil || strings.TrimSpace(mine) == "" {
		return nil, nil
	}
	out, err := s.gitText("log", "@{upstream}..HEAD", "--format=%ae")
	if err != nil {
		return nil, nil
	}
	seen := map[string]bool{}
	var others []string
	for _, email := range strings.Split(out, "\n") {
		email = strings.TrimSpace(email)
		if email == "" || strings.EqualFold(email, mine) || seen[strings.ToLower(email)] {
			continue
		}
		seen[strings.ToLower(email)] = true
		others = append(others, email)
	}
	sort.Strings(others)
	return others, nil
}
