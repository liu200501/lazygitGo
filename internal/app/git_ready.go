package app

import (
	"context"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshkeys"
)

// Getting Git ready on this computer: finding or installing it, who commits are
// from, signing in to a server and SSH keys. Home asks for what is missing, and
// the Git setup dialog holds all of it.

// gitReadyReads are the reads of the machine, which tests replace: none of them
// may depend on the developer's own computer, or change it.
type gitReadyReads struct {
	search       func(context.Context) repository.GitSearch
	author       func(context.Context) (gitidentity.Author, error)
	repositories func(context.Context, []string) []gitidentity.RepositoryAuthor
	explain      func(context.Context, gitidentity.Set, string) (gitidentity.Explanation, error)
	installer    func() (repository.GitInstaller, bool)
	install      func(context.Context, repository.GitInstaller) error
	gitHub       func(context.Context, string) repository.GitHubSignIn
	signIn       func(context.Context, string, bool, func(repository.GitHubCode)) error
	keys         func(identities, added []string) ([]sshkeys.Key, error)
	readKey      func(path string) (sshkeys.Key, error)
	keysFolder   func() string
	generate     func(name, comment, passphrase string) (sshkeys.Key, error)
	try          func(ctx context.Context, host, key, trust string) sshkeys.Result
	fullName     func() string
}

var gitReady = gitReadyReads{
	search: repository.SearchGit,
	author: gitidentity.GlobalAuthor,
	repositories: func(ctx context.Context, folders []string) []gitidentity.RepositoryAuthor {
		return gitidentity.ReadRepositories(ctx, folders)
	},
	explain: func(ctx context.Context, set gitidentity.Set, folder string) (gitidentity.Explanation, error) {
		return set.Explain(ctx, folder)
	},
	installer: repository.FindGitInstaller,
	install: func(ctx context.Context, installer repository.GitInstaller) error {
		return installer.Install(ctx)
	},
	gitHub:  repository.ReadGitHubSignIn,
	signIn:  repository.SignInGitHub,
	readKey: sshkeys.Read,
	keys: func(identities, added []string) ([]sshkeys.Key, error) {
		directory, err := sshkeys.Directory()
		if err != nil {
			return nil, err
		}
		return sshkeys.Gather(directory, identities, added)
	},
	keysFolder: func() string {
		directory, err := sshkeys.Directory()
		if err != nil {
			return ""
		}
		if info, err := os.Stat(directory); err != nil || !info.IsDir() {
			return ""
		}
		return directory
	},
	generate: func(name, comment, passphrase string) (sshkeys.Key, error) {
		directory, err := sshkeys.Directory()
		if err != nil {
			return sshkeys.Key{}, err
		}
		return sshkeys.Generate(directory, name, comment, passphrase)
	},
	try: sshkeys.Try,
	fullName: func() string {
		// On Windows the display name of a company's account can come from its server.
		if who, err := user.Current(); err == nil {
			return who.Name
		}
		return ""
	},
}

// gitReadyOnHome lets Home look at the machine; the tests of everything else turn
// it off.
var gitReadyOnHome = true

type gitReadyTab int

const (
	gitReadyGit gitReadyTab = iota
	gitReadyIdentity
	gitReadyHosting
	gitReadyKeys
	// gitReadyPush is only there for the workspace's machine.
	gitReadyPush
)

type gitReadyState struct {
	// there is the machine of the open workspace, if that is another one.
	there gitMachineState

	read, reading bool
	token         uint64
	// toolsSeen counts the looks at the command-line tools, for their list to be
	// made again. toolsReading is set while one is under way.
	toolsSeen    int
	toolsReading bool
	search       repository.GitSearch
	author       gitidentity.Author
	// byRule says that identities have rules, so having no default is a choice.
	byRule       bool
	installer    repository.GitInstaller
	hasInstaller bool

	// asked is set once Home asked for something in this run: the card then stays
	// for the optional last step. closed puts it away for this run.
	asked, closed bool

	name, email string
	nameFilled  bool
	formError   string
	saving      bool

	installing   bool
	installError string

	open      bool
	tab       gitReadyTab
	path      string
	pathError string

	scanning, scanned bool
	suggestions       []gitidentity.Suggestion
	repositories      []gitidentity.RepositoryAuthor

	folder       string
	explaining   bool
	explained    bool
	explanation  gitidentity.Explanation
	explainError string

	host       string
	gitHub     repository.GitHubSignIn
	gitHubRead bool
	useForGit  bool
	// optionsOpen unfolds the options of a sign-in that is there.
	optionsOpen bool
	signing     context.CancelFunc
	// signOpen shows the dialog with the code while signing.
	signOpen    bool
	signSerial  uint64
	code        repository.GitHubCode
	signInError string

	keys     []sshkeys.Key
	keysRead bool
	// keysReading is a read under way, and keysFolder the .ssh folder, if there is one.
	keysReading bool
	keysFolder  string
	keysError   string
	key         string
	makingKey   bool
	keyBusy     bool
	keyName     string
	passphrase  string
	repeated    string
	keyError    string
	keyHost     string
	trying      bool
	trySerial   uint64
	tried       *sshkeys.Result
}

