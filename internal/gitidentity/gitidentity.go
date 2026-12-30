// Package gitidentity manages the author identities in the user's own Git
// configuration. An identity is a small configuration file that holds a name, an
// email and perhaps a signing key; a rule is an includeIf in the global
// configuration that brings the file in for a folder or for a remote's server.
// Nothing is kept anywhere else, so Git in a terminal and in every other tool
// follows the same rules.
package gitidentity

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// RuleKind says what a rule goes by.
type RuleKind int

const (
	// Folder is for every repository under a folder.
	Folder RuleKind = iota
	// Remote is for every repository with a remote on a server, or under one
	// owner there.
	Remote
	// Other is a condition the user wrote that is neither.
	Other
)

// Rule is when an identity is used.
type Rule struct {
	Kind RuleKind
	// Value is the folder, the server with perhaps an owner (gitlab.com/team),
	// or the condition itself.
	Value string
	// includes are the lines of the configuration this rule stands for. A rule
	// that is not saved yet has none.
	includes []include
}

// include is one includeIf.<condition>.path of a configuration file.
type include struct{ file, condition, path string }

// Identity is one author.
type Identity struct {
	// Label is what the user calls it.
	Label string
	// File holds it. The default identity's is the global configuration.
	File string
	// Default is the identity where no rule matches.
	Default                 bool
	Name, Email, SigningKey string
	// SSHKey is the private key its repositories are reached with, empty for
	// the one ssh picks.
	SSHKey string
	Rules  []Rule
}

// Set is every identity of this machine, the default first.
type Set struct {
	Identities []Identity
}

// The label is kept in the identity's own file, under a section Git ignores.
const labelKey = "lazygitgo.identity"

// globalFiles are the global configurations Git reads, and the one it writes.
func globalFiles() (files []string, target string, err error) {
	if file := os.Getenv("GIT_CONFIG_GLOBAL"); file != "" {
		return []string{file}, file, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, "", err
	}
	classic := filepath.Join(home, ".gitconfig")
	xdg := filepath.Join(configHome(home), "git", "config")
	_, classicErr := os.Stat(classic)
	_, xdgErr := os.Stat(xdg)
	switch {
	case classicErr == nil && xdgErr == nil:
		return []string{xdg, classic}, classic, nil
	case xdgErr == nil:
		return []string{xdg}, xdg, nil
	}
	return []string{classic}, classic, nil
}

func configHome(home string) string {
	return cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
}

// identityDirectory holds the files this app makes, beside Git's own.
func identityDirectory() (string, error) {
	if file := os.Getenv("GIT_CONFIG_GLOBAL"); file != "" {
		return filepath.Join(filepath.Dir(file), "identities"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configHome(home), "git", "identities"), nil
}

type entry struct{ key, value string }

// readConfig lists a file's own settings, in order. A missing file has none.
func readConfig(ctx context.Context, file string) ([]entry, error) {
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	output, err := gitConfig(ctx, file, "--null", "--list")
	if err != nil {
		return nil, err
	}
	var entries []entry
	for item := range strings.SplitSeq(output, "\x00") {
		if item == "" {
			continue
		}
		key, value, _ := strings.Cut(item, "\n")
		entries = append(entries, entry{key, value})
	}
	return entries, nil
}

func gitConfig(ctx context.Context, file string, arguments ...string) (string, error) {
	command := executil.CommandContext(ctx, "git", append([]string{"config", "--file", file}, arguments...)...)
	// Away from any repository, whose state has no say in this.
	command.Dir = filepath.Dir(file)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if text := strings.TrimSpace(stderr.String()); text != "" {
			return "", errors.New(text)
		}
		return "", fmt.Errorf("git config: %w", err)
	}
	return string(output), nil
}

func last(entries []entry, key string) string {
	for _, e := range slices.Backward(entries) {
		if e.key == key {
			return e.value
		}
	}
	return ""
}

