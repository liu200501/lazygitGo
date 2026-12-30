package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// GitHookNames are the Git hooks lazygitGo's own hooks can stand behind: a
// push is checked by pre-push, and a commit by commit-msg, the one Git hook
// that sees both the message and the staged changes.
var GitHookNames = []string{"pre-push", "commit-msg"}

// gitHookMarker is the line that tells a hook file lazygitGo wrote from one
// somebody else did. Only files that carry it are ever replaced or removed.
const gitHookMarker = "lazygitGo-managed-hook"

// GitHookJudgedEnv is set on the commits and pushes lazygitGo runs itself. They
// were judged by the app's own hooks, with a dialog to answer, so the Git hooks
// stand aside rather than judge the same thing twice with no one to ask.
const GitHookJudgedEnv = "LAZYGITGO_APP_JUDGED"

// GitHookProbeEnv makes the app answer a hook file's call at once with
// GitHookProbeReply, without judging anything. It is how an install checks that
// Git's file really reaches the app.
const (
	GitHookProbeEnv   = "LAZYGITGO_HOOK_PROBE"
	GitHookProbeReply = "lazygitGo-hook-ready"
)

// GitHookIDsEnv carries the ids of the hooks a Git hook file is for.
const GitHookIDsEnv = "LAZYGITGO_HOOK_IDS"

// GitHookState says whose a hook file in the repository is.
type GitHookState string

const (
	// GitHookMissing: there is no such file.
	GitHookMissing GitHookState = "missing"
	// GitHookOurs: lazygitGo wrote it and it points at the app now running.
	GitHookOurs GitHookState = "ours"
	// GitHookStale: lazygitGo wrote it, but it points somewhere else, as when
	// the app was moved or updated into another folder.
	GitHookStale GitHookState = "stale"
	// GitHookForeign: someone else's file, which is never touched.
	GitHookForeign GitHookState = "foreign"
)

// GitHookFile is one hook file of the repository.
type GitHookFile struct {
	Name  string
	Path  string
	State GitHookState
	// Hooks are the ids of lazygitGo's hooks the file runs, when it is ours.
	Hooks []string
}

// GitHookPlan says which of lazygitGo's hooks each Git hook file runs: the
// file's name, then hook ids. A file with none is not there.
type GitHookPlan map[string][]string

// GitHooksStatus is where the repository's Git hooks stand.
type GitHooksStatus struct {
	// Dir is the folder Git reads hooks from.
	Dir   string
	Files []GitHookFile
	// Blocked says why lazygitGo will not write there, when it will not: Git
	// is told to read hooks from a folder of its own choosing, which another
	// tool owns and which may be shared by every repository or the whole team.
	Blocked string
}

// Plan is what lazygitGo's files run now.
func (st GitHooksStatus) Plan() GitHookPlan {
	plan := GitHookPlan{}
	for _, f := range st.Files {
		if f.State == GitHookOurs || f.State == GitHookStale {
			plan[f.Name] = append([]string(nil), f.Hooks...)
		}
	}
	return plan
}

// Count is how many of lazygitGo's hooks the files run, each counted once.
func (st GitHooksStatus) Count() int {
	seen := map[string]bool{}
	for _, f := range st.Files {
		if f.State == GitHookOurs || f.State == GitHookStale {
			for _, id := range f.Hooks {
				seen[id] = true
			}
		}
	}
	return len(seen)
}

// Stale reports whether a file of ours points at an app that is not this one.
func (st GitHooksStatus) Stale() bool {
	for _, f := range st.Files {
		if f.State == GitHookStale {
			return true
		}
	}
	return false
}

// Foreign lists the hook files somebody else wrote.
func (st GitHooksStatus) Foreign() []string {
	var out []string
	for _, f := range st.Files {
		if f.State == GitHookForeign {
			out = append(out, f.Name)
		}
	}
	return out
}

// Runs reports whether file name, when it is ours, runs hook id.
func (st GitHooksStatus) Runs(name, id string) bool {
	for _, f := range st.Files {
		if f.Name == name && (f.State == GitHookOurs || f.State == GitHookStale) {
			return slices.Contains(f.Hooks, id)
		}
	}
	return false
}