// gitIssue is what is wrong with the Git of this computer.
type gitIssue int

const (
	gitFine gitIssue = iota
	gitMissing
	gitStub
	gitBroken
	gitOld
)

func (g *gitReadyState) issue() gitIssue {
	current := g.search.Current
	switch {
	case current.Installed && current.TooOld:
		return gitOld
	case current.Installed:
		return gitFine
	case g.search.Stub:
		return gitStub
	case current.Problem != "":
		return gitBroken
	}
	return gitMissing
}

// usable says whether Git runs at all, however old.
func (g *gitReadyState) usable() bool { return g.search.Current.Installed }

// knowsAuthor says whether commits have somebody to be from.
func (g *gitReadyState) knowsAuthor() bool {
	return g.author.Name != "" && g.author.Email != "" || g.byRule
}

// showGitReadyCard says whether Home asks for something.
func (a *app) showGitReadyCard() bool {
	g := &a.gitReady
	if !g.read || g.closed {
		return false
	}
	switch {
	case !g.usable():
		return true
	case !g.knowsAuthor():
		return g.asked || !a.settings.GitSetupHidden
	}
	return g.asked
}

// closeGitReadyCard puts the card away. Without Git nothing works, so that one
// comes back with the next start.
func (a *app) closeGitReadyCard() {
	a.gitReady.closed = true
	if a.gitReady.usable() && !a.gitReady.knowsAuthor() {
		a.settings.GitSetupHidden = true
		a.saveSettings()
	}
}

// readGitReady looks at the machine off the UI thread. thorough looks for every
// Git; the start of the app only looks whether there is one.
func (a *app) readGitReady(thorough bool) {
	g := &a.gitReady
	if g.reading && !thorough {
		return
	}
	g.token++
	g.reading = true
	token, detect := g.token, a.detectGit
	reads := gitReady
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		var search repository.GitSearch
		if !thorough && detect != nil {
			search.Current = detect(ctx)
		}
		if !search.Current.Installed {
			search = reads.search(ctx)
		}
		var author gitidentity.Author
		var set gitidentity.Set
		var installer repository.GitInstaller
		hasInstaller := false
		if search.Current.Installed {
			author, _ = reads.author(ctx)
			set, _ = loadGitIdentities(ctx)
		} else {
			installer, hasInstaller = reads.installer()
		}
		a.update(func() {
			g := &a.gitReady
			if token != g.token {
				return
			}
			before := g.read && g.usable()
			found := g.read && !before && search.Current.Installed
			g.read, g.reading = true, false
			g.toolsSeen++ // the search took in a changed PATH
			g.search, g.author = search, author
			g.installer, g.hasInstaller = installer, hasInstaller
			g.byRule = slices.ContainsFunc(set.Identities, func(identity gitidentity.Identity) bool {
				return !identity.Default && len(identity.Rules) > 0
			})
			if search.Current.Installed {
				g.installError = ""
				a.identity.set, a.identity.loaded = set, true
				if author.Name != "" {
					setHomeUserName(author.Name)
				}
			}
			if a.showGitReadyCard() {
				g.asked = true
				a.fillAuthorForm()
			}
			if found && a.onGitToolsChanged != nil {
				// Other tabs may show what failed without Git.
				a.onGitToolsChanged()
			}
			if g.usable() && !g.knowsAuthor() {
				a.scanRepositoryAuthors()
			}
		})
	}()
}

