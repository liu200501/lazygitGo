package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SignatureStatus is what Git makes of a commit's signature.
type SignatureStatus string

const (
	// SignatureNone is a commit nobody signed.
	SignatureNone SignatureStatus = ""
	// SignatureGood is a valid signature by a key this machine trusts.
	SignatureGood SignatureStatus = "good"
	// SignatureUntrusted is a valid signature by a key nothing here vouches for.
	SignatureUntrusted SignatureStatus = "untrusted"
	// SignatureExpired and SignatureKeyExpired are valid ones that ran out.
	SignatureExpired    SignatureStatus = "expired"
	SignatureKeyExpired SignatureStatus = "key-expired"
	// SignatureRevoked is a valid one by a key its owner withdrew.
	SignatureRevoked SignatureStatus = "revoked"
	// SignatureBad does not match the commit: it was changed after signing.
	SignatureBad SignatureStatus = "bad"
	// SignatureUnchecked is one this machine cannot check, as for a key it
	// does not have. It says nothing against the commit.
	SignatureUnchecked SignatureStatus = "unchecked"
)

// Kinds of signature, by how the commit writes it.
const (
	SignatureOpenPGP = "GPG"
	SignatureSSH     = "SSH"
	SignatureX509    = "X.509"
)

// CommitSignature is a commit's signature and what checking it said.
type CommitSignature struct {
	Status SignatureStatus
	// Kind is SignatureOpenPGP, SignatureSSH or SignatureX509, empty for none.
	Kind string
	// Signer is the name on the key, Key its short id and Fingerprint the whole
	// one. Each is empty where Git could not tell.
	Signer, Key, Fingerprint string
	// NoAllowedSigners says Git has no list of trusted SSH keys to check with.
	NoAllowedSigners bool
}

// signatureCheckLimit bounds a check: gpg may ask a key server.
const signatureCheckLimit = 15 * time.Second

const signatureMark = "lazygitgo-signature"

// CommitSignature reads whether a commit is signed and, only if it is, has Git
// check the signature with this machine's keys.
func (s *gitSession) CommitSignature(ctx context.Context, commit Commit) (CommitSignature, error) {
	ctx, cancel := context.WithTimeout(ctx, signatureCheckLimit)
	defer cancel()
	read := func(args ...string) (string, error) {
		command, err := s.commandContext(ctx, append([]string{"git"}, args...))
		if err != nil {
			return "", err
		}
		return s.runWithOutputContext(ctx, command.DontLog())
	}
	object, err := read("cat-file", "commit", commit.Hash)
	if err != nil {
		return CommitSignature{}, fmt.Errorf("read commit signature: %w", err)
	}
	kind := signatureKind(object)
	if kind == "" {
		return CommitSignature{}, nil
	}
	signature := CommitSignature{Status: SignatureUnchecked, Kind: kind}
	output, err := read("log", "-1", "--no-walk", "--no-show-signature", "--no-color",
		"--format="+signatureMark+"%x1f%G?%x1f%GS%x1f%GK%x1f%GF", commit.Hash)
	if err != nil {
		// It is signed whatever became of the check. Only a caller that went
		// away gets no answer.
		if errors.Is(err, context.Canceled) {
			return CommitSignature{}, err
		}
		return signature, nil
	}
	return checkedSignature(signature, output), nil
}

// signatureKind reads the kind of signature from a raw commit's headers, which
// end at the first empty line; the message may quote a signature of its own.
func signatureKind(object string) string {
	headers, _, _ := strings.Cut(object, "\n\n")
	for _, line := range strings.Split(headers, "\n") {
		name, value, _ := strings.Cut(line, " ")
		if name != "gpgsig" && name != "gpgsig-sha256" {
			continue
		}
		switch {
		case strings.Contains(value, "BEGIN SSH SIGNATURE"):
			return SignatureSSH
		case strings.Contains(value, "BEGIN SIGNED MESSAGE"):
			return SignatureX509
		}
		return SignatureOpenPGP
	}
	return ""
}

// checkedSignature adds Git's verdict, found by its mark: what gpg or
// ssh-keygen say may stand around it.
func checkedSignature(signature CommitSignature, output string) CommitSignature {
	at := strings.LastIndex(output, signatureMark+"\x1f")
	if at < 0 {
		return signature
	}
	line, _, _ := strings.Cut(output[at:], "\n")
	fields := strings.Split(strings.TrimRight(line, "\r"), "\x1f")
	if len(fields) != 5 {
		return signature
	}
	signature.Signer, signature.Key, signature.Fingerprint = fields[2], fields[3], fields[4]
	switch fields[1] {
	case "G":
		signature.Status = SignatureGood
	case "U":
		signature.Status = SignatureUntrusted
	case "X":
		signature.Status = SignatureExpired
	case "Y":
		signature.Status = SignatureKeyExpired
	case "R":
		signature.Status = SignatureRevoked
	case "B":
		signature.Status = SignatureBad
	case "N":
		// Git calls a signed commit unsigned when it has no list of SSH keys.
		signature.NoAllowedSigners = signature.Kind == SignatureSSH
	}
	return signature
}