// Load reads the identities and their rules.
func Load(ctx context.Context) (Set, error) {
	files, target, err := globalFiles()
	if err != nil {
		return Set{}, err
	}
	standard := Identity{Default: true, File: target}
	var includes []include
	for _, file := range files {
		entries, err := readConfig(ctx, file)
		if err != nil {
			return Set{}, err
		}
		standard.Name = cmp.Or(last(entries, "user.name"), standard.Name)
		standard.Email = cmp.Or(last(entries, "user.email"), standard.Email)
		standard.SigningKey = cmp.Or(last(entries, "user.signingkey"), standard.SigningKey)
		for _, e := range entries {
			if condition, ok := includeCondition(e.key); ok && e.value != "" {
				includes = append(includes, include{file, condition, e.value})
			}
		}
	}
	set := Set{Identities: []Identity{standard}}
	add := func(file string) error {
		file = filepath.Clean(file)
		if slices.ContainsFunc(set.Identities, func(known Identity) bool { return samePath(known.File, file) }) {
			return nil
		}
		entries, err := readConfig(ctx, file)
		if err != nil {
			return err
		}
		identity := Identity{File: file, Name: last(entries, "user.name"), Email: last(entries, "user.email"),
			SigningKey: last(entries, "user.signingkey"), Label: last(entries, labelKey),
			SSHKey: sshKeyOf(last(entries, sshCommandKey))}
		// A file that says nothing of the author is some other configuration.
		if identity.Name == "" && identity.Email == "" {
			return nil
		}
		if identity.Label == "" {
			identity.Label = labelFromFile(file)
		}
		var mine []include
		for _, in := range includes {
			if samePath(expandPath(in.path, in.file), file) {
				mine = append(mine, in)
			}
		}
		identity.Rules = groupRules(mine)
		set.Identities = append(set.Identities, identity)
		return nil
	}
	for _, in := range includes {
		// One unreadable file must not hide the others.
		_ = add(expandPath(in.path, in.file))
		if ctx.Err() != nil {
			return Set{}, ctx.Err()
		}
	}
	directory, err := identityDirectory()
	if err != nil {
		return Set{}, err
	}
	// Those without a rule are only found where the app puts them.
	list, err := os.ReadDir(directory)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Set{}, err
	}
	for _, item := range list {
		if !item.IsDir() && strings.HasSuffix(item.Name(), ".gitconfig") {
			_ = add(filepath.Join(directory, item.Name()))
		}
	}
	return set, ctx.Err()
}

func includeCondition(key string) (string, bool) {
	const prefix, suffix = "includeif.", ".path"
	if len(key) <= len(prefix)+len(suffix) || !strings.EqualFold(key[:len(prefix)], prefix) || !strings.HasSuffix(key, suffix) {
		return "", false
	}
	return key[len(prefix) : len(key)-len(suffix)], true
}

func labelFromFile(file string) string {
	name := strings.TrimSuffix(filepath.Base(file), ".gitconfig")
	name = strings.TrimPrefix(name, ".gitconfig")
	name = strings.TrimLeft(name, "-_.")
	return cmp.Or(name, filepath.Base(file))
}

func expandPath(path, from string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, filepath.FromSlash(rest))
		}
	}
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		return filepath.Join(filepath.Dir(from), path)
	}
	return path
}

// shortPath writes a path under the home folder with ~, as people do, so the
// configuration still works on a machine with another user name.
func shortPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.ToSlash(path)
	}
	if rest, err := filepath.Rel(home, path); err == nil && rest != "." && rest != ".." && !strings.HasPrefix(rest, ".."+string(filepath.Separator)) {
		return "~/" + filepath.ToSlash(rest)
	}
	return filepath.ToSlash(path)
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

// foldsCase reports whether this system's folders usually ignore case.
func foldsCase() bool { return runtime.GOOS == "darwin" || runtime.GOOS == "windows" }

func folderCondition(folder string) string {
	keyword := "gitdir:"
	if foldsCase() {
		keyword = "gitdir/i:"
	}
	return keyword + strings.TrimSuffix(folder, "/") + "/"
}