// recheckGitReady looks again when the window comes back to the front, where the
// user may have installed or configured something meanwhile.
func (a *app) recheckGitReady() {
	g := &a.gitReady
	if there := &g.there; g.open && there.chosen {
		if !there.reading && (!there.read || !there.state.Ready()) {
			a.readGitMachine()
		}
		return
	}
	if !g.read || g.reading || g.saving || g.installing {
		return
	}
	if !g.usable() || g.asked && !g.knowsAuthor() {
		a.readGitReady(true)
	}
	if g.open && g.tab == gitReadyGit {
		a.refreshTools(false)
	}
	if g.open && g.tab == gitReadyHosting && g.signing == nil && !g.gitHub.SignedIn {
		a.readGitHubSignIn()
	}
	if g.open && g.tab == gitReadyKeys {
		a.readSSHKeys("")
	}
}

// fillAuthorForm begins the form with what is known, and leaves what was typed.
func (a *app) fillAuthorForm() {
	g := &a.gitReady
	if g.email == "" {
		g.email = g.author.Email
	}
	if g.name != "" || g.nameFilled {
		return
	}
	g.nameFilled = true
	if g.name = g.author.Name; g.name != "" {
		return
	}
	token, read := g.token, gitReady.fullName
	go func() {
		defer a.recoverBackground()
		name := strings.TrimSpace(read())
		if name == "" {
			return
		}
		a.update(func() {
			if g := &a.gitReady; token == g.token && g.name == "" {
				g.name = name
			}
		})
	}()
}

var emailShape = regexp.MustCompile(`^[^\s@<>]+@[^\s@<>]+$`)

// saveAuthor writes the default name and email.
func (a *app) saveAuthor() {
	g := &a.gitReady
	name, email := strings.TrimSpace(g.name), strings.TrimSpace(g.email)
	if g.saving {
		return
	}
	if g.formError = authorProblem(name, email); g.formError != "" {
		return
	}
	g.saving, g.formError = true, ""
	backups := filepath.Join(a.dataDir(), "git-config-backups")
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := saveDefaultAuthor(ctx, name, email, backups)
		a.update(func() {
			g := &a.gitReady
			g.saving = false
			if err != nil {
				g.formError = identityErrorText(err)
				return
			}
			g.author = gitidentity.Author{Name: name, Email: email}
			setHomeUserName(name)
			a.refreshGitIdentities()
			if a.session != nil {
				a.loadUserIdentity()
			}
		})
	}()
}

// saveDefaultAuthor fills in what a new computer does not have. Tests replace it.
var saveDefaultAuthor = func(ctx context.Context, name, email, backups string) error {
	set, err := gitidentity.Load(ctx)
	if err != nil {
		return err
	}
	edited := gitidentity.Identity{Default: true}
	for _, identity := range set.Identities {
		if identity.Default {
			edited = identity
		}
	}
	edited.Name, edited.Email = name, email
	change, err := set.Save(ctx, edited)
	if err != nil {
		return err
	}
	return change.Apply(backups)
}

// installGit asks first, with the command it runs.
func (a *app) installGit() {
	g := &a.gitReady
	installer := g.installer
	if !g.hasInstaller || !installer.Run || g.installing {
		return
	}
	message, detail := "Install Git with the Windows package manager?", "Windows may ask for your permission. It accepts the terms of the Git package and of winget for you."
	if strings.Contains(installer.Command[0], "xcode-select") {
		message, detail = "Install Apple's command line tools?", "Git comes with them. macOS opens a window of its own for it; come back here when it is done."
	}
	a.askConfirm(confirmRequest{
		title: "Install Git", message: message, detail: detail, confirmLabel: "Install", icon: downloadIcon,
		badges: []confirmBadge{{tr("Command"), installer.String()}},
		run: func() {
			g.installing, g.installError = true, ""
			install := gitReady.install
			go func() {
				defer a.recoverBackground()
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
				defer cancel()
				err := install(ctx, installer)
				a.update(func() {
					g := &a.gitReady
					g.installing = false
					if err != nil {
						g.installError = safeError(err)
					}
					a.readGitReady(true)
				})
			}()
		},
	})
}

