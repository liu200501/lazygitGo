// Package sshkeys lists, makes and tries the user's SSH keys, so that somebody who
// has never used one can set it up without a terminal.
package sshkeys

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// Key is a key pair in the user's .ssh folder.
type Key struct {
	// Path is the private key, and Public the line to give to a server.
	Path, Public string
	// Type is what it is, such as ed25519, and Comment what its owner wrote.
	Type, Comment, Fingerprint string
	// Found says ssh tries the key by itself. Another needs an identity that
	// names it.
	Found bool
	// Configured says ssh's own configuration names the key, for some hosts.
	Configured bool
	// Added says the user put it in the list, from wherever it is.
	Added bool
	// Missing says there is no such file now, as with a drive taken out.
	Missing bool
}

// Name is the file's name.
func (k Key) Name() string { return filepath.Base(k.Path) }

var (
	ErrName   = errors.New("Use letters, digits, dots, dashes and underscores for the file name")
	ErrExists = errors.New("A key with this name already exists")
	ErrNotKey = errors.New("This is not a private SSH key")
	ErrPuTTY  = errors.New("This is a PuTTY key. Convert it with PuTTYgen first: Conversions, Export OpenSSH key")
)

// standard are the names ssh tries when nothing else is configured.
var standard = []string{"id_ed25519", "id_rsa", "id_ecdsa", "id_ed25519_sk", "id_ecdsa_sk", "id_dsa"}

// Directory is the user's .ssh folder.
func Directory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh"), nil
}

// List gives the keys that have both halves, those ssh finds by itself first. No
// folder is no keys.
func List(directory string) ([]Key, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var keys []Key
	for _, item := range entries {
		name, ok := strings.CutSuffix(item.Name(), ".pub")
		if !ok || item.IsDir() {
			continue
		}
		path := filepath.Join(directory, name)
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		info, err := os.Stat(path + ".pub")
		if err != nil || info.Size() > 64<<10 {
			continue
		}
		data, err := os.ReadFile(path + ".pub")
		if err != nil {
			continue
		}
		public, comment, _, _, err := ssh.ParseAuthorizedKey(data)
		if err != nil {
			continue
		}
		keys = append(keys, describe(path, public, comment))
	}
	slices.SortStableFunc(keys, func(a, b Key) int { return cmp.Compare(rank(a), rank(b)) })
	return keys, nil
}

// Read reads the key at a path anywhere: the private half, or the public one with
// the private beside it. A private key alone tells its public half itself, as
// far as its format allows without the passphrase.
func Read(path string) (Key, error) {
	path = filepath.Clean(path)
	path = strings.TrimSuffix(path, ".pub")
	info, err := os.Stat(path)
	if err != nil {
		return Key{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return Key{}, ErrNotKey
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Key{}, err
	}
	if strings.HasPrefix(string(data), "PuTTY-User-Key-File-") {
		return Key{}, ErrPuTTY
	}
	if block, _ := pem.Decode(data); block == nil || !strings.HasSuffix(block.Type, "PRIVATE KEY") {
		return Key{}, ErrNotKey
	}
	if data, err := os.ReadFile(path + ".pub"); err == nil {
		if public, comment, _, _, err := ssh.ParseAuthorizedKey(data); err == nil {
			return describe(path, public, comment), nil
		}
	}
	signer, err := ssh.ParsePrivateKey(data)
	if err == nil {
		return describe(path, signer.PublicKey(), ""), nil
	}
	var locked *ssh.PassphraseMissingError
	if !errors.As(err, &locked) {
		return Key{}, ErrNotKey
	}
	if locked.PublicKey == nil {
		// An old format hides the public half too. The key still works.
		return Key{Path: path}, nil
	}
	return describe(path, locked.PublicKey, ""), nil
}

// Gather is List with the keys kept elsewhere: those the configuration of ssh
// names, those of identities, and those the user added. A key is there once.
func Gather(directory string, identities, added []string) ([]Key, error) {
	keys, err := List(directory)
	put := func(paths []string, mark func(*Key)) {
		for _, path := range paths {
			i := slices.IndexFunc(keys, func(key Key) bool { return SameFile(key.Path, path) })
			if i < 0 {
				key, err := Read(path)
				if err != nil {
					key = Key{Path: filepath.Clean(path), Missing: true}
				}
				key.Found = false
				keys, i = append(keys, key), len(keys)
			}
			mark(&keys[i])
		}
	}
	put(configured(directory), func(key *Key) { key.Configured = true })
	// Those come by themselves, so one that is gone is of no interest.
	put(identities, func(*Key) {})
	keys = slices.DeleteFunc(keys, func(key Key) bool { return key.Missing })
	put(added, func(key *Key) { key.Added = true })
	return keys, err
}

// SameFile says whether two paths lead to one file.
func SameFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	left, err := os.Stat(a)
	if err != nil {
		return false
	}
	right, err := os.Stat(b)
	return err == nil && os.SameFile(left, right)
}

