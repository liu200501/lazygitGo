package sshkeys

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestGenerateMakesAPairThatIsListed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".ssh")
	if keys, err := List(dir); err != nil || len(keys) != 0 {
		t.Fatalf("no folder gives %v, %v", keys, err)
	}
	plain, err := Generate(dir, "id_work", "ada@work.com\nssh-rsa AAAA", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain.Public, "\n") || plain.Found || plain.Type != "ed25519" {
		t.Fatalf("key = %+v", plain)
	}
	locked, err := Generate(dir, "id_ed25519", "ada@home.org", "open sesame")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(locked.Path)
	if err != nil {
		t.Fatal(err)
	}
	var missing *ssh.PassphraseMissingError
	if _, err := ssh.ParsePrivateKey(data); !errors.As(err, &missing) {
		t.Fatalf("the passphrase does not protect the key: %v", err)
	}
	signer, err := ssh.ParsePrivateKeyWithPassphrase(data, []byte("open sesame"))
	if err != nil || ssh.FingerprintSHA256(signer.PublicKey()) != locked.Fingerprint {
		t.Fatalf("the halves differ: %v", err)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(locked.Path); info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v", info.Mode())
		}
	}
	keys, err := List(dir)
	if err != nil || len(keys) != 2 || keys[0].Name() != "id_ed25519" || !keys[0].Found || keys[1].Comment != "ada@work.com ssh-rsa AAAA" {
		t.Fatalf("keys = %+v, %v", keys, err)
	}
}

func TestGenerateNeverReplacesAFile(t *testing.T) {
	dir := t.TempDir()
	for _, taken := range []string{"id_a", "id_b.pub"} {
		if err := os.WriteFile(filepath.Join(dir, taken), []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"id_a", "id_b"} {
		if _, err := Generate(dir, name, "", ""); !errors.Is(err, ErrExists) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"", "../up", "a/b", `a\b`, "-oProxyCommand=x", "config", "known_hosts", "x.pub", "x."} {
		if _, err := Generate(dir, name, "", ""); !errors.Is(err, ErrName) {
			t.Errorf("%q: %v", name, err)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("files were left: %v", entries)
	}
}

func TestReadUnderstandsSSH(t *testing.T) {
	failed := errors.New("exit status 1")
	seen := "debug1: Server host key: ssh-ed25519 SHA256:abc\n"
	for name, test := range map[string]struct {
		output  string
		want    Outcome
		account string
	}{
		"github": {seen + "Authenticated to github.com ([1.2.3.4]:22) using \"publickey\".\nHi ada! You've successfully authenticated, but GitHub does not provide shell access.\n", Connected, "ada"},
		"gitlab": {seen + "Authenticated to gitlab.com ([1.2.3.4]:22).\r\nWelcome to GitLab, @ada.l!\r\n", Connected, "ada.l"},
		"new":    {seen + "No ED25519 host key is known for github.com and you have requested strict checking.\nHost key verification failed.\n", UnknownHost, ""},
		"changed": {seen + "@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\nHost key verification failed.\n",
			ChangedHost, ""},
		"refused": {seen + "git@github.com: Permission denied (publickey).\n", Refused, ""},
		"locked":  {seen + "debug1: Server accepts key: /home/ada/.ssh/id_ed25519\ngit@github.com: Permission denied (publickey).\n", Locked, ""},
		"exposed": {seen + "@         WARNING: UNPROTECTED PRIVATE KEY FILE!          @\ngit@github.com: Permission denied (publickey).\n", Exposed, ""},
		"offline": {"ssh: Could not resolve hostname github.com: Name or service not known\n", Unreachable, ""},
		"other":   {"Bad configuration option: x\n", Failed, ""},
	} {
		got := ReadLog(test.output, failed)
		if got.Outcome != test.want || got.Account != test.account {
			t.Errorf("%s = %+v", name, got)
		}
		if strings.Contains(got.Detail, "debug1") {
			t.Errorf("%s tells the user %q", name, got.Detail)
		}
	}
}

func TestReadTakesAKeyFromAnywhere(t *testing.T) {
	dir := t.TempDir()
	for _, passphrase := range []string{"", "secret"} {
		made, err := Generate(dir, "k"+passphrase, "", passphrase)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := Read(made.Path + ".pub"); err != nil || got != made {
			t.Fatalf("by its public half: %+v, %v", got, err)
		}
		if err := os.Remove(made.Path + ".pub"); err != nil {
			t.Fatal(err)
		}
		if got, err := Read(made.Path); err != nil || got.Public != made.Public {
			t.Fatalf("the private half alone: %+v, %v", got, err)
		}
	}
	for text, want := range map[string]error{"hello": ErrNotKey, "PuTTY-User-Key-File-3: ssh-ed25519\n": ErrPuTTY,
		"-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n": ErrNotKey} {
		path := filepath.Join(dir, "other")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(path); !errors.Is(err, want) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestGatherHasEachKeyOnce(t *testing.T) {
	home, away := t.TempDir(), t.TempDir()
	dir := filepath.Join(home, ".ssh")
	make := func(folder, name string) string {
		key, err := Generate(folder, name, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return key.Path
	}
	own, work, usb := make(dir, "id_ed25519"), make(filepath.Join(home, "keys"), "work"), make(away, "usb")
	config := "Host work\n  identityfile \"~/keys/work\"\n  IdentityFile=~/.ssh/id_ed25519\n  IdentityFile ~/gone\n  IdentityFile ~/.ssh/%h\n"
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(away, "gone")
	keys, err := Gather(dir, []string{work, filepath.Join(away, "old")}, []string{usb, own, gone})
	if err != nil || len(keys) != 4 {
		t.Fatalf("keys = %+v, %v", keys, err)
	}
	if k := keys[0]; k.Path != own || !k.Found || !k.Configured || !k.Added {
		t.Errorf("own = %+v", k)
	}
	if k := keys[1]; k.Path != work || !k.Configured || k.Added || k.Found {
		t.Errorf("work = %+v", k)
	}
	if k := keys[2]; k.Path != usb || !k.Added || k.Missing {
		t.Errorf("usb = %+v", k)
	}
	if k := keys[3]; k.Path != gone || !k.Missing {
		t.Errorf("gone = %+v", k)
	}
}

func TestValidHostKeepsOptionsOut(t *testing.T) {
	for name, want := range map[string]bool{"github.com": true, "git-1.example.org": true, "localhost": true,
		"": false, "-oProxyCommand=x": false, "a b": false, "a/b": false, "host:22": false} {
		if ValidHost(name) != want {
			t.Errorf("ValidHost(%q) = %v", name, !want)
		}
	}
}