func (a *app) openGitReady(tab gitReadyTab) {
	g := &a.gitReady
	g.open, g.path, g.pathError = true, a.settings.GitPath, ""
	g.explained, g.explainError = false, ""
	// A new look at the machine; reads for an earlier one are too late.
	machine, _ := a.gitMachine()
	g.there = gitMachineState{machine: machine, token: g.there.token + 1, pushToken: g.there.pushToken + 1}
	a.readGitReady(true)
	a.chooseGitReadyTab(tab)
}

func (a *app) chooseGitReadyTab(tab gitReadyTab) {
	g := &a.gitReady
	g.tab = tab
	if g.there.chosen {
		return
	}
	switch tab {
	case gitReadyIdentity:
		a.scanRepositoryAuthors()
	case gitReadyHosting:
		if !a.hostingAccess.open {
			a.loadHostingAccess(a.hostingRepository())
		}
		if g.host == "" {
			g.host, g.useForGit = "github.com", true
		}
		a.readGitHubSignIn()
	case gitReadyKeys:
		if g.keyHost == "" {
			g.keyHost = "github.com"
		}
		a.readSSHKeys("")
	}
}

func (a *app) closeGitReady() {
	g := &a.gitReady
	a.cancelGitHubSignIn()
	a.closeHostingAccess()
	g.open, g.makingKey = false, false
	g.passphrase, g.repeated = "", ""
}

// useGit makes the Git at entry the app's, or goes back to the one it finds.
func (a *app) useGit(entry string) {
	g := &a.gitReady
	entry = strings.TrimSpace(entry)
	g.pathError = ""
	if entry != "" {
		program, err := repository.CheckGitPath(entry)
		if err != nil {
			g.pathError = gitPathProblem(err)
			return
		}
		entry = program
	}
	g.path, a.settings.GitPath = entry, entry
	a.saveSettings()
	a.gitToolsChanged()
	a.readGitReady(true)
}

func gitPathProblem(err error) string {
	switch {
	case errors.Is(err, repository.ErrGitPathMissing):
		return tr("Not found")
	case errors.Is(err, repository.ErrGitPathEmptyFolder):
		return tr("There is no Git in this folder")
	case errors.Is(err, repository.ErrGitPathWrongName):
		return tr("This file is not Git")
	case errors.Is(err, repository.ErrGitPathNotExecutable):
		return tr("The file is not executable")
	case errors.Is(err, repository.ErrGitPathStub):
		return tr("This is only macOS's placeholder for Git")
	}
	return tr("Cannot be used")
}

func (a *app) browseGit() {
	options := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Choose the folder Git is in"), ButtonLabel: tr("Choose folder"), Directory: true}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.updateChanged(func() bool {
			if err == nil && len(paths) == 0 || !a.gitReady.open {
				return false
			}
			if err != nil {
				a.gitReady.pathError = safeError(err)
				return true
			}
			a.gitReady.path = paths[0]
			a.useGit(paths[0])
			return true
		})
	}()
}

// gitScanLimit is how many repositories are looked at for authors.
const gitScanLimit = 200

// scannedFolders are the recent repositories Git on this computer can read fast.
// Those in WSL have a configuration of their own there.
func scannedFolders(recent []recentRepository) []string {
	var folders []string
	for _, repository := range recent {
		if repository.EditorOnly || repository.Worktree || strings.Contains(repository.Path, "://") ||
			strings.HasPrefix(repository.Path, `\\`) || slices.Contains(folders, repository.Path) {
			continue
		}
		if folders = append(folders, repository.Path); len(folders) == gitScanLimit {
			break
		}
	}
	return folders
}

func (a *app) scanRepositoryAuthors() {
	g := &a.gitReady
	if g.scanning {
		return
	}
	g.scanning = true
	folders, read := scannedFolders(a.recentRepositories), gitReady.repositories
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		found := read(ctx, folders)
		set, err := loadGitIdentities(ctx)
		a.update(func() {
			g := &a.gitReady
			g.scanning, g.scanned = false, true
			g.repositories = found
			if err == nil {
				a.identity.set, a.identity.loaded = set, true
				g.suggestions = set.Suggest(found)
			}
		})
	}()
}

// commonAuthor is who most of the user's repositories commit as, for a computer
// where only they say it.
func (g *gitReadyState) commonAuthor() (author gitidentity.Author, count int) {
	counts := map[gitidentity.Author]int{}
	for _, repository := range g.repositories {
		if repository.Own && repository.Name != "" && repository.Email != "" {
			counts[repository.Author]++
			if counts[repository.Author] > count {
				author, count = repository.Author, counts[repository.Author]
			}
		}
	}
	return author, count
}

