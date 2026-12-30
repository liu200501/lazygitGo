package gitidentity

import (
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// Author is who Git commits as, and where that comes from.
type Author struct{ Name, Email string }

// GlobalAuthor is who Git commits as where nothing else is set, with what the
// whole computer's configuration says too. Either is empty when it is not set.
func GlobalAuthor(ctx context.Context) (Author, error) {
	// Away from any repository, whose own settings would answer.
	folder, err := os.MkdirTemp("", "lazygitgo-author-")
	if err != nil {
		return Author{}, err
	}
	defer os.RemoveAll(folder)
	values, _, err := settings(ctx, folder, `^user\.(name|email)$`)
	return Author{values["user.name"], values["user.email"]}, err
}

// settings reads the last value of the matching keys as Git has it in folder, and the
// scope each comes from.
func settings(ctx context.Context, folder, pattern string) (values, scopes map[string]string, err error) {
	command := executil.CommandContext(ctx, "git", "-C", folder, "config", "--null", "--show-scope", "--get-regexp", pattern)
	command.WaitDelay = time.Second
	output, err := command.Output()
	values, scopes = map[string]string{}, map[string]string{}
	if err != nil {
		var exit *exec.ExitError
		// Nothing is set.
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			err = nil
		}
		return values, scopes, cmp.Or(ctx.Err(), err)
	}
	fields := strings.Split(string(output), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		key, value, _ := strings.Cut(fields[i+1], "\n")
		values[key], scopes[key] = strings.TrimSpace(value), fields[i]
	}
	return values, scopes, nil
}

// RepositoryAuthor is who commits in one repository.
type RepositoryAuthor struct {
	Folder string
	Author
	// Own says the repository's own configuration sets the email.
	Own bool
	// GitDir is where its Git data is, and Remotes what it pushes to.
	GitDir  string
	Remotes []string
}

// ReadRepository asks Git who commits in the folder. A folder outside any
// repository gives ErrNotRepository.
func ReadRepository(ctx context.Context, folder string) (RepositoryAuthor, error) {
	found := RepositoryAuthor{Folder: folder}
	command := executil.CommandContext(ctx, "git", "-C", folder, "rev-parse", "--absolute-git-dir")
	command.Env = append(os.Environ(), "LC_ALL=C")
	command.WaitDelay = time.Second
	output, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && strings.Contains(string(exit.Stderr), "not a git repository") {
			return found, ErrNotRepository
		}
		if errors.As(err, &exit) && len(exit.Stderr) > 0 && ctx.Err() == nil {
			return found, errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return found, cmp.Or(ctx.Err(), err)
	}
	found.GitDir = filepath.FromSlash(strings.TrimSpace(string(output)))
	values, scopes, err := settings(ctx, folder, `^(user\.(name|email)|remote\..*\.url)$`)
	if err != nil {
		return found, err
	}
	found.Name, found.Email = values["user.name"], values["user.email"]
	found.Own = scopes["user.email"] == "local" || scopes["user.email"] == "worktree"
	for key, value := range values {
		if strings.HasPrefix(key, "remote.") {
			found.Remotes = append(found.Remotes, value)
		}
	}
	// origin says most of where the repository belongs.
	origin := values["remote.origin.url"]
	slices.SortFunc(found.Remotes, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case a == origin:
			return -1
		case b == origin:
			return 1
		}
		return cmp.Compare(a, b)
	})
	return found, nil
}

// ErrNotRepository is a folder without a repository.
var ErrNotRepository = errors.New("not a Git repository")

// ReadRepositories reads many at once. One that is gone, slow or cannot be read
// is left out, and must not hold up the others.
func ReadRepositories(ctx context.Context, folders []string) []RepositoryAuthor {
	found := make([]RepositoryAuthor, len(folders))
	var reads sync.WaitGroup
	turn := make(chan struct{}, 6)
	for i, folder := range folders {
		reads.Go(func() {
			select {
			case turn <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-turn }()
			one, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			if author, err := ReadRepository(one, folder); err == nil {
				found[i] = author
			}
		})
	}
	reads.Wait()
	return slices.DeleteFunc(found, func(author RepositoryAuthor) bool { return author.Folder == "" })
}

// Suggestion is an identity that repositories use one by one and that rules could
// bring in by itself.
type Suggestion struct {
	// Identity is ready to edit and save: a known one with more rules, or a new one.
	Identity Identity
	// Folders are the repositories that commit as it.
	Folders []string
	// Added are the rules that are new.
	Added []Rule
}

// Suggest finds the authors that repositories set for themselves, and the rules
// that would say the same for each. A rule is proposed only when no repository
// among those read would get another author by it.
func (set Set) Suggest(repositories []RepositoryAuthor) []Suggestion {
	var standard string
	for _, identity := range set.Identities {
		if identity.Default {
			standard = strings.ToLower(identity.Email)
		}
	}
	groups := map[string][]RepositoryAuthor{}
	var order []string
	for _, repository := range repositories {
		email := strings.ToLower(repository.Email)
		if !repository.Own || email == "" || email == standard || repository.Name == "" {
			continue
		}
		if groups[email] == nil {
			order = append(order, email)
		}
		groups[email] = append(groups[email], repository)
	}
	var suggestions []Suggestion
	for _, email := range order {
		group := groups[email]
		identity := Identity{Name: commonName(group), Email: group[0].Email}
		for _, known := range set.Identities {
			if !known.Default && strings.EqualFold(known.Email, email) {
				identity = known
				identity.Rules = slices.Clone(known.Rules)
				break
			}
		}
		var others []RepositoryAuthor
		for _, repository := range repositories {
			if !strings.EqualFold(repository.Email, email) {
				others = append(others, repository)
			}
		}
		suggestion := Suggestion{}
		for _, repository := range group {
			suggestion.Folders = append(suggestion.Folders, repository.Folder)
			if _, ok := identity.RuleFor(repository.GitDir, repository.Remotes); ok {
				continue
			}
			rule, ok := ruleFor(repository, others)
			if !ok || set.taken(rule) {
				continue
			}
			identity.Rules = append(identity.Rules, rule)
			suggestion.Added = append(suggestion.Added, rule)
		}
		// Every repository is covered already, and nothing new is known.
		if len(suggestion.Added) == 0 && identity.File != "" {
			continue
		}
		if identity.Label == "" {
			identity.Label = suggestedLabel(identity, suggestion.Added)
		}
		suggestion.Identity = identity
		suggestions = append(suggestions, suggestion)
	}
	slices.SortStableFunc(suggestions, func(a, b Suggestion) int { return cmp.Compare(len(b.Folders), len(a.Folders)) })
	return suggestions
}