// remoteConditions match every way of writing a remote on a server: scp-like,
// ssh with and without a port, and HTTPS with and without a user.
func remoteConditions(value string) []string {
	host, owner, _ := strings.Cut(value, "/")
	name, _, hasPort := strings.Cut(host, ":")
	scp, rest := name+":*/**", "/**"
	if owner != "" {
		scp, rest = name+":"+owner+"/**", "/"+owner+"/**"
	}
	patterns := []string{"*@" + scp, "ssh://*@" + name + rest, "ssh://*@" + name + ":*" + rest,
		"https://" + host + rest, "https://*@" + host + rest}
	if hasPort {
		// A server on a port of its own is often without TLS inside a company.
		patterns = append(patterns, "http://"+host+rest)
	}
	for i := range patterns {
		patterns[i] = "hasconfig:remote.*.url:" + patterns[i]
	}
	return patterns
}

var remotePattern = regexp.MustCompile(`^hasconfig:remote\.\*\.url:(?:(?:ssh|https?)://)?(?:[^@/]+@)?([^/:*]+)(?::(\d+))?(?::\*)?[:/](.*)$`)

// parseCondition reads back what a condition is about.
func parseCondition(condition string) (RuleKind, string) {
	for _, keyword := range []string{"gitdir/i:", "gitdir:"} {
		if folder, ok := strings.CutPrefix(condition, keyword); ok {
			folder = strings.TrimSuffix(folder, "**")
			if strings.HasSuffix(folder, "/") && !strings.ContainsAny(folder, "*?[") {
				return Folder, cmp.Or(strings.TrimSuffix(folder, "/"), "/")
			}
			return Other, condition
		}
	}
	if match := remotePattern.FindStringSubmatch(condition); match != nil {
		host := match[1]
		if match[2] != "" && !strings.Contains(condition, "ssh://") {
			host += ":" + match[2]
		}
		owner := strings.TrimSuffix(strings.TrimSuffix(match[3], "**"), "/")
		if owner == "*" || owner == "" {
			return Remote, host
		}
		if !strings.ContainsAny(owner, "*?[") {
			return Remote, host + "/" + owner
		}
	}
	return Other, condition
}

// groupRules joins the several conditions of one server into one rule.
func groupRules(includes []include) []Rule {
	var rules []Rule
	for _, in := range includes {
		kind, value := parseCondition(in.condition)
		i := slices.IndexFunc(rules, func(rule Rule) bool {
			if rule.Kind != kind {
				return false
			}
			// The ssh spellings of a server leave its web port out.
			return rule.Value == value || kind == Remote && withoutPort(rule.Value) == withoutPort(value)
		})
		if i < 0 {
			rules = append(rules, Rule{Kind: kind, Value: value})
			i = len(rules) - 1
		} else if len(value) > len(rules[i].Value) {
			rules[i].Value = value
		}
		rules[i].includes = append(rules[i].includes, in)
	}
	return rules
}

func withoutPort(value string) string {
	host, owner, _ := strings.Cut(value, "/")
	name, _, _ := strings.Cut(host, ":")
	return name + "/" + owner
}

var (
	// ErrFolder and the others say what is wrong with what was typed. The app
	// has a translation for each.
	ErrFolder     = errors.New("Enter a full folder path, or one that begins with ~/")
	ErrRemote     = errors.New("Enter a server, such as gitlab.com, or gitlab.com/team")
	ErrIncomplete = errors.New("An identity needs a name, a Git name and an email")
	ErrTaken      = errors.New("Another identity already has this rule")
	ErrChanged    = errors.New("The Git configuration changed in the meantime. Look at the changes again.")
	ErrLocked     = errors.New("Another program is writing the Git configuration. Try again.")
)

