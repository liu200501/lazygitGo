package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// loadGitIdentities reads the identities of this machine's Git configuration.
// Tests replace it: they must not depend on the developer's own.
var loadGitIdentities = gitidentity.Load

// gitIdentityState is the identities of this machine and the dialogs on them.
type gitIdentityState struct {
	set    gitidentity.Set
	loaded bool
	err    string
	token  uint64

	// warning is what the commit box says of the author, judged when either the
	// author or the identities were read.
	warning identityWarning

	// open shows who this repository commits as.
	open bool

	formOpen bool
	busy     bool
	draft    gitidentity.Identity
	// ruleKind and ruleText are the rule being typed.
	ruleKind  gitidentity.RuleKind
	ruleText  string
	formError string
}

type identityWarningKind int

const (
	identityFine identityWarningKind = iota
	// identityMissing is a repository without a name or an email.
	identityMissing
	// identityWrong is an author whose identity is not the one for the server.
	identityWrong
)

type identityWarning struct {
	kind identityWarningKind
	// email is the author's, and server where the repository's remote is.
	email, server string
	// better is the identity meant for that server, when there is one.
	better    gitidentity.Identity
	hasBetter bool
}

// authorSession is a repository that says where its author comes from and can
// have one of its own.
type authorSession interface {
	AuthorSource(context.Context) (repository.AuthorSource, error)
	SetRepositoryAuthor(ctx context.Context, name, email, signingKey, signingFormat string) error
	ClearRepositoryAuthor(context.Context) error
	AcceptAuthor(ctx context.Context, email string) error
}

// refreshGitIdentities rereads the identities off the UI thread. The old ones
// stay until the new ones are in.
func (a *app) refreshGitIdentities() {
	state := &a.identity
	state.token++
	token := state.token
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		set, err := loadGitIdentities(ctx)
		a.update(func() {
			if token != a.identity.token {
				return
			}
			a.identity.loaded = true
			a.identity.err = ""
			if err != nil {
				a.identity.err = safeError(err)
				return
			}
			a.identity.set = set
			a.judgeIdentity()
		})
	}()
}

// judgeIdentity decides whether the commit box has something to say.
func (a *app) judgeIdentity() {
	a.identity.warning = identityWarning{}
	source := a.userBanner.source
	if !a.userBanner.read || a.jjMode() {
		return
	}
	if source.Name == "" || source.Email == "" {
		// The environment can name the author without any configuration.
		if os.Getenv("GIT_AUTHOR_EMAIL") == "" && os.Getenv("EMAIL") == "" {
			a.identity.warning = identityWarning{kind: identityMissing}
		}
		return
	}
	if strings.EqualFold(source.Accepted, source.Email) {
		return
	}
	better, wrong := a.identity.set.Mismatch(source.Email, source.Remotes)
	if wrong {
		a.identity.warning = identityWarning{kind: identityWrong, email: source.Email, server: gitidentity.Server(source.Remotes),
			better: better, hasBetter: better.Email != "" && better.Name != ""}
	}
}

// identityLabel names an identity in the interface's language.
func identityLabel(identity gitidentity.Identity) string {
	if identity.Default {
		return tr("Default")
	}
	return identity.Label
}

// identitySourceText says in words where the author comes from.
func (a *app) identitySourceText() string {
	source := a.userBanner.source
	switch source.Scope {
	case "":
		return ""
	case "local", "worktree":
		return tr("Set for this repository alone")
	case "system":
		return tr("From the Git configuration of the whole computer")
	case "command":
		return tr("Set by the environment lazygitGo was started from")
	}
	if _, elsewhere := a.gitMachine(); elsewhere {
		return tr("From the Git configuration on that machine")
	}
	identity, ok := a.identity.set.ByFile(source.File)
	if !ok {
		return trf("From %s", homeShortPath(source.File))
	}
	if identity.Default {
		return tr("Your default identity: no rule matches this repository")
	}
	if rule, ok := identity.RuleFor(source.GitDir, source.Remotes); ok {
		return trf("%s, by your rule for %s", identity.Label, rule.Value)
	}
	return trf("From %s", identity.Label)
}

func homeShortPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

func (a *app) openIdentity() {
	a.identity.open = true
	a.refreshGitIdentities()
}

func (a *app) manageIdentities() { a.openSettingsSection(settingsPageIdentities) }

// changeRepositoryAuthor runs one change of the repository's own author.
func (a *app) changeRepositoryAuthor(message string, change func(context.Context, authorSession) error) {
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
		author, ok := session.(authorSession)
		if !ok {
			return errors.New("this repository cannot have an author of its own")
		}
		return change(ctx, author)
	}, func() {
		a.identity.open = false
		a.loadUserIdentity()
	})
}

// useIdentityHere gives this repository the identity, whatever the rules say.
func (a *app) useIdentityHere(identity gitidentity.Identity) {
	key, format := identity.SigningKey, gitidentity.SigningFormat(identity.SigningKey)
	if _, elsewhere := a.gitMachine(); elsewhere {
		// The key is on this machine, not on that one.
		key, format = "", ""
	}
	a.changeRepositoryAuthor(trf("This repository commits as %s", identity.Email), func(ctx context.Context, session authorSession) error {
		return session.SetRepositoryAuthor(ctx, identity.Name, identity.Email, key, format)
	})
}

func (a *app) followIdentityRules() {
	a.changeRepositoryAuthor(tr("This repository follows your rules again"), func(ctx context.Context, session authorSession) error {
		return session.ClearRepositoryAuthor(ctx)
	})
}