func (a *app) chooseExplainedFolder() {
	options := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Choose a repository"), ButtonLabel: tr("Choose folder"), Directory: true}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.updateChanged(func() bool {
			if err != nil || len(paths) == 0 {
				return false
			}
			a.gitReady.folder = paths[0]
			a.explainFolder()
			return true
		})
	}()
}

// explainFolder says who commits in the folder, and why.
func (a *app) explainFolder() {
	g := &a.gitReady
	folder := strings.Trim(strings.TrimSpace(g.folder), `"`)
	if folder == "" || g.explaining {
		return
	}
	g.explaining, g.explained, g.explainError = true, false, ""
	explain := gitReady.explain
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		set, err := loadGitIdentities(ctx)
		var found gitidentity.Explanation
		if err == nil {
			found, err = explain(ctx, set, expandHome(folder))
		}
		a.update(func() {
			g := &a.gitReady
			g.explaining = false
			switch {
			case errors.Is(err, gitidentity.ErrNotRepository):
				g.explainError = tr("This folder is not a Git repository yet.")
			case err != nil:
				g.explainError = safeError(err)
			default:
				g.explained, g.explanation = true, found
			}
		})
	}()
}

// explanationText is the reason in words.
func explanationText(found gitidentity.Explanation) string {
	switch {
	case found.Email == "":
		return tr("Git does not know who you are here.")
	case found.Own:
		return tr("Set for this repository alone")
	case found.ByRule:
		return trf("%s, by your rule for %s", identityLabel(found.Identity), found.Rule.Value)
	case found.Known:
		return tr("Your default identity: no rule matches this repository")
	}
	return tr("From another part of your Git configuration")
}

func (a *app) readGitHubSignIn() {
	g := &a.gitReady
	host, read := strings.ToLower(strings.TrimSpace(g.host)), gitReady.gitHub
	go func() {
		defer a.recoverBackground()
		found := read(context.Background(), host)
		a.update(func() {
			g := &a.gitReady
			if strings.EqualFold(strings.TrimSpace(g.host), host) {
				g.gitHub, g.gitHubRead = found, true
			}
		})
	}()
}

func (a *app) signInGitHub() {
	g := &a.gitReady
	if g.signing != nil {
		return
	}
	host := strings.ToLower(strings.TrimSpace(g.host))
	if _, rest, ok := strings.Cut(host, "://"); ok {
		host = rest
	}
	host, _, _ = strings.Cut(host, "/")
	if g.host = host; !sshkeys.ValidHost(host) {
		g.signInError = tr("Enter a server, such as github.com.")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Minute)
	g.signSerial++
	serial := g.signSerial
	g.signing, g.signOpen, g.signInError, g.code = cancel, true, "", repository.GitHubCode{}
	useForGit, signIn := g.useForGit, gitReady.signIn
	go func() {
		defer a.recoverBackground()
		defer cancel()
		err := signIn(ctx, host, useForGit, func(code repository.GitHubCode) {
			a.update(func() {
				if a.gitReady.signSerial == serial && a.gitReady.signing != nil {
					a.gitReady.code = code
				}
			})
		})
		a.update(func() {
			g := &a.gitReady
			if g.signSerial != serial {
				return
			}
			g.signing, g.signOpen, g.code = nil, false, repository.GitHubCode{}
			switch {
			case errors.Is(err, repository.ErrSignInExpired), errors.Is(err, context.DeadlineExceeded):
				g.signInError = tr("The code expired. Try again.")
			case err != nil:
				g.signInError = safeError(err)
			}
			a.readGitHubSignIn()
			if err == nil && a.onHostingAccessChanged != nil {
				a.onHostingAccessChanged()
			}
		})
	}()
}

func (a *app) cancelGitHubSignIn() {
	g := &a.gitReady
	if g.signing != nil {
		g.signSerial++
		g.signing()
		g.signing, g.signOpen, g.code = nil, false, repository.GitHubCode{}
	}
}