func (set Set) taken(rule Rule) bool {
	return slices.ContainsFunc(set.Identities, func(identity Identity) bool { return slices.ContainsFunc(identity.Rules, rule.same) })
}

// ruleFor is the widest rule that covers the repository and none of the others:
// its server, its owner there, then the folder it is in.
func ruleFor(repository RepositoryAuthor, others []RepositoryAuthor) (Rule, bool) {
	fits := func(rule Rule) bool {
		one := Identity{Rules: []Rule{rule}}
		return !slices.ContainsFunc(others, func(other RepositoryAuthor) bool {
			_, covered := one.RuleFor(other.GitDir, other.Remotes)
			return covered
		})
	}
	if len(repository.Remotes) > 0 {
		host, path, _ := strings.Cut(remoteAddress(repository.Remotes[0]), "/")
		owner := path[:max(strings.LastIndex(path, "/"), 0)]
		for _, value := range []string{host, host + "/" + owner} {
			if host == "" || strings.HasSuffix(value, "/") {
				continue
			}
			if rule, err := NewRule(Remote, value); err == nil && fits(rule) {
				return rule, true
			}
		}
	}
	parent := filepath.Dir(repository.Folder)
	home, _ := os.UserHomeDir()
	// A rule for the home folder or a whole drive says nothing of the author.
	if parent == filepath.Dir(parent) || home != "" && samePath(parent, home) {
		return Rule{}, false
	}
	rule, err := NewRule(Folder, parent)
	return rule, err == nil && fits(rule)
}

func commonName(group []RepositoryAuthor) string {
	count, best := map[string]int{}, ""
	for _, repository := range group {
		count[repository.Name]++
		if count[repository.Name] > count[best] {
			best = repository.Name
		}
	}
	return best
}

var publicMail = regexp.MustCompile(`(?i)^(gmail|googlemail|outlook|hotmail|live|icloud|me|yahoo|qq|163|126|foxmail|proton|protonmail|users\.noreply\.github)\.`)

// suggestedLabel names an identity by its company, else by its server.
func suggestedLabel(identity Identity, rules []Rule) string {
	_, domain, _ := strings.Cut(identity.Email, "@")
	if domain != "" && !publicMail.MatchString(domain) {
		return domain
	}
	if len(rules) > 0 && rules[0].Kind == Remote {
		host, _, _ := strings.Cut(rules[0].Value, "/")
		return host
	}
	return identity.Email
}

// Explanation is who a folder's repository commits as, and why.
type Explanation struct {
	RepositoryAuthor
	// Identity is the one the author comes from, and Rule what brought it in.
	Identity Identity
	Known    bool
	Rule     Rule
	ByRule   bool
}

// Explain says who commits in the folder.
func (set Set) Explain(ctx context.Context, folder string) (Explanation, error) {
	author, err := ReadRepository(ctx, folder)
	found := Explanation{RepositoryAuthor: author}
	if err != nil || author.Own || author.Email == "" {
		return found, err
	}
	// The last rule Git reads wins, but only one with this author can have.
	for _, identity := range set.Identities {
		if !strings.EqualFold(identity.Email, author.Email) {
			continue
		}
		rule, ok := identity.RuleFor(author.GitDir, author.Remotes)
		if ok || identity.Default && !found.Known {
			found.Identity, found.Known, found.Rule, found.ByRule = identity, true, rule, ok
		}
		if ok {
			break
		}
	}
	return found, nil
}

// An identity's SSH key is given to ssh through Git's own core.sshCommand, so two
// accounts on one server each use their own.
const sshCommandKey = "core.sshcommand"

var sshCommand = regexp.MustCompile(`^ssh -i "([^"]+)" -o IdentitiesOnly=yes$`)

func sshKeyOf(command string) string {
	if match := sshCommand.FindStringSubmatch(command); match != nil {
		return match[1]
	}
	return ""
}

// ErrSSHKey is a path that cannot be put in the command.
var ErrSSHKey = errors.New("Enter the full path of a private SSH key, or one that begins with ~/")

// sshCommandFor names the private key. A chosen .pub file stands for the key it
// belongs to.
func sshCommandFor(key string) (string, error) {
	if key = strings.TrimSuffix(strings.TrimSpace(key), ".pub"); key == "" {
		return "", nil
	}
	if strings.ContainsAny(key, "\"$`%\r\n\x00") || !strings.HasPrefix(key, "~/") && !filepath.IsAbs(key) {
		return "", ErrSSHKey
	}
	return `ssh -i "` + shortPath(expandPath(key, "")) + `" -o IdentitiesOnly=yes`, nil
}