// GitHookSession puts lazygitGo's hooks into the repository's real Git hooks,
// so a commit or a push made on the command line, by a script or by an agent is
// checked too.
type GitHookSession interface {
	GitHooksStatus(ctx context.Context, binary string) (GitHooksStatus, error)
	// SetGitHooks makes the files run exactly the hooks of plan: files it names
	// are written, ours that it leaves out are removed, and files somebody else
	// wrote are never touched, only refused.
	SetGitHooks(ctx context.Context, binary string, plan GitHookPlan) error
	// VerifyGitHooks runs each of the repository's hook files once, the way Git
	// would, and says what is wrong with the first that does not reach the app.
	VerifyGitHooks(ctx context.Context) error
}

// gitHookIDPattern is what a hook id may be to be written into a file.
var gitHookIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)

// ValidGitHookID reports whether a hook with this id can be written into a Git hook file.
func ValidGitHookID(id string) bool { return gitHookIDPattern.MatchString(id) }

const gitHookIDsPrefix = "# lazygitGo-hooks: "

func (s *gitSession) GitHooksStatus(ctx context.Context, binary string) (GitHooksStatus, error) {
	var st GitHooksStatus
	if err := ctx.Err(); err != nil {
		return st, err
	}
	dir, err := s.gitHooksDir()
	if err != nil {
		return st, err
	}
	st.Dir = dir
	if custom, _ := s.gitText("config", "--get", "core.hooksPath"); custom != "" {
		st.Blocked = custom
	}
	for _, name := range GitHookNames {
		path := filepath.Join(dir, name)
		file := GitHookFile{Name: name, Path: path, State: GitHookMissing}
		if data, err := os.ReadFile(path); err == nil {
			text := string(data)
			if !strings.Contains(text, gitHookMarker) {
				file.State = GitHookForeign
			} else {
				file.Hooks = gitHookIDsOf(text)
				if text == gitHookScript(name, binary, file.Hooks, isWSLDir(dir)) {
					file.State = GitHookOurs
				} else {
					file.State = GitHookStale
				}
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return st, fmt.Errorf("read %s: %w", path, err)
		}
		st.Files = append(st.Files, file)
	}
	return st, nil
}

// gitHookIDsOf reads the hook ids a file of ours runs.
func gitHookIDsOf(script string) []string {
	for _, line := range strings.Split(script, "\n") {
		if rest, ok := strings.CutPrefix(line, gitHookIDsPrefix); ok {
			var ids []string
			for _, id := range strings.Split(rest, ",") {
				if id = strings.TrimSpace(id); id != "" {
					ids = append(ids, id)
				}
			}
			return ids
		}
	}
	return nil
}

func (s *gitSession) SetGitHooks(ctx context.Context, binary string, plan GitHookPlan) error {
	if binary == "" {
		return errors.New("the app's own path is not known")
	}
	st, err := s.GitHooksStatus(ctx, binary)
	if err != nil {
		return err
	}
	// Check every file before writing any, so a refusal leaves nothing half done.
	for name, ids := range plan {
		if !slices.Contains(GitHookNames, name) {
			return fmt.Errorf("%s is not a hook lazygitGo writes", name)
		}
		for _, id := range ids {
			if !ValidGitHookID(id) {
				return fmt.Errorf("the hook id %q cannot be written into a Git hook; give the hook another id", id)
			}
		}
	}
	if len(plan) > 0 && st.Blocked != "" {
		return fmt.Errorf("git reads its hooks from core.hooksPath (%s), which another tool manages", st.Blocked)
	}
	for _, f := range st.Files {
		if f.State == GitHookForeign && len(plan[f.Name]) > 0 {
			return fmt.Errorf("%s already exists and was not written by lazygitGo; it was left as it is", f.Name)
		}
	}
	for _, f := range st.Files {
		ids := plan[f.Name]
		switch {
		case len(ids) > 0:
			if err := os.MkdirAll(st.Dir, 0o755); err != nil {
				return err
			}
			if err := writeGitHook(f.Path, gitHookScript(f.Name, binary, ids, isWSLDir(st.Dir))); err != nil {
				return err
			}
		case f.State == GitHookOurs || f.State == GitHookStale:
			if err := os.Remove(f.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// gitHooksDir is the folder Git reads this repository's hooks from. In a linked
// worktree it is the main repository's, as Git has it.
func (s *gitSession) gitHooksDir() (string, error) {
	dir, err := s.gitText("rev-parse", "--git-path", "hooks")
	if err != nil || dir == "" {
		return "", errors.New("could not find the repository's hooks folder")
	}
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir), nil
	}
	root, err := s.gitText("rev-parse", "--show-toplevel")
	if err != nil || root == "" {
		return "", errors.New("could not find the repository's folder")
	}
	return filepath.Join(root, dir), nil
}

// gitHookScript is the file Git runs. It hands over to the app with the ids of
// the hooks it is for, and when the app is gone it does nothing, so a removed or
// moved app never stops a commit. In WSL the file is run by Linux, which names
// the app's drive differently and hands a Windows program only the variables
// WSLENV lists.
func gitHookScript(name, binary string, ids []string, wsl bool) string {
	path := binary
	if runtime.GOOS == "windows" {
		path = filepath.ToSlash(path)
	}
	quoted := posixQuote(path)
	bin, forward := quoted, ""
	if wsl {
		bin = "\"$(wslpath -u " + quoted + ")\""
		forward = "export WSLENV=\"" + strings.Join([]string{GitHookIDsEnv, GitHookJudgedEnv, GitHookProbeEnv,
			"LAZYGITGO_HOOKS", "GIT_INDEX_FILE"}, ":") + "${WSLENV:+:$WSLENV}\"\n"
	}
	return "#!/bin/sh\n" +
		"# " + gitHookMarker + " v2\n" +
		"# Written by lazygitGo, which runs its hooks here too. Change which hooks run on the\n" +
		"# Hooks page of lazygitGo, or delete this file.\n" +
		gitHookIDsPrefix + strings.Join(ids, ",") + "\n" +
		"bin=" + bin + "\n" +
		"if [ ! -x \"$bin\" ]; then\n" +
		"  echo \"lazygitGo was not found at $bin, so its hooks did not run.\" >&2\n" +
		"  exit 0\n" +
		"fi\n" +
		"export " + GitHookIDsEnv + "='" + strings.Join(ids, ",") + "'\n" +
		forward +
		"exec \"$bin\" hook run " + name + " \"$@\"\n"
}

func posixQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// writeGitHook writes the file whole or not at all, and marks it runnable.
func writeGitHook(path, script string) error {
	tmp := path + ".lazygitgo-tmp"
	if err := os.WriteFile(tmp, []byte(script), 0o755); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	// Git in WSL ignores a hook that is not executable there.
	if distro, linux, ok := WSLLocation(tmp); ok {
		if _, err := wslFile(distro, "chmod", "755", "--", linux); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("make %s executable: %w", path, err)
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *gitSession) VerifyGitHooks(ctx context.Context) error {
	st, err := s.GitHooksStatus(ctx, "")
	if err != nil {
		return err
	}
	wsl := isWSLDir(st.Dir)
	var sh string
	if !wsl {
		if sh, err = exec.LookPath("sh"); err != nil {
			return errors.New("there is no sh to run Git hooks with on this computer")
		}
	}
	root, err := s.gitText("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	for _, f := range st.Files {
		if f.State != GitHookOurs && f.State != GitHookStale {
			continue
		}
		var cmd *exec.Cmd
		if wsl {
			// Run the file itself, as Git does, so a lost executable bit shows.
			_, linux, _ := WSLLocation(f.Path)
			cmd = WorkspaceShell(ctx, root, posixQuote(linux)+" probe", GitHookProbeEnv+"=1")
		} else {
			cmd = exec.CommandContext(ctx, sh, f.Path, "probe")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), GitHookProbeEnv+"=1")
		}
		configureBackgroundCommand(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), GitHookProbeReply) {
			detail := strings.TrimSpace(string(out))
			if detail == "" && err != nil {
				detail = err.Error()
			}
			return fmt.Errorf("%s did not reach lazygitGo: %s", f.Name, detail)
		}
	}
	return nil
}
