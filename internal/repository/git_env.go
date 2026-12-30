package repository

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GitDownloadURL is the official place to get Git.
const GitDownloadURL = "https://git-scm.com/downloads"

// MinimumGitVersion is the oldest Git the repository features are written for.
// Older versions still open, but some commands may fail, so the window asks
// the user to upgrade instead of refusing to start.
var MinimumGitVersion = GitVersionInfo{Major: 2, Minor: 32}

// ErrGitNotInstalled marks a computer where no git executable can be found.
var ErrGitNotInstalled = errors.New("Git is not installed")

// GitVersionInfo is a parsed "git version" line.
type GitVersionInfo struct {
	Major, Minor, Patch int
}

func (v GitVersionInfo) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Less reports whether v is an older release than other.
func (v GitVersionInfo) Less(other GitVersionInfo) bool {
	if v.Major != other.Major {
		return v.Major < other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor < other.Minor
	}
	return v.Patch < other.Patch
}

// GitInfo says what the window can rely on from the Git on this computer.
type GitInfo struct {
	// Installed is false when no git executable could be run at all.
	Installed bool
	// VersionKnown is false when git ran but its version could not be read.
	VersionKnown bool
	Version      GitVersionInfo
	// Path is the executable that was run.
	Path string
	// Problem is what Git said when it is there and does not run.
	Problem string
	// TooOld is true when the version is known and below MinimumGitVersion.
	TooOld bool
}

var gitVersionPattern = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// ParseGitVersion reads text such as "git version 2.39.0" or
// "git version 2.37.1 (Apple Git-137.1)". Any other text is reported as
// unparsable rather than guessed at.
func ParseGitVersion(text string) (GitVersionInfo, bool) {
	match := gitVersionPattern.FindStringSubmatch(text)
	if match == nil {
		return GitVersionInfo{}, false
	}
	var version GitVersionInfo
	var err error
	if version.Major, err = strconv.Atoi(match[1]); err != nil {
		return GitVersionInfo{}, false
	}
	if version.Minor, err = strconv.Atoi(match[2]); err != nil {
		return GitVersionInfo{}, false
	}
	if match[3] != "" {
		if version.Patch, err = strconv.Atoi(match[3]); err != nil {
			return GitVersionInfo{}, false
		}
	}
	return version, true
}

// GitInfoFromVersionOutput classifies the output of git --version.
func GitInfoFromVersionOutput(output string) GitInfo {
	version, ok := ParseGitVersion(strings.TrimSpace(output))
	if !ok {
		return GitInfo{Installed: true}
	}
	return GitInfo{
		Installed:    true,
		VersionKnown: true,
		Version:      version,
		TooOld:       version.Less(MinimumGitVersion),
	}
}

// DetectGit finds out whether Git can be run and how new it is. It never
// fails: a missing, broken or hanging git is a result, not an error, so the
// window can explain it instead of crashing.
func DetectGit(ctx context.Context) GitInfo {
	path, err := exec.LookPath("git")
	if err != nil || path == "" || isGitStub(path) {
		return GitInfo{}
	}
	return readGit(ctx, path)
}

func readGit(ctx context.Context, path string) GitInfo {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	configureBackgroundCommand(cmd)
	out, err := cmd.Output()
	if err != nil {
		// A file named git that cannot run is as good as no Git.
		problem := err.Error()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			// Xcode's asks for its license here.
			if said := strings.TrimSpace(string(exit.Stderr)); said != "" {
				problem = said
			}
		}
		if ctx.Err() != nil {
			problem = ctx.Err().Error()
		}
		return GitInfo{Path: path, Problem: problem}
	}
	info := GitInfoFromVersionOutput(string(out))
	info.Path = path
	return info
}