var identityFile = regexp.MustCompile(`(?im)^[ \t]*IdentityFile(?:[ \t]+|[ \t]*=[ \t]*)"?([^"\r\n]+?)"?[ \t]*\r?$`)

// configured are the keys the user's ssh configuration names by a plain path.
func configured(directory string) []string {
	data, err := os.ReadFile(filepath.Join(directory, "config"))
	if err != nil {
		return nil
	}
	var paths []string
	for _, match := range identityFile.FindAllStringSubmatch(string(data), -1) {
		path := match[1]
		if rest, ok := strings.CutPrefix(path, "%d"); ok {
			path = "~" + rest
		}
		if rest, ok := strings.CutPrefix(path, "~"); ok {
			path = filepath.Join(filepath.Dir(directory), rest)
		}
		if filepath.IsAbs(path) && !strings.Contains(path, "%") {
			paths = append(paths, path)
		}
	}
	return paths
}

func rank(k Key) int {
	if i := slices.Index(standard, k.Name()); i >= 0 {
		return i
	}
	return len(standard)
}

func describe(path string, public ssh.PublicKey, comment string) Key {
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(public)))
	if comment != "" {
		line += " " + comment
	}
	return Key{Path: path, Public: line, Comment: comment, Fingerprint: ssh.FingerprintSHA256(public),
		Type:  strings.TrimPrefix(strings.TrimPrefix(public.Type(), "ssh-"), "ecdsa-sha2-"),
		Found: slices.Contains(standard, filepath.Base(path))}
}

var fileName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

// Generate makes an ed25519 key. It never replaces a file. The passphrase stays in
// this process: it is on no command line.
func Generate(directory, name, comment, passphrase string) (Key, error) {
	name = strings.TrimSpace(name)
	if !fileName.MatchString(name) || strings.HasSuffix(name, ".pub") || strings.HasSuffix(name, ".") ||
		slices.Contains([]string{"config", "known_hosts", "authorized_keys"}, strings.ToLower(name)) {
		return Key{}, ErrName
	}
	comment = strings.Join(strings.Fields(comment), " ")
	path := filepath.Join(directory, name)
	for _, file := range []string{path, path + ".pub"} {
		if _, err := os.Lstat(file); err == nil {
			return Key{}, ErrExists
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Key{}, err
		}
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Key{}, err
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(private, comment)
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(private, comment, []byte(passphrase))
	}
	if err != nil {
		return Key{}, err
	}
	half, err := ssh.NewPublicKey(public)
	if err != nil {
		return Key{}, err
	}
	key := describe(path, half, comment)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return Key{}, err
	}
	if err := create(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return Key{}, err
	}
	if err := create(path+".pub", []byte(key.Public+"\n"), 0o644); err != nil {
		// Half a pair would take the name and be of no use.
		_ = os.Remove(path)
		return Key{}, err
	}
	return key, nil
}

func create(path string, data []byte, mode fs.FileMode) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if errors.Is(err, fs.ErrExist) {
		return ErrExists
	}
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err = cmp.Or(err, file.Sync(), file.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}

// Outcome is how a try ended.
type Outcome int

const (
	// Connected: the server knows the key.
	Connected Outcome = iota
	// UnknownHost: this computer has never talked to the server. Its fingerprint
	// is for the user to compare.
	UnknownHost
	// ChangedHost: the server is not the one known by that name.
	ChangedHost
	// Refused: the server does not know the key.
	Refused
	// Locked: the key has a passphrase and no agent holds it.
	Locked
	// Exposed: ssh does not touch a key that others can read.
	Exposed
	// Unreachable: no answer.
	Unreachable
	// NoSSH: there is no ssh program.
	NoSSH
	// Failed: anything else, in the words of ssh.
	Failed
)