// readSSHKeys lists the keys and chooses one: the given one, or the one chosen
// before while it is there.
func (a *app) readSSHKeys(choose string) {
	g := &a.gitReady
	if g.keysReading && choose == "" {
		return
	}
	g.keysReading = true
	read, folder := gitReady.keys, gitReady.keysFolder
	added := slices.Clone(a.settings.SSHKeyPaths)
	var identities []string
	for _, identity := range a.identity.set.Identities {
		if identity.SSHKey != "" {
			identities = append(identities, expandHome(identity.SSHKey))
		}
	}
	go func() {
		defer a.recoverBackground()
		keys, err := read(identities, added)
		directory := folder()
		a.update(func() {
			g := &a.gitReady
			g.keysReading, g.keysFolder = false, directory
			g.keys, g.keysRead, g.keysError = keys, true, ""
			if err != nil {
				g.keysError = safeError(err)
			}
			if choose != "" {
				g.key = choose
			}
			if !slices.ContainsFunc(keys, func(key sshkeys.Key) bool { return key.Path == g.key }) {
				g.key = ""
				if len(keys) > 0 {
					g.key = keys[0].Path
				}
			}
		})
	}()
}

// addSSHKey puts a key from anywhere in the list. The file stays where it is.
func (a *app) addSSHKey() {
	options := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Choose a private SSH key"), ButtonLabel: tr("Add"), ShowHiddenFiles: true}
	read := gitReady.readKey
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		if err == nil && len(paths) == 0 {
			return
		}
		var key sshkeys.Key
		if err == nil {
			key, err = read(paths[0])
		}
		a.update(func() {
			g := &a.gitReady
			switch {
			case errors.Is(err, sshkeys.ErrNotKey), errors.Is(err, sshkeys.ErrPuTTY):
				g.keysError = tr(err.Error())
				return
			case err != nil:
				g.keysError = safeError(err)
				return
			}
			choose := key.Path
			if i := slices.IndexFunc(g.keys, func(known sshkeys.Key) bool { return sshkeys.SameFile(known.Path, key.Path) }); i >= 0 {
				choose = g.keys[i].Path
			} else {
				a.settings.SSHKeyPaths = append(slices.Clone(a.settings.SSHKeyPaths), key.Path)
				a.saveSettings()
			}
			a.forgetTry()
			a.readSSHKeys(choose)
		})
	}()
}

// forgetSSHKey takes an added key off the list, and leaves its file alone.
func (a *app) forgetSSHKey(path string) {
	a.settings.SSHKeyPaths = slices.DeleteFunc(slices.Clone(a.settings.SSHKeyPaths), func(added string) bool { return sshkeys.SameFile(added, path) })
	a.saveSettings()
	a.forgetTry()
	a.readSSHKeys(a.gitReady.key)
}

func (g *gitReadyState) chosenKey() (sshkeys.Key, bool) {
	i := slices.IndexFunc(g.keys, func(key sshkeys.Key) bool { return key.Path == g.key })
	if i < 0 {
		return sshkeys.Key{}, false
	}
	return g.keys[i], true
}

// beginSSHKey opens the form with the name ssh finds by itself, if it is free.
func (a *app) beginSSHKey() {
	g := &a.gitReady
	g.makingKey, g.keyError, g.passphrase, g.repeated = true, "", "", ""
	g.keyName = "id_ed25519"
	if slices.ContainsFunc(g.keys, func(key sshkeys.Key) bool { return key.Name() == g.keyName }) {
		name, _, _ := strings.Cut(strings.TrimSpace(g.keyHost), ".")
		g.keyName = "id_ed25519_" + name
	}
}

func (a *app) makeSSHKey() {
	g := &a.gitReady
	if g.keyBusy {
		return
	}
	if g.passphrase != g.repeated {
		g.keyError = tr("The passphrases differ.")
		return
	}
	name, comment, passphrase, generate := g.keyName, g.author.Email, g.passphrase, gitReady.generate
	g.keyBusy, g.keyError = true, ""
	go func() {
		defer a.recoverBackground()
		key, err := generate(name, comment, passphrase)
		a.update(func() {
			g := &a.gitReady
			g.keyBusy = false
			switch {
			case errors.Is(err, sshkeys.ErrName), errors.Is(err, sshkeys.ErrExists):
				g.keyError = tr(err.Error())
			case err != nil:
				g.keyError = safeError(err)
			default:
				g.makingKey, g.passphrase, g.repeated, g.tried = false, "", "", nil
				a.readSSHKeys(key.Path)
			}
		})
	}()
}

