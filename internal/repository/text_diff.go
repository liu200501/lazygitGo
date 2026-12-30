package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// TextDiff is the patch that turns now into then, two contents of the file
// name, read with the options every other diff uses. An empty side is a file
// that is not there. The patch names the file as a patch of the repository
// would, so it can be saved and applied.
func TextDiff(ctx context.Context, name, now, then string, options DiffOptions) (Diff, error) {
	args, err := diffOptionArgs(options)
	if err != nil {
		return Diff{}, err
	}
	local := filepath.FromSlash(name)
	if !filepath.IsLocal(local) {
		return Diff{}, fmt.Errorf("%s is not a path inside the repository", name)
	}
	dir, err := os.MkdirTemp("", "lazygitgo-diff-")
	if err != nil {
		return Diff{}, err
	}
	defer os.RemoveAll(dir)
	side := func(folder, text string) (string, error) {
		if text == "" {
			return "/dev/null", nil
		}
		filename := filepath.Join(dir, folder, local)
		if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
			return "", err
		}
		return folder + "/" + name, os.WriteFile(filename, []byte(text), 0o600)
	}
	from, err := side("a", now)
	if err != nil {
		return Diff{}, err
	}
	to, err := side("b", then)
	if err != nil {
		return Diff{}, err
	}
	// The two folders stand for Git's own prefixes. Neither the line ends nor
	// the attributes the user set for every repository may change the texts.
	args = append([]string{
		"-c", "core.longpaths=true", "-c", "core.autocrlf=false", "-c", "core.safecrlf=false", "-c", "core.attributesFile=",
		"diff", "--no-index", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=", "--dst-prefix=",
	}, args...)
	output, err := GitCommand(ctx, dir, append(args, "--", from, to)...).Output()
	var exit *exec.ExitError
	// Git uses status 1 to report that the two sides differ.
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return Diff{}, fmt.Errorf("compare %s: %w", name, err)
	}
	return Diff{Patch: string(output), Kind: "Operation"}, nil
}