// Result is what a try found.
type Result struct {
	Outcome     Outcome
	Fingerprint string
	// Account is the name the server greets with, when it tells.
	Account string
	Detail  string
}

var host = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)

// ValidHost says whether a server's name can be handed to ssh.
func ValidHost(name string) bool { return host.MatchString(name) }

// Program is the ssh Git runs: on Windows the one that comes with Git, which has a
// known_hosts of the same place but looks for its agent elsewhere.
func Program() (string, error) {
	if runtime.GOOS == "windows" {
		if git, err := exec.LookPath("git"); err == nil {
			for _, up := range []string{"..", filepath.Join("..", "..")} {
				bundled := filepath.Join(filepath.Dir(git), up, "usr", "bin", "ssh.exe")
				if _, err := os.Stat(bundled); err == nil {
					return bundled, nil
				}
			}
		}
	}
	return exec.LookPath("ssh")
}

// Try signs in to a Git server with the key, or with those ssh finds when it is
// empty. A server not seen before is only taken when trust is the fingerprint the
// user was shown.
func Try(ctx context.Context, server, key, trust string) Result {
	if !ValidHost(server) {
		return Result{Outcome: Failed, Detail: "invalid server name"}
	}
	program, err := Program()
	if err != nil {
		return Result{Outcome: NoSSH}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	run := func(checking string) Result {
		arguments := []string{"-v", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=12", "-o", "StrictHostKeyChecking=" + checking}
		if key != "" {
			arguments = append(arguments, "-i", key, "-o", "IdentitiesOnly=yes")
		}
		command := executil.CommandContext(ctx, program, append(arguments, "git@"+server)...)
		command.Env = append(os.Environ(), "LC_ALL=C")
		command.WaitDelay = time.Second
		output, err := command.CombinedOutput()
		if ctx.Err() != nil {
			return Result{Outcome: Unreachable}
		}
		return ReadLog(string(output), err)
	}
	result := run("yes")
	if result.Outcome == UnknownHost && trust != "" && result.Fingerprint == trust {
		result = run("accept-new")
	}
	return result
}

var (
	hostKey  = regexp.MustCompile(`(?m)^debug1: Server host key: \S+ (SHA256:\S+)`)
	greeting = regexp.MustCompile(`(?m)(?:^Hi |^Welcome to GitLab, @|^logged in as |^Hi there, )([^\s!,.]+(?:\.[^\s!,.]+)*)`)
)

// ReadLog makes sense of what ssh -v says. A Git server signs the user in, greets and
// closes, so a good end has a failure's exit code.
func ReadLog(output string, err error) Result {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	var result Result
	if match := hostKey.FindStringSubmatch(output); match != nil {
		result.Fingerprint = match[1]
	}
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(output, part) })
	}
	switch {
	case err == nil, has("\nAuthenticated to ", "debug1: Authentication succeeded"):
		if match := greeting.FindStringSubmatch(output); match != nil {
			result.Account = match[1]
		}
		return result
	case has("REMOTE HOST IDENTIFICATION HAS CHANGED"):
		result.Outcome = ChangedHost
	case has("Host key verification failed", "host key is known for"):
		result.Outcome = UnknownHost
	case has("UNPROTECTED PRIVATE KEY FILE"):
		result.Outcome = Exposed
	case has("Permission denied (", "Too many authentication failures"):
		result.Outcome = Refused
		// The server took the key, and ssh then could not open it.
		if has("Server accepts key") {
			result.Outcome = Locked
		}
	case has("Could not resolve hostname", "Connection timed out", "Connection refused", "No route to host", "Network is unreachable",
		"Operation timed out", "Connection closed by", "Connection reset by"):
		result.Outcome = Unreachable
	default:
		result.Outcome = Failed
	}
	var words []string
	for line := range strings.Lines(output) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "debug1:") && !strings.HasPrefix(line, "OpenSSH_") {
			words = append(words, line)
		}
	}
	result.Detail = strings.Join(words[max(0, len(words)-3):], "\n")
	return result
}