// trySSHKey signs in to the server with the chosen key. trust is the fingerprint
// of a new server that the user accepted.
func (a *app) trySSHKey(trust string) {
	g := &a.gitReady
	host := strings.ToLower(strings.TrimSpace(g.keyHost))
	if !sshkeys.ValidHost(host) {
		g.tried = &sshkeys.Result{Outcome: sshkeys.Failed, Detail: tr("Enter a server, such as github.com.")}
		return
	}
	if g.trying {
		return
	}
	g.trying, g.tried = true, nil
	g.trySerial++
	serial, key, try := g.trySerial, g.key, gitReady.try
	go func() {
		defer a.recoverBackground()
		result := try(context.Background(), host, key, trust)
		a.update(func() {
			if g := &a.gitReady; g.trySerial == serial {
				g.trying, g.tried = false, &result
			}
		})
	}()
}

// forgetTry drops a result that is no longer about what is chosen.
func (a *app) forgetTry() {
	a.gitReady.trySerial++
	a.gitReady.trying, a.gitReady.tried = false, nil
}

func sshResultText(result sshkeys.Result, host string) string {
	switch result.Outcome {
	case sshkeys.Connected:
		if result.Account != "" {
			return trf("Connected to %s as %s.", host, result.Account)
		}
		return trf("Connected to %s.", host)
	case sshkeys.UnknownHost:
		return trf("This is the first connection to %s. Compare its fingerprint with the one the service publishes.", host)
	case sshkeys.ChangedHost:
		return trf("%s answers with another key than before. Somebody may be in between, or the server changed its key. Ask who runs it before you go on.", host)
	case sshkeys.Refused:
		return trf("%s does not know this key yet. Copy the public key and add it to your account there.", host)
	case sshkeys.Locked:
		return tr("The server knows this key, but it has a passphrase. Add it to your SSH agent so that Git can use it.")
	case sshkeys.Exposed:
		return tr("SSH refuses this key because other users of this computer can read the file. Allow only yourself to read it, or move it to the .ssh folder.")
	case sshkeys.Unreachable:
		return trf("%s did not answer. Check the connection, VPN or proxy; some networks block SSH.", host)
	case sshkeys.NoSSH:
		return tr("There is no ssh program. It comes with Git for Windows, and with macOS and Linux as OpenSSH.")
	}
	return result.Detail
}

// sshKeysPage is where a server takes public keys.
func sshKeysPage(host string) string {
	switch host = strings.ToLower(strings.TrimSpace(host)); {
	case !sshkeys.ValidHost(host):
		return ""
	case strings.Contains(host, "gitlab"):
		return "https://" + host + "/-/user_settings/ssh_keys"
	case host == "bitbucket.org":
		return "https://bitbucket.org/account/settings/ssh-keys/"
	case strings.Contains(host, "github"):
		return "https://" + host + "/settings/ssh/new"
	case host == "codeberg.org" || strings.Contains(host, "gitea") || strings.Contains(host, "forgejo"):
		return "https://" + host + "/user/settings/keys"
	}
	return "https://" + host
}

// fingerprintsPage is where a service publishes the fingerprints of its servers.
func fingerprintsPage(host string) string {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "github.com":
		return "https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints"
	case "gitlab.com":
		return "https://docs.gitlab.com/user/gitlab_com/#ssh-host-keys-fingerprints"
	}
	return ""
}

// giveKeyToIdentity begins an identity that uses the key.
func (a *app) giveKeyToIdentity(key sshkeys.Key) {
	identity := gitidentity.Identity{Name: a.gitReady.author.Name, SSHKey: homeSlashPath(key.Path)}
	if host := strings.ToLower(strings.TrimSpace(a.gitReady.keyHost)); sshkeys.ValidHost(host) {
		if rule, err := gitidentity.NewRule(gitidentity.Remote, host); err == nil {
			identity.Rules = []gitidentity.Rule{rule}
		}
	}
	a.openIdentityForm(identity)
}

// openFolder opens a folder in the file manager. Tests replace it.
var openFolder = func(path string) { mygo.Shell.OpenPath(path) }

func homeSlashPath(path string) string { return filepath.ToSlash(homeShortPath(path)) }