var remoteValue = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*(:\d+)?(/[\p{L}\p{N}._~-]+)*$`)

// NewRule checks what the user typed. A pasted remote address becomes its server.
func NewRule(kind RuleKind, value string) (Rule, error) {
	value = strings.TrimSpace(value)
	if kind == Folder {
		if home, err := os.UserHomeDir(); err == nil && value == "~" {
			value = home
		}
		full := expandPath(value, "")
		if value == "" || !strings.HasPrefix(value, "~/") && !filepath.IsAbs(full) || strings.ContainsAny(value, "*?[]\n\"") || strings.Contains(value, `\`) && runtime.GOOS != "windows" {
			return Rule{}, ErrFolder
		}
		return Rule{Kind: Folder, Value: strings.TrimSuffix(shortPath(filepath.Clean(full)), "/")}, nil
	}
	if scheme, rest, ok := strings.Cut(value, "://"); ok {
		value = rest
		if scheme == "ssh" {
			host, path, _ := strings.Cut(rest, "/")
			name := host[strings.LastIndex(host, "@")+1:]
			name, _, _ = strings.Cut(name, ":")
			value = name + "/" + path
		}
	}
	if head, _, _ := strings.Cut(value, "/"); strings.Contains(head, "@") {
		value = value[strings.Index(value, "@")+1:]
	}
	host, owner, _ := strings.Cut(value, "/")
	if name, first, ok := strings.Cut(host, ":"); ok && strings.Trim(first, "0123456789") != "" {
		host, owner = name, strings.TrimSuffix(first+"/"+owner, "/")
	}
	// The address of a repository stands for its owner.
	if strings.HasSuffix(owner, ".git") {
		owner = owner[:max(strings.LastIndex(owner, "/"), 0)]
	}
	value = strings.ToLower(host)
	if owner = strings.Trim(owner, "/"); owner != "" {
		value += "/" + owner
	}
	if !remoteValue.MatchString(value) {
		return Rule{}, ErrRemote
	}
	return Rule{Kind: Remote, Value: value}, nil
}

func (r Rule) same(other Rule) bool { return r.Kind == other.Kind && r.Value == other.Value }

func (r Rule) conditions() []string {
	if r.Kind == Folder {
		return []string{folderCondition(r.Value)}
	}
	return remoteConditions(r.Value)
}

// FileChange is one configuration file before and after.
type FileChange struct {
	Path          string
	Before, After []byte
	// Existed says there was a file, and Remove that there is to be none.
	Existed, Remove bool
}

// Change is what an edit does to the files. Nothing is written until Apply.
type Change struct{ Files []FileChange }

// draft edits copies of files with Git itself, so quoting, comments and all the
// rest of the configuration stay as they are.
type draft struct {
	ctx       context.Context
	directory string
	files     []FileChange
	copies    []string
}

func newDraft(ctx context.Context) (*draft, error) {
	directory, err := os.MkdirTemp("", "lazygitgo-identity-")
	return &draft{ctx: ctx, directory: directory}, err
}

func (d *draft) close() { _ = os.RemoveAll(d.directory) }

func (d *draft) copy(path string) (int, error) {
	if i := slices.IndexFunc(d.files, func(file FileChange) bool { return file.Path == path }); i >= 0 {
		return i, nil
	}
	before, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	file := filepath.Join(d.directory, fmt.Sprintf("config%d", len(d.files)))
	if err := os.WriteFile(file, before, 0o600); err != nil {
		return 0, err
	}
	d.files = append(d.files, FileChange{Path: path, Before: before, Existed: err == nil})
	d.copies = append(d.copies, file)
	return len(d.files) - 1, nil
}

func (d *draft) git(path string, arguments ...string) error {
	i, err := d.copy(path)
	if err != nil {
		return err
	}
	_, err = gitConfig(d.ctx, d.copies[i], arguments...)
	return err
}

// put writes a setting, or takes it out when the value is empty.
func (d *draft) put(path, key, value string) error {
	i, err := d.copy(path)
	if err != nil {
		return err
	}
	entries, err := readConfig(d.ctx, d.copies[i])
	if err != nil {
		return err
	}
	has := slices.ContainsFunc(entries, func(e entry) bool { return e.key == key })
	switch {
	case has && last(entries, key) == value:
		return nil
	case value != "":
		return d.git(path, "--replace-all", key, value)
	case has:
		return d.git(path, "--unset-all", key)
	}
	return nil
}

func (d *draft) removeRule(rule Rule) error {
	for _, in := range rule.includes {
		if err := d.git(in.file, "--fixed-value", "--unset-all", "includeIf."+in.condition+".path", in.path); err != nil {
			return err
		}
	}
	return nil
}

func (d *draft) change() (Change, error) {
	var change Change
	for i, file := range d.files {
		if !file.Remove {
			after, err := os.ReadFile(d.copies[i])
			if err != nil {
				return Change{}, err
			}
			file.After = after
			if bytes.Equal(file.Before, after) {
				continue
			}
		}
		change.Files = append(change.Files, file)
	}
	return change, nil
}

var (
	unsafeName = regexp.MustCompile(`[^a-z0-9]+`)
	openPGPKey = regexp.MustCompile(`^(0x)?[0-9A-Fa-f]{8,64}!?$`)
)

// SigningFormat is the gpg.format a key needs, empty when it does not tell.
func SigningFormat(key string) string {
	switch {
	case strings.HasPrefix(key, "ssh-"), strings.HasPrefix(key, "ecdsa-"), strings.HasPrefix(key, "sk-"),
		strings.HasPrefix(key, "key::"), strings.HasSuffix(key, ".pub"):
		return "ssh"
	case openPGPKey.MatchString(key):
		return "openpgp"
	}
	return ""
}

// Save plans writing an identity as the user edited it. A new one has no File.
func (set Set) Save(ctx context.Context, edited Identity) (Change, error) {
	edited.Label, edited.Name = strings.TrimSpace(edited.Label), strings.TrimSpace(edited.Name)
	edited.Email, edited.SigningKey = strings.TrimSpace(edited.Email), strings.TrimSpace(edited.SigningKey)
	if edited.Name == "" || edited.Email == "" || edited.Label == "" && !edited.Default ||
		strings.ContainsAny(edited.Label+edited.Name+edited.Email+edited.SigningKey+edited.SSHKey, "\x00\r\n") {
		return Change{}, ErrIncomplete
	}
	_, target, err := globalFiles()
	if err != nil {
		return Change{}, err
	}
	d, err := newDraft(ctx)
	if err != nil {
		return Change{}, err
	}
	defer d.close()
	if edited.Default {
		if err := d.saveDefault(target, edited); err != nil {
			return Change{}, err
		}
		return d.change()
	}
	var old Identity
	for _, known := range set.Identities {
		if !known.Default && known.File == edited.File {
			old = known
			continue
		}
		for _, rule := range known.Rules {
			if slices.ContainsFunc(edited.Rules, rule.same) {
				return Change{}, ErrTaken
			}
		}
	}
	if edited.File == "" {
		if edited.File, err = newIdentityFile(edited.Label); err != nil {
			return Change{}, err
		}
	}
	if edited.Label != old.Label || old.File == "" {
		if err := d.put(edited.File, labelKey, edited.Label); err != nil {
			return Change{}, err
		}
	}
	for _, setting := range [][2]string{{"user.name", edited.Name}, {"user.email", edited.Email}} {
		if err := d.put(edited.File, setting[0], setting[1]); err != nil {
			return Change{}, err
		}
	}
	if err := d.putSigning(edited.File, old.SigningKey, edited.SigningKey); err != nil {
		return Change{}, err
	}
	if edited.SSHKey != old.SSHKey {
		command, err := sshCommandFor(edited.SSHKey)
		if err != nil {
			return Change{}, err
		}
		if err := d.put(edited.File, sshCommandKey, command); err != nil {
			return Change{}, err
		}
	}
	for _, rule := range old.Rules {
		if !slices.ContainsFunc(edited.Rules, rule.same) {
			if err := d.removeRule(rule); err != nil {
				return Change{}, err
			}
		}
	}
	for _, rule := range edited.Rules {
		if slices.ContainsFunc(old.Rules, rule.same) {
			continue
		}
		for _, condition := range rule.conditions() {
			if err := d.git(target, "--add", "includeIf."+condition+".path", shortPath(edited.File)); err != nil {
				return Change{}, err
			}
		}
	}
	if err := d.orderFolders(target); err != nil {
		return Change{}, err
	}
	return d.change()
}

func (d *draft) putSigning(file, old, key string) error {
	if old == key {
		return nil
	}
	if err := d.put(file, "user.signingkey", key); err != nil {
		return err
	}
	return d.put(file, "gpg.format", SigningFormat(key))
}

// saveDefault keeps the default's settings above every rule: Git takes the last
// value it reads, so a default below a rule would win over it.
func (d *draft) saveDefault(target string, edited Identity) error {
	for _, setting := range [][2]string{{"user.name", edited.Name}, {"user.email", edited.Email}, {"user.signingkey", edited.SigningKey}} {
		if err := d.put(target, setting[0], setting[1]); err != nil {
			return err
		}
	}
	i, err := d.copy(target)
	if err != nil {
		return err
	}
	entries, err := readConfig(d.ctx, d.copies[i])
	if err != nil {
		return err
	}
	rules, below := false, false
	for _, e := range entries {
		if _, ok := includeCondition(e.key); ok {
			rules = true
		}
		below = below || rules && (e.key == "user.name" || e.key == "user.email" || e.key == "user.signingkey")
	}
	if !below {
		return nil
	}
	top := filepath.Join(d.directory, "top")
	if err := os.WriteFile(top, nil, 0o600); err != nil {
		return err
	}
	for _, setting := range [][2]string{{"user.name", edited.Name}, {"user.email", edited.Email}, {"user.signingkey", edited.SigningKey}} {
		if setting[1] == "" {
			continue
		}
		if err := d.git(target, "--unset-all", setting[0]); err != nil {
			return err
		}
		if _, err := gitConfig(d.ctx, top, setting[0], setting[1]); err != nil {
			return err
		}
	}
	head, err := os.ReadFile(top)
	if err != nil {
		return err
	}
	rest, err := os.ReadFile(d.copies[i])
	if err != nil {
		return err
	}
	return os.WriteFile(d.copies[i], append(head, rest...), 0o600)
}

// orderFolders puts the rule of a folder inside another's below it, so that the
// closer one wins whichever was added first.
func (d *draft) orderFolders(target string) error {
	i, err := d.copy(target)
	if err != nil {
		return err
	}
	entries, err := readConfig(d.ctx, d.copies[i])
	if err != nil {
		return err
	}
	type folderRule struct {
		entry
		folder string
	}
	var folders []folderRule
	for _, e := range entries {
		if condition, ok := includeCondition(e.key); ok {
			if kind, value := parseCondition(condition); kind == Folder {
				folder := filepath.ToSlash(expandPath(value, target)) + "/"
				if strings.HasPrefix(condition, "gitdir/i:") {
					folder = strings.ToLower(folder)
				}
				folders = append(folders, folderRule{e, folder})
			}
		}
	}
	inside := func(a, b folderRule) bool { return a.folder != b.folder && strings.HasPrefix(a.folder, b.folder) }
	var move []folderRule
	for n, rule := range folders {
		if slices.ContainsFunc(folders[n+1:], func(later folderRule) bool { return inside(rule, later) }) {
			move = append(move, rule)
		}
	}
	slices.SortStableFunc(move, func(a, b folderRule) int { return cmp.Compare(len(a.folder), len(b.folder)) })
	for _, rule := range move {
		condition, _ := includeCondition(rule.key)
		key := "includeIf." + condition + ".path"
		if err := d.git(target, "--fixed-value", "--unset-all", key, rule.value); err != nil {
			return err
		}
		if err := d.git(target, "--add", key, rule.value); err != nil {
			return err
		}
	}
	return nil
}

func newIdentityFile(label string) (string, error) {
	directory, err := identityDirectory()
	if err != nil {
		return "", err
	}
	name := cmp.Or(strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(label), "-"), "-"), "identity")
	for n := 1; ; n++ {
		file := filepath.Join(directory, name+".gitconfig")
		if n > 1 {
			file = filepath.Join(directory, fmt.Sprintf("%s-%d.gitconfig", name, n))
		}
		if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
			return file, nil
		} else if err != nil {
			return "", err
		}
	}
}

// Delete plans taking an identity away: its rules, and its file if the app made
// it. A file the user wrote may hold other settings, so it stays.
func (set Set) Delete(ctx context.Context, identity Identity) (Change, error) {
	if identity.Default {
		return Change{}, errors.New("the default identity cannot be deleted")
	}
	d, err := newDraft(ctx)
	if err != nil {
		return Change{}, err
	}
	defer d.close()
	for _, rule := range identity.Rules {
		if err := d.removeRule(rule); err != nil {
			return Change{}, err
		}
	}
	if directory, err := identityDirectory(); err == nil && samePath(filepath.Dir(identity.File), directory) {
		i, err := d.copy(identity.File)
		if err != nil {
			return Change{}, err
		}
		d.files[i].Remove = true
	}
	return d.change()
}

// Apply writes the change, after copying every file it touches to backups. It
// refuses when a file is no longer what the user was shown.
func (change Change) Apply(backups string) error {
	for _, file := range change.Files {
		now, err := os.ReadFile(file.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if (err == nil) != file.Existed || !bytes.Equal(now, file.Before) {
			return ErrChanged
		}
	}
	stamp := time.Now().Format("20060102-150405.000")
	for i, file := range change.Files {
		if !file.Existed {
			continue
		}
		if err := os.MkdirAll(backups, 0o700); err != nil {
			return err
		}
		name := fmt.Sprintf("%s-%d-%s", stamp, i, strings.TrimPrefix(filepath.Base(file.Path), "."))
		if err := os.WriteFile(filepath.Join(backups, name), file.Before, 0o600); err != nil {
			return err
		}
	}
	// Identity files first, so a rule never points at one that is not there;
	// a file to remove goes last, once no rule names it.
	order := slices.Clone(change.Files)
	rank := func(file FileChange) int {
		switch {
		case file.Remove:
			return 2
		case bytes.Contains(bytes.ToLower(file.After), []byte("[includeif")) || bytes.Contains(bytes.ToLower(file.Before), []byte("[includeif")):
			return 1
		}
		return 0
	}
	slices.SortStableFunc(order, func(a, b FileChange) int { return cmp.Compare(rank(a), rank(b)) })
	for _, file := range order {
		if err := file.write(); err != nil {
			return err
		}
	}
	return nil
}

// write replaces the file the way Git does: through its lock file, which keeps
// other Git programs out, and in one step. A link, as dotfile managers make,
// stays a link.
func (file FileChange) write() error {
	path := file.Path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	lock := path + ".lock"
	handle, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if errors.Is(err, fs.ErrExist) {
		return ErrLocked
	}
	if err != nil {
		return err
	}
	fail := func(err error) error {
		_ = handle.Close()
		_ = os.Remove(lock)
		return err
	}
	if now, err := os.ReadFile(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail(err)
	} else if !bytes.Equal(now, file.Before) {
		return fail(ErrChanged)
	}
	if file.Remove {
		err := os.Remove(path)
		return cmp.Or(err, fail(nil))
	}
	if _, err := handle.Write(file.After); err != nil {
		return fail(err)
	}
	if err := cmp.Or(handle.Sync(), handle.Close()); err != nil {
		return fail(err)
	}
	if err := os.Rename(lock, path); err != nil {
		return fail(err)
	}
	return nil
}

// ByFile finds the identity a setting came from.
func (set Set) ByFile(file string) (Identity, bool) {
	for _, identity := range set.Identities {
		if file != "" && samePath(identity.File, file) {
			return identity, true
		}
	}
	return Identity{}, false
}

// RuleFor is the rule that brings the identity into a repository.
func (identity Identity) RuleFor(gitDir string, remotes []string) (Rule, bool) {
	var best Rule
	for _, rule := range identity.Rules {
		if rule.Kind == Folder && underFolder(gitDir, expandPath(rule.Value, identity.File)) && len(rule.Value) > len(best.Value) {
			best = rule
		}
	}
	if best.Value != "" {
		return best, true
	}
	return identity.remoteRule(remotes)
}

func underFolder(path, folder string) bool {
	inside := func(path, folder string) bool {
		path, folder = filepath.ToSlash(path), strings.TrimSuffix(filepath.ToSlash(folder), "/")+"/"
		if foldsCase() {
			path, folder = strings.ToLower(path), strings.ToLower(folder)
		}
		return strings.HasPrefix(path, folder)
	}
	if inside(path, folder) {
		return true
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	realFolder, err := filepath.EvalSymlinks(folder)
	return err == nil && inside(realPath, realFolder)
}

// remoteRule is the most exact rule that covers one of the remotes.
func (identity Identity) remoteRule(remotes []string) (Rule, bool) {
	var best Rule
	for _, rule := range identity.Rules {
		if rule.Kind != Remote || len(rule.Value) <= len(best.Value) {
			continue
		}
		wanted := withoutPort(rule.Value)
		for _, remote := range remotes {
			server := remoteAddress(remote)
			if server != "" && (strings.HasSuffix(wanted, "/") && strings.HasPrefix(server, wanted) || strings.HasPrefix(server, wanted+"/")) {
				best = rule
			}
		}
	}
	return best, best.Value != ""
}

var remoteURL = regexp.MustCompile(`^(?:(?:ssh|git|https?)://)?(?:[^@/]+@)?([^/:]+)(?::\d+)?[:/]+(.+)$`)

// remoteAddress is a remote as server/path, empty for a folder.
func remoteAddress(remote string) string {
	if strings.HasPrefix(remote, "/") || strings.HasPrefix(remote, ".") || strings.HasPrefix(remote, "file:") || filepath.IsAbs(remote) {
		return ""
	}
	match := remoteURL.FindStringSubmatch(remote)
	if match == nil {
		return ""
	}
	return strings.ToLower(match[1]) + "/" + match[2]
}

// Server is the server a remote is on, for telling the user.
func Server(remotes []string) string {
	for _, remote := range remotes {
		if host, _, _ := strings.Cut(remoteAddress(remote), "/"); host != "" {
			return host
		}
	}
	return ""
}

// Mismatch looks at who a repository commits as and where it pushes. It reports
// the identity meant for that server when the author is another one. An author
// whose identity is for other servers is reported too, with no identity to
// propose: found is then empty.
func (set Set) Mismatch(email string, remotes []string) (found Identity, mismatch bool) {
	if email == "" || Server(remotes) == "" {
		return Identity{}, false
	}
	longest := 0
	for _, identity := range set.Identities {
		rule, ok := identity.remoteRule(remotes)
		if !ok || len(rule.Value) < longest {
			continue
		}
		// With remotes on two servers, either one's identity is right.
		if len(rule.Value) > longest || strings.EqualFold(identity.Email, email) {
			found, longest = identity, len(rule.Value)
		}
	}
	if longest > 0 {
		if strings.EqualFold(found.Email, email) {
			return Identity{}, false
		}
		return found, true
	}
	elsewhere := false
	for _, identity := range set.Identities {
		if !strings.EqualFold(identity.Email, email) {
			continue
		}
		// The default is meant for anywhere, and so is a folder's.
		if identity.Default || !slices.ContainsFunc(identity.Rules, func(rule Rule) bool { return rule.Kind == Remote }) {
			return Identity{}, false
		}
		elsewhere = true
	}
	return Identity{}, elsewhere
}
