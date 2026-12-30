package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitSignatureWithSSHKeys(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen is not installed")
	}
	dir, session := newHistoryEditingSession(t)
	keys := t.TempDir()
	key := filepath.Join(keys, "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key, "-C", "signer").CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}
	allowed := filepath.Join(keys, "allowed")
	read := func(revision string) CommitSignature {
		t.Helper()
		hash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", revision))
		signature, err := session.(interface {
			CommitSignature(context.Context, Commit) (CommitSignature, error)
		}).CommitSignature(context.Background(), Commit{Hash: hash})
		if err != nil {
			t.Fatal(err)
		}
		return signature
	}
	// A message that quotes a signature does not make a signed commit.
	writeHistoryCommit(t, dir, "plain.txt", "1\n", "plain\n\ngpgsig -----BEGIN SSH SIGNATURE-----")
	if got := read("HEAD"); got != (CommitSignature{}) {
		t.Fatalf("unsigned commit = %+v", got)
	}

	runGit(t, dir, "config", "gpg.format", "ssh")
	runGit(t, dir, "config", "user.signingkey", key+".pub")
	runGit(t, dir, "commit", "--allow-empty", "-S", "-m", "signed")
	if got := read("HEAD"); got.Status != SignatureUnchecked || got.Kind != SignatureSSH || !got.NoAllowedSigners {
		t.Fatalf("without a list of signers = %+v", got)
	}

	if err := os.WriteFile(allowed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "config", "gpg.ssh.allowedSignersFile", allowed)
	if got := read("HEAD"); got.Status != SignatureUntrusted || !strings.HasPrefix(got.Fingerprint, "SHA256:") {
		t.Fatalf("a key not on the list = %+v", got)
	}

	public, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(allowed, append([]byte("signer@example.com "), public...), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := read("HEAD"); got.Status != SignatureGood || got.Signer != "signer@example.com" {
		t.Fatalf("a listed key = %+v", got)
	}

	// The same signature over another message no longer fits.
	object := gitOutput(t, dir, "cat-file", "commit", "HEAD")
	changed := filepath.Join(keys, "changed")
	if err := os.WriteFile(changed, []byte(strings.Replace(object, "\n\nsigned", "\n\nforged", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	forged := strings.TrimSpace(gitOutput(t, dir, "hash-object", "-t", "commit", "-w", changed))
	if got := read(forged); got.Status != SignatureBad {
		t.Fatalf("a changed commit = %+v", got)
	}
}

func TestCheckedSignatureReadsEveryVerdict(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]SignatureStatus{
		"G": SignatureGood, "U": SignatureUntrusted, "X": SignatureExpired, "Y": SignatureKeyExpired,
		"R": SignatureRevoked, "B": SignatureBad, "E": SignatureUnchecked, "N": SignatureUnchecked,
	} {
		output := "gpg: a note\n" + signatureMark + "\x1f" + code + "\x1fAda <ada@example.com>\x1fABCD\x1f0123ABCD\n"
		got := checkedSignature(CommitSignature{Status: SignatureUnchecked, Kind: SignatureOpenPGP}, output)
		if got.Status != want || got.Signer != "Ada <ada@example.com>" || got.Key != "ABCD" || got.Fingerprint != "0123ABCD" || got.NoAllowedSigners {
			t.Errorf("%s = %+v, want %s", code, got, want)
		}
	}
	for object, want := range map[string]string{
		"tree 1\ngpgsig -----BEGIN PGP SIGNATURE-----\n\nsubject":    SignatureOpenPGP,
		"tree 1\ngpgsig -----BEGIN SIGNED MESSAGE-----\n\nsubject":   SignatureX509,
		"tree 1\ngpgsig-sha256 -----BEGIN SSH SIGNATURE-----\n\nsub": SignatureSSH,
		"tree 1\nauthor A\n\nsubject":                                "",
	} {
		if got := signatureKind(object); got != want {
			t.Errorf("signatureKind(%q) = %q, want %q", object, got, want)
		}
	}
}
