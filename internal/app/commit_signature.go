package app

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitSigner reads a commit's signature. It is optional, so that sessions
// without it show no badge.
type commitSigner interface {
	CommitSignature(context.Context, repository.Commit) (repository.CommitSignature, error)
}

// commitSignatureState holds the signatures read so far. A signature belongs to
// its commit, but the keys that judge it can change, so an action or a reopened
// repository has them read again.
type commitSignatureState struct {
	known      map[string]repository.CommitSignature
	generation uint64
	reading    string
	cancel     context.CancelFunc
	serial     uint64
}

const commitSignatureCache = 256

// requestCommitSignature reads the signature of the commit on screen, one at a
// time: choosing another commit gives up the last one's.
func (a *app) requestCommitSignature(commit repository.Commit) {
	state := &a.commitSignatures
	signer, ok := a.session.(commitSigner)
	if !ok || commit.Hash == "" || commit.IsInternalRecoveryMetadata() {
		return
	}
	if state.known == nil || state.generation != a.generation || len(state.known) >= commitSignatureCache {
		state.known, state.generation = map[string]repository.CommitSignature{}, a.generation
		state.reading = ""
	}
	if _, known := state.known[commit.Hash]; known || state.reading == commit.Hash {
		return
	}
	if state.cancel != nil {
		state.cancel()
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.serial++
	state.reading, state.cancel = commit.Hash, cancel
	serial, generation := state.serial, a.generation
	go func() {
		defer a.recoverBackground()
		defer cancel()
		signature, err := signer.CommitSignature(ctx, commit)
		// Asked here: by the time the update runs, the deferred cancel has.
		givenUp := ctx.Err() != nil
		a.updateChanged(func() bool {
			state := &a.commitSignatures
			if serial != state.serial {
				return false
			}
			state.reading, state.cancel = "", nil
			if generation != a.generation || givenUp {
				return a.commitDetailsVisible()
			}
			// A commit that could not be read says so elsewhere; it has no badge.
			if err != nil {
				signature = repository.CommitSignature{}
			}
			state.known[commit.Hash] = signature
			return signature != (repository.CommitSignature{})
		})
	}()
}

// signatureLook is how a signature shows: a word, what it means, and how much
// it should worry the reader.
func signatureLook(signature repository.CommitSignature) (label, meaning string, color s.Color) {
	switch signature.Status {
	case repository.SignatureGood:
		return "Verified", "The signature is valid and its key is trusted on this computer.", s.Palette.Success
	case repository.SignatureUntrusted:
		return "Unknown signer", "The signature is valid, but nothing on this computer says whose key it is.", s.Palette.Warning
	case repository.SignatureExpired:
		return "Signature expired", "The signature is valid, but has passed its expiry date.", s.Palette.Warning
	case repository.SignatureKeyExpired:
		return "Key expired", "The signature is valid, but the key has expired since.", s.Palette.Warning
	case repository.SignatureRevoked:
		return "Key revoked", "The signature is valid, but the owner has revoked the key.", s.Palette.Danger
	case repository.SignatureBad:
		return "Bad signature", "The signature does not match the commit. It may have been changed after it was signed.", s.Palette.Danger
	}
	if signature.NoAllowedSigners {
		return "Signed", "Git cannot check SSH signatures until gpg.ssh.allowedSignersFile names a file of trusted keys.", s.Palette.TextMuted
	}
	return "Signed", "It could not be checked on this computer. Usually the signer's public key is missing.", s.Palette.TextMuted
}

// commitSignaturePill says whether a commit's signature holds. An unsigned
// commit, which most are, has none.
func commitSignaturePill(signature repository.CommitSignature) {
	if signature.Status == repository.SignatureNone {
		return
	}
	label, meaning, color := signatureLook(signature)
	// The anchor is no larger than the pill, so the tooltip is the pill's own.
	anchor := ui.Row().Style(s.NoShrink(true)).Label(tr(label))
	anchor.Children(func() { pill(tr(label), color, lockIcon) })
	tip := richTip{Title: trf("%s signature", signature.Kind), Body: tr(meaning)}
	if signature.Signer != "" {
		tip.Mono = append(tip.Mono, signature.Signer)
	}
	if key := signature.Fingerprint; key != "" {
		tip.Mono = append(tip.Mono, key)
	} else if signature.Key != "" {
		tip.Mono = append(tip.Mono, signature.Key)
	}
	richTooltip(anchor, tip)
}