// keepIdentity puts the warning away for this repository and this email.
func (a *app) keepIdentity() {
	email := a.userBanner.source.Email
	a.changeRepositoryAuthor("", func(ctx context.Context, session authorSession) error {
		return session.AcceptAuthor(ctx, email)
	})
}

func (a *app) openIdentityForm(identity gitidentity.Identity) {
	state := &a.identity
	identity.Rules = slices.Clone(identity.Rules)
	state.draft, state.formOpen, state.formError = identity, true, ""
	state.ruleKind, state.ruleText = gitidentity.Folder, ""
}

func (a *app) closeIdentityForm() { a.identity.formOpen = false }

// identityErrorText is an error in the interface's language when it is one of
// the package's own.
func identityErrorText(err error) string {
	for _, known := range []error{gitidentity.ErrFolder, gitidentity.ErrRemote, gitidentity.ErrIncomplete,
		gitidentity.ErrTaken, gitidentity.ErrSSHKey, gitidentity.ErrChanged, gitidentity.ErrLocked} {
		if errors.Is(err, known) {
			return tr(known.Error())
		}
	}
	return safeError(err)
}

// addTypedRule takes the rule out of the field into the draft. An empty field
// is nothing to add.
func (a *app) addTypedRule() bool {
	state := &a.identity
	state.formError = ""
	if strings.TrimSpace(state.ruleText) == "" {
		return true
	}
	rule, err := gitidentity.NewRule(state.ruleKind, state.ruleText)
	if err != nil {
		state.formError = identityErrorText(err)
		return false
	}
	if !slices.ContainsFunc(state.draft.Rules, func(known gitidentity.Rule) bool {
		return known.Kind == rule.Kind && known.Value == rule.Value
	}) {
		state.draft.Rules = append(state.draft.Rules, rule)
	}
	state.ruleText = ""
	return true
}

func (a *app) removeDraftRule(rule gitidentity.Rule) {
	a.identity.draft.Rules = slices.DeleteFunc(slices.Clone(a.identity.draft.Rules), func(known gitidentity.Rule) bool {
		return known.Kind == rule.Kind && known.Value == rule.Value
	})
}

func (a *app) chooseIdentityFolder() {
	options := mygo.OpenDialogOptions{
		Parent: a.window, Title: tr("Choose a folder for this identity"), ButtonLabel: tr("Choose folder"),
		Directory: true, CreateDirectories: true,
	}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.updateChanged(func() bool {
			if !a.identity.formOpen || err == nil && len(paths) == 0 {
				return false
			}
			if err != nil {
				a.identity.formError = safeError(err)
				return true
			}
			a.identity.ruleKind, a.identity.ruleText = gitidentity.Folder, paths[0]
			a.addTypedRule()
			return true
		})
	}()
}

// saveIdentity works out what saving would write and shows it first.
func (a *app) saveIdentity() {
	if a.identity.busy || !a.addTypedRule() {
		return
	}
	draft := a.identity.draft
	a.planIdentityChange("Save identity", "Save", false, func(ctx context.Context, set gitidentity.Set) (gitidentity.Change, error) {
		return set.Save(ctx, draft)
	})
}

func (a *app) deleteIdentity(identity gitidentity.Identity) {
	a.planIdentityChange("Delete identity", "Delete", true, func(ctx context.Context, set gitidentity.Set) (gitidentity.Change, error) {
		return set.Delete(ctx, identity)
	})
}

// planIdentityChange prepares a change off the UI thread, from identities read
// anew, and asks with the exact lines it writes.
func (a *app) planIdentityChange(title, confirm string, destructive bool,
	plan func(context.Context, gitidentity.Set) (gitidentity.Change, error)) {
	state := &a.identity
	if state.busy {
		return
	}
	state.busy, state.formError = true, ""
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		set, err := loadGitIdentities(ctx)
		var change gitidentity.Change
		if err == nil {
			change, err = plan(ctx, set)
		}
		a.update(func() {
			a.identity.busy = false
			switch {
			case err != nil:
				a.identityFailed(err)
			case len(change.Files) == 0:
				a.closeIdentityForm()
			default:
				a.askConfirm(confirmRequest{
					title: title, confirmLabel: confirm, destructive: destructive, icon: identityIcon,
					message: "This changes your Git configuration:",
					detail:  "A copy of each file as it is now is kept in lazygitGo's data folder.",
					fields:  func() { identityChangePreview(change) },
					run:     func() { a.applyIdentityChange(change) },
				})
			}
		})
	}()
}

func (a *app) identityFailed(err error) {
	if a.identity.formOpen {
		a.identity.formError = identityErrorText(err)
		return
	}
	a.notifyToast(appToast{kind: "error", title: tr("The Git configuration was not changed"), description: identityErrorText(err)})
}

func (a *app) applyIdentityChange(change gitidentity.Change) {
	backups := filepath.Join(a.dataDir(), "git-config-backups")
	a.identity.busy = true
	go func() {
		defer a.recoverBackground()
		err := change.Apply(backups)
		a.update(func() {
			a.identity.busy = false
			if err != nil {
				a.identityFailed(err)
			} else {
				a.closeIdentityForm()
			}
			a.refreshGitIdentities()
			a.loadUserIdentity()
			if err == nil && a.gitReady.read {
				// The setup shows the same identities.
				a.readGitReady(a.gitReady.open)
				a.scanRepositoryAuthors()
			}
		})
	}()
}
