package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The push dialog shows what a push will send before it is sent: the outgoing
// commits, the files they change and each file's diff, with what the remote
// has that the branch lacks.

const (
	pushAllCommits = -1
	pushNamesShown = 3
	// pushRowGap keeps the commit rows' highlights apart.
	pushRowGap = 4
)

// pushTreeScope names the file tree's folded folders, and pushAllHash stands
// for all the outgoing commits where the shared panes want one commit.
const (
	pushTreeScope = "push"
	pushAllHash   = "push-all:"
)

type pushReviewState struct {
	open bool
	// force: opened to force push, so it shows even when there is nothing to send.
	force      bool
	loading    bool
	fetching   bool
	fetchError string
	err        string
	token      uint64
	review     repository.PushReview
	followTags bool
	// pull makes the dialog a pull's: the remote's commits first, and the ways
	// to bring them in where a push has its own buttons.
	pull bool
	// peopleOpen is the contributors list in the header.
	peopleOpen [2]bool
	// counts are the lines the outgoing and the incoming changes add and
	// remove, read after the dialog is shown; counted says they are in.
	counts  [2]repository.DiffCount
	counted bool
	// quiet holds the dialog back while the first read runs: the branch showed
	// nothing ahead, so a short answer is all there is likely to be.
	quiet bool

	// tab is 0 for the commits to push, 1 for those only on the remote.
	tab int
	// commit is the outgoing commit shown, or pushAllCommits.
	commit     int
	commitList listState
	commitRow  int
	behindList listState
	behindRow  int

	detail pushDetail
}

// pushDetail is what the shared commit panes read and hold for the commit
// chosen in the dialog.
type pushDetail struct {
	token     uint64
	diffToken uint64
	message   commitMessageDetailState

	filesHash    string
	filesLoading bool
	filesError   string
	files        []repository.CommitFile
	fileRows     []fileTreeRow
	fileList     listState
	selectedRow  int
	selected     int
	filesHeight  float32
	filesWidth   float32
	collapsed    bool

	diffHash    string
	diffPath    string
	diffPatch   string
	diffLoading bool
	diffError   string
	diffState   *editor.DiffState
	diffMedia   *mediaReview
}

// resetPushDetail forgets what was read for the commit shown, keeping the
// pane's sizes; a read still on its way is dropped when it arrives.
func (a *app) resetPushDetail() {
	d := &a.pushReview.detail
	d.message.resetSelection()
	d.message.hash, d.message.message = "", repository.CommitMessage{}
	a.resetPushFiles()
}

// resetPushFiles is resetPushDetail for the files and the diff alone.
func (a *app) resetPushFiles() {
	d := &a.pushReview.detail
	d.token++
	d.filesHash, d.filesLoading, d.filesError, d.files, d.fileRows = "", false, "", nil, nil
	d.selectedRow, d.selected = -1, -1
	a.dropPushDiff()
}

func (a *app) dropPushDiff() {
	d := &a.pushReview.detail
	d.diffToken++
	d.diffHash, d.diffPath, d.diffPatch = "", "", ""
	d.diffState, d.diffMedia, d.diffError, d.diffLoading = nil, nil, "", false
}

// pushReviewAvailable says a push can be looked over first. Jujutsu has a
// preview of its own.
func (a *app) pushReviewAvailable() bool {
	_, ok := a.session.(repository.PushReviewSession)
	return ok && !a.settings.SimplePushConfirm && !a.jjMode()
}

func (a *app) openPushReview(followTags bool) { a.openPushReviewFor(followTags, false) }

func (a *app) openPushReviewFor(followTags, force bool) {
	if a.actionBusy || a.session == nil || a.confirm != nil || a.pushReview.open {
		return
	}
	token := a.pushReview.token + 1
	a.pushReview = pushReviewState{open: true, loading: true, token: token, followTags: followTags, force: force,
		commit: pushAllCommits}
	if branch := a.snapshot.HeadBranch; branch != nil {
		a.pushReview.quiet = !followTags && branch.Ahead == "0"
	}
	d := &a.pushReview.detail
	d.selectedRow, d.selected = -1, -1
	d.filesHeight, d.filesWidth = 150, 300
	d.fileList.Selected = &d.selectedRow
	d.fileList.Key = func(row int) any { return fileTreeKey(d.fileRows, row) }
	d.fileList.Label = func(row int) string { return fileTreeLabel(d.fileRows, row) }
	a.readPushReview(token, a.session.(repository.PushReviewSession), true)
}

func (a *app) closePushReview() {
	a.closeRangeDiff()
	a.pushReview = pushReviewState{token: a.pushReview.token + 1}
	// The dialog opens at its usual size each time, whatever it was left at.
	a.pushMaximized = false
}

// readPushCounts reads, apart from the review, how many lines it changes. A
// diff over a long history can take a while, so the dialog does not wait.
func (a *app) readPushCounts(session repository.PushReviewSession, review repository.PushReview) {
	counter, ok := session.(repository.PushDiffSession)
	if !ok || review.Total+review.BehindTotal == 0 {
		return
	}
	token, generation := a.pushReview.token, a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		cctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		outgoing, incoming, err := counter.PushDiffCounts(cctx, review)
		a.update(func() {
			if err != nil || !a.pushReview.open || a.pushReview.token != token || a.generation != generation {
				return
			}
			a.pushReview.counts, a.pushReview.counted = [2]repository.DiffCount{outgoing, incoming}, true
		})
	}()
}

// readPushReview reads the review and, when fetch is set, then asks the remote
// whether it has moved and reads it again if so.
func (a *app) readPushReview(token uint64, session repository.PushReviewSession, fetch bool) {
	generation := a.generation
	ctx := a.repositoryWork.Context()
	current := func() bool {
		return a.pushReview.open && a.pushReview.token == token && a.generation == generation
	}
	followTags, force := a.pushReview.followTags, a.pushReview.force
	go func() {
		defer a.recoverBackground()
		review, err := session.PushReview(ctx)
		// With nothing to send, say so at once, in place of the dialog: asking
		// the remote first keeps the user waiting to be told the same.
		clean := err == nil && !followTags && (nothingToPush(review) || onlyBehind(review) && !force)
		a.update(func() {
			if !current() {
				return
			}
			if clean {
				a.sayNothingToPush(session, review)
				return
			}
			a.pushReview.loading = false
			if err != nil {
				a.pushReview.err = safeError(err)
				return
			}
			a.showPushReview(review)
			a.pushReview.fetching = fetch
			a.readPushCounts(session, review)
		})
		if err != nil || clean || !fetch {
			return
		}
		fetchCtx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		fetchErr := session.FetchForPush(fetchCtx, review)
		after := review
		if fetchErr == nil {
			after, err = session.PushReview(ctx)
		}
		a.update(func() {
			if !current() {
				return
			}
			a.pushReview.fetching = false
			switch {
			case fetchErr != nil:
				// A branch the remote does not have yet has nothing to fetch.
				if !review.NewBranch {
					a.pushReview.fetchError = safeError(fetchErr)
				}
			case err != nil:
				a.pushReview.err = safeError(err)
			case after.Head != review.Head || after.RemoteHead != review.RemoteHead:
				a.showPushReview(after)
				a.pushReview.counted = false
				a.readPushCounts(session, after)
			}
		})
	}()
}

// nothingToPush says a review holds no commit for either side.
func nothingToPush(r repository.PushReview) bool {
	return r.Total == 0 && r.BehindTotal == 0 && len(r.Stack) == 0
}

// onlyBehind says the remote has commits this branch lacks and this branch has
// none to send: a push has nothing to do, and the way forward is a pull.
func onlyBehind(r repository.PushReview) bool {
	return r.Total == 0 && r.BehindTotal > 0 && len(r.Stack) == 0 && !r.NewBranch
}

// sayNothingToPush closes the dialog for a short answer. A branch the remote
// does not have yet can still be created there.
func (a *app) sayNothingToPush(session repository.PushReviewSession, review repository.PushReview) {
	a.closePushReview()
	if onlyBehind(review) {
		message := trf("Nothing to push: %s has no commit that %s lacks. The remote has %d commits this branch does not.", review.Branch, review.Remote+"/"+review.Target, review.BehindTotal)
		if review.BehindTotal == 1 {
			message = trf("Nothing to push: %s has no commit that %s lacks. The remote has 1 commit this branch does not.", review.Branch, review.Remote+"/"+review.Target)
		}
		a.askConfirm(confirmRequest{
			title:        "Nothing to push",
			message:      message,
			confirmLabel: "Pull",
			icon:         pushIcon,
			run:          a.openPullReview,
			// Dropping the remote's commits on purpose, after a reset, stays possible.
			alternativeLabel: "Force push…",
			alternative:      a.confirmForcePushWithLease,
		})
		return
	}
	if review.NewBranch {
		a.askConfirm(confirmRequest{
			title:        "No new commits",
			message:      trf("%s is not on %s yet, but every commit on it already is.", review.Branch, review.Remote),
			detail:       trf("Pushing only creates %s.", review.Remote+"/"+review.Target),
			confirmLabel: "Create",
			icon:         pushIcon,
			run: func() {
				a.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(ctx context.Context, _ repository.Session) error {
					return session.PushReviewed(ctx, review, repository.PushOptions{})
				}, a.requestPushed)
			},
		})
		return
	}
	a.askConfirm(confirmRequest{
		title:         "Nothing to push",
		message:       trf("All clean. %s already has every commit of %s.", review.Remote+"/"+review.Target, review.Branch),
		confirmLabel:  "OK",
		informational: true,
		icon:          pushIcon,
	})
}

func (a *app) showPushReview(review repository.PushReview) {
	p := &a.pushReview
	p.review, p.err = review, ""
	p.commit, p.commitRow, p.tab = pushAllCommits, 0, 0
	if len(review.Commits) == 1 {
		p.commit = 0
	}
	if len(review.Commits) == 0 && len(review.Behind) > 0 {
		p.tab = 1
	}
	p.behindRow = 0
	a.resetPushDetail()
}

// pushCommitItems are the rows of the commit list: all of them together, when
// there are several, then each.
func (a *app) pushCommitItems() []int {
	n := len(a.pushReview.review.Commits)
	items := make([]int, 0, n+1)
	if n > 1 {
		items = append(items, pushAllCommits)
	}
	for i := range n {
		items = append(items, i)
	}
	return items
}

func (a *app) choosePushCommit(row int) {
	items := a.pushCommitItems()
	if row < 0 || row >= len(items) {
		return
	}
	a.pushReview.commitRow = row
	a.pushReview.commit = items[row]
}

// pushChosen is the commit the right side shows: one of the outgoing or remote
// commits, or a stand-in for all the outgoing ones together.
func (a *app) pushChosen() (repository.Commit, bool) {
	p := &a.pushReview
	r := &p.review
	switch {
	case p.tab == 1:
		if p.behindRow >= 0 && p.behindRow < len(r.Behind) {
			return r.Behind[p.behindRow].Commit, true
		}
	case p.commit == pushAllCommits:
		if len(r.Commits) > 1 {
			return repository.Commit{Hash: pushAllHash + r.Head + ":" + r.DiffBase, Subject: tr("All commits"),
				Parents: []string{r.DiffBase}}, true
		}
	case p.commit < len(r.Commits):
		return r.Commits[p.commit].Commit, true
	}
	return repository.Commit{}, false
}

func pushShowsAll(commit repository.Commit) bool { return strings.HasPrefix(commit.Hash, pushAllHash) }

func (a *app) requestPushFiles(commit repository.Commit) {
	d := &a.pushReview.detail
	if a.session == nil || d.filesHash == commit.Hash {
		return
	}
	a.resetPushFiles()
	d.filesHash = commit.Hash
	if pushShowsAll(commit) {
		d.files = make([]repository.CommitFile, len(a.pushReview.review.Files))
		for i, file := range a.pushReview.review.Files {
			d.files[i] = file.CommitFile
			// Counted together, below.
			d.files[i].LinesSkipped = false
		}
		if len(d.files) > 0 {
			d.selected = 0
		}
		a.countPushLines()
		return
	}
	session, generation, token := a.session, a.generation, d.token
	ctx := a.repositoryWork.Context()
	d.filesLoading = true
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.update(func() {
			if !a.pushReview.open || d.token != token || a.generation != generation {
				return
			}
			d.filesLoading = false
			if err != nil {
				d.filesError = safeError(err)
				return
			}
			d.files = append([]repository.CommitFile{}, files...)
			if len(files) > 0 {
				d.selected = 0
			}
		})
	}()
}

// countPushLines fills in the lines all the commits together add and delete,
// which their log does not say. A file they add and remove again keeps none.
func (a *app) countPushLines() {
	d := &a.pushReview.detail
	session, generation, token := a.session, a.generation, d.token
	review := a.pushReview.review
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		counted, err := requireHistorySession(session).CompareFiles(ctx, review.DiffBase, review.Head, repository.DiffOptions{})
		if err != nil {
			return // The list stands without its counts.
		}
		a.update(func() {
			if !a.pushReview.open || d.token != token || a.generation != generation {
				return
			}
			lines := make(map[string]repository.CommitFile, len(counted))
			for _, file := range counted {
				lines[file.Path] = file
			}
			files := slices.Clone(d.files)
			for i := range files {
				stat := lines[files[i].Path]
				files[i].LinesAdded, files[i].LinesDeleted = stat.LinesAdded, stat.LinesDeleted
			}
			d.files = files
		})
	}()
}

func (a *app) selectPushFileRow(row int) {
	d := &a.pushReview.detail
	chooseFileTreeRow(d.fileRows, row, &d.selectedRow, &d.selected)
	if d.selected < 0 {
		a.dropPushDiff()
	}
}

// pushFileNamed is what all the outgoing commits do to one file.
func (a *app) pushFileNamed(path string) (repository.PushFile, bool) {
	files := a.pushReview.review.Files
	i, found := slices.BinarySearchFunc(files, path, func(file repository.PushFile, path string) int {
		return strings.Compare(file.Path, path)
	})
	if !found {
		return repository.PushFile{}, false
	}
	return files[i], true
}

func (a *app) requestPushDiff(commit repository.Commit, file repository.CommitFile) {
	d := &a.pushReview.detail
	if a.session == nil || (d.diffHash == commit.Hash && d.diffPath == file.Path) {
		return
	}
	d.diffToken++
	token, session, generation := d.diffToken, a.session, a.generation
	d.diffHash, d.diffPath, d.diffLoading, d.diffError = commit.Hash, file.Path, true, ""
	ctx := a.repositoryWork.Context()
	layout, wrap, options, whole := a.diffLayout(), a.diffWrap, a.diffOptions, a.diffWholeFile
	review := a.pushReview.review
	// Of all the commits, a file one of them changes is shown as that commit
	// made it; several as their sum, which shows nothing of a file that was
	// added and removed again.
	from := commit
	if pushShowsAll(commit) {
		from = repository.Commit{}
		if all, ok := a.pushFileNamed(file.Path); ok && (all.Commits == 1 || all.AddedThenRemoved) {
			for _, c := range review.Commits {
				if c.Hash == all.First {
					from = c.Commit
				}
			}
		}
	}
	go func() {
		defer a.recoverBackground()
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			if from.Hash != "" {
				return requireHistorySession(session).CommitFileDiff(ctx, from, file, options)
			}
			return requireHistorySession(session).CompareFileDiff(ctx, review.DiffBase, review.Head, file, options)
		})
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
			if err == nil && state == nil && from.Hash != "" && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: from, CommitFile: file,
				})
			}
		}
		a.update(func() {
			if !a.pushReview.open || d.diffToken != token || a.generation != generation {
				return
			}
			d.diffLoading = false
			if err != nil {
				d.diffError = safeError(err)
				return
			}
			a.showWholeFileResult(state, used, tooLarge)
			d.diffPatch, d.diffState, d.diffMedia = diff.Patch, state, media
		})
	}()
}

func (a *app) pushDetailViewState() commitDetailViewState {
	d := &a.pushReview.detail
	return commitDetailViewState{
		scope:     pushTreeScope,
		dialog:    true,
		message:   &d.message,
		filesHash: &d.filesHash, filesLoading: &d.filesLoading, filesError: &d.filesError,
		files: &d.files, fileRows: &d.fileRows, fileList: &d.fileList,
		selectedFileRow: &d.selectedRow, selectedFile: &d.selected,
		filesHeight: &d.filesHeight, filesWidth: &d.filesWidth, filesCollapsed: &d.collapsed,
		diffLoading: &d.diffLoading, diffError: &d.diffError, diffPath: &d.diffPath,
		diffState: &d.diffState, diffMedia: &d.diffMedia,
		requestMessage: func(commit repository.Commit) {
			if !pushShowsAll(commit) {
				a.requestCommitMessage(&d.message, commit, func() bool { return a.pushReview.open })
			}
		},
		requestDetails: a.requestPushFiles,
		requestDiff:    a.requestPushDiff,
		selectFileRow:  a.selectPushFileRow,
		filesTitle:     "Files",
		fileMenu: func(m *ui.Menu, _ repository.Commit, file repository.CommitFile, services uiServices) {
			root := a.snapshot.Root
			m.Item(tr("Open in built-in editor")).OnClick(handler(func() {
				// The dialog would cover the editor.
				a.closePushReview()
				a.openGitFileInBuiltInEditor(root, file.Path)
			}))
			a.openInExternalEditorMenu(m, file.Path, 0)
			m.Separator()
			m.Item(tr("Copy path")).OnClick(handler(func() {
				services.WriteClipboard(file.Path)
				a.notifyCopied(services, "path", file.Path)
			}))
		},
		// What one commit's list cannot say about the push as a whole.
		fileNote: func(commit repository.Commit, path string, _ func() bool) {
			file, ok := a.pushFileNamed(path)
			if !ok || !pushShowsAll(commit) {
				return
			}
			if file.AddedThenRemoved {
				ui.Text(tr("added, then removed")).Style(smallText(2), s.TextColor(s.Palette.Danger), s.NoShrink(true))
			}
			if file.Commits > 1 {
				ui.Text(fmt.Sprintf("×%d", file.Commits)).Style(smallText(2), s.NoShrink(true)).
					Tooltip(trf("Changed by %d commits", file.Commits))
			}
		},
	}
}

// pushWouldSend says there is something for a push to do.
func (a *app) pushWouldSend() bool {
	p := &a.pushReview
	return p.review.Total > 0 || p.review.NewBranch || p.followTags
}

func (a *app) confirmReviewedPush() {
	a.pushTheReview(repository.PushOptions{FollowTags: a.pushReview.followTags}, tr("Pushed the branch"))
}

func (a *app) pushTheReview(options repository.PushOptions, done string) {
	p := &a.pushReview
	if a.actionBusy || !p.open || p.loading || p.err != "" {
		return
	}
	review := p.review
	a.closePushReview()
	a.guardPush(review.Branch, options.Force, options.FollowTags, func() {
		a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
			return session.(repository.PushReviewSession).PushReviewed(ctx, review, options)
		}, a.requestPushed)
	})
}

// pullThenPush rebases the outgoing commits onto the remote's and pushes. A
// conflict stops it there, as any pull does.
func (a *app) pullThenPush() {
	p := &a.pushReview
	if a.actionBusy || !p.open {
		return
	}
	push, followTags := p.review.Total > 0, p.followTags
	done := tr("Pulled the latest changes")
	if push {
		done = tr("Pulled and pushed the branch")
	}
	name := p.review.Branch
	a.closePushReview()
	pull := func() {
		a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
			branch := requireBranchRemoteSession(session)
			err := branch.PullWithStrategy(ctx, repository.PullRebase)
			if !push {
				return err
			}
			if err != nil {
				return &pullPushError{err: err}
			}
			if followTags {
				err = branch.(interface{ PushFollowTags(context.Context) error }).PushFollowTags(ctx)
			} else {
				err = branch.Push(ctx)
			}
			if err != nil {
				return &pullPushError{pulled: true, err: err}
			}
			return nil
		}, a.requestPushed)
	}
	if !push {
		pull()
		return
	}
	a.guardPush(name, false, followTags, pull)
}

// confirmReviewedForcePush names what a force push removes, then does it only
// if the remote is still where the dialog showed it.
func (a *app) confirmReviewedForcePush() {
	review := a.pushReview.review
	options := repository.PushOptions{Force: true, FollowTags: a.pushReview.followTags}
	var removed []string
	for _, commit := range review.Behind[:min(len(review.Behind), 8)] {
		removed = append(removed, commit.ShortHash+"  "+shorten(commit.Subject, 72))
	}
	if more := review.BehindTotal - len(removed); more > 0 {
		removed = append(removed, trf("and %d more", more))
	}
	lead := trf("These %d commits are removed from the remote branch:", review.BehindTotal)
	if review.BehindTotal == 1 {
		lead = tr("This commit is removed from the remote branch:")
	}
	stacked := ""
	if len(review.Stack) > 0 {
		stacked = "\n\n" + trf("These branches below %s are pushed first: %s", review.Branch, strings.Join(review.Stack, ", "))
	}
	a.askConfirm(confirmRequest{
		title:        "Force Push with Lease",
		message:      trf("Replace %s on %s?", review.Target, review.Remote),
		detail:       lead + "\n\n" + strings.Join(removed, "\n") + stacked,
		confirmLabel: "Force push with lease", destructive: true,
		run: func() { a.pushTheReview(options, tr("Force-pushed the branch with a lease")) },
	})
}

// pushWarnings are what the reader should know before pushing.
func (a *app) pushWarnings() []string {
	if a.pushReview.pull {
		return a.pullWarnings()
	}
	r := a.pushReview.review
	var warnings []string
	named := func(all []string) string {
		if len(all) > pushNamesShown {
			return strings.Join(all[:pushNamesShown], ", ") + ", " + trf("and %d more", len(all)-pushNamesShown)
		}
		return strings.Join(all, ", ")
	}
	if r.BehindTotal > 0 {
		rewritten := 0
		for _, commit := range r.Behind {
			if commit.Rewritten {
				rewritten++
			}
		}
		switch {
		case rewritten == r.BehindTotal && rewritten == 1:
			warnings = append(warnings, tr("The remote's commit is an older version of one of yours, as after a rebase or an amend. Force push replaces it."))
		case rewritten == r.BehindTotal:
			warnings = append(warnings, trf("The remote's %d commits are older versions of yours, as after a rebase or an amend. Force push replaces them.", r.BehindTotal))
		case r.BehindTotal == 1:
			warnings = append(warnings, tr("The remote has a commit this branch does not. Pull it first, or force push to remove it."))
		default:
			warnings = append(warnings, trf("The remote has %d commits this branch does not. Pull them first, or force push to remove them.", r.BehindTotal))
		}
	}
	var gone []string
	for _, file := range r.Files {
		if file.AddedThenRemoved {
			gone = append(gone, file.Path)
		}
	}
	if len(gone) > 0 {
		warnings = append(warnings, trf("Added and then removed, but still published: %s", named(gone)))
	}
	if len(r.LargeFiles) > 0 {
		large := make([]string, len(r.LargeFiles))
		for i, file := range r.LargeFiles {
			large[i] = fmt.Sprintf("%s (%d MB)", file.Path, file.Size>>20)
		}
		warnings = append(warnings, trf("Very large files, which the server may refuse: %s", named(large)))
	}
	if len(r.Submodules) > 0 {
		warnings = append(warnings, trf("These submodules point at commits that are not pushed yet: %s", named(r.Submodules)))
	}
	// Pulling first pushes this branch alone.
	if len(r.Stack) > 0 && r.BehindTotal == 0 {
		warnings = append(warnings, trf("These branches below %s are pushed first: %s", r.Branch, named(r.Stack)))
	}
	if len(r.OtherAuthors) > 0 {
		warnings = append(warnings, tr("These commits are by other email addresses than the one in your Git configuration:")+" "+named(r.OtherAuthors))
	}
	if r.Total > len(r.Commits) {
		warnings = append(warnings, trf("Only the newest %d of %d commits and their files are listed.", len(r.Commits), r.Total))
	}
	if r.FilesTruncated {
		warnings = append(warnings, trf("Only the first %d files are listed.", len(r.Files)))
	}
	return warnings
}

// pushDialogSize is the dialog's usual size, or nearly the whole window.
func (a *app) pushDialogSize() s.Attr {
	return s.Dynamic(func() s.Attr {
		trackUI()
		if a.pushMaximized {
			return s.Of(s.Width(s.Percent(100)), s.MaxWidth(s.Percent(98)), s.Height(s.Percent(97)), s.MaxHeight(s.Percent(97)))
		}
		return s.Of(s.Width(1240), s.MaxWidth(s.Percent(94)), s.Height(s.Percent(86)))
	})
}

func (a *app) pushDialog() { a.reviewDialog(false) }

// pullDialog is the same dialog, opened by a pull.
func (a *app) pullDialog() { a.reviewDialog(true) }

func (a *app) reviewDialog(pull bool) {
	shown := func() bool {
		p := &a.pushReview
		return a.confirm == nil && p.open && p.pull == pull && !(p.quiet && p.loading)
	}
	label, closeLabel := "Push", "Close push dialog"
	if pull {
		label, closeLabel = "Pull", "Close pull dialog"
	}
	a.actionDialog(shown, 1240, label, a.closePushReview, func(panel, _ ui.Element) {
		panel.Style(a.pushDialogSize())
		a.dialogHeaderActions(pushIcon, a.pushHeading, func() {
			ui.DynamicOn(live(func() bool { return a.pushMaximized }), func(maximized bool) {
				toggle := func() { a.pushMaximized = !a.pushMaximized }
				if maximized {
					iconButton("Restore dialog size", "Show the dialog at its usual size", exitFullscreenIcon, nil, toggle)
					return
				}
				iconButton("Maximize dialog", "Give the dialog the whole window", fullscreenIcon, nil, toggle)
			})
		}, closeLabel, a.closePushReview)
		ui.DynamicOn(live(func() string { return strings.Join(a.pushWarnings(), "\n") }), func(all string) {
			if all == "" {
				return
			}
			ui.ScrollView().Style(s.MaxHeight(110), s.NoShrink(true), s.Padding(8, 12), s.Background(s.Palette.Warning.Alpha(0.12)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.5)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				ui.Column().Style(s.Gap(5)).Children(func() {
					for _, warning := range strings.Split(all, "\n") {
						ui.Text(warning).Style(smallText(1))
					}
				})
			})
		})
		ui.Show(live(func() bool { return a.pushReview.err != "" }), func() {
			ui.Text(live(func() string { return a.pushReview.err })).Selectable().Style(s.TextColor(s.Palette.Danger))
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(live(func() bool { return a.pushReview.loading }), func() {
				ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					reading := tr("Reading what will be pushed")
					if pull {
						reading = tr("Checking the remote…")
					}
					ui.Spinner().Label(reading)
					ui.Text(reading).Style(s.TextColor(s.Palette.TextMuted))
				})
			}, func() {
				a.pushBody()
			})
		})
		if pull {
			a.pullFooter()
		} else {
			a.pushFooter()
		}
	})
}

func (a *app) pushHeading() {
	title := tr("Push")
	if a.pushReview.pull {
		title = tr("Pull")
	}
	ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold))
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
		ui.Text(live(func() string {
			r := a.pushReview.review
			if r.Branch == "" {
				return ""
			}
			if a.pushReview.pull {
				return r.Remote + "/" + r.Target + "  →  " + r.Branch
			}
			return r.Branch + "  →  " + r.Remote + "/" + r.Target
		})).Style(s.SingleLine(true), s.MinWidth(0), s.FontWeight(s.Bold))
		badge := func(text func() string, color s.Color) {
			ui.Show(live(func() bool { return text() != "" }), func() {
				ui.Text(live(text)).Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true),
					s.TextColor(color), s.Padding(1, 8), cornerRadius(999), s.Background(color.Alpha(0.16)))
			})
		}
		badge(func() string {
			if a.pushReview.review.NewBranch {
				return tr("New branch")
			}
			return ""
		}, s.Palette.Success)
		badge(func() string {
			if a.pushReview.pull {
				if n := a.pushReview.review.BehindTotal; n > 0 {
					return trf("↓%d to pull", n)
				}
				return ""
			}
			if n := a.pushReview.review.Total; n > 0 {
				return trf("↑%d to push", n)
			}
			return ""
		}, s.Palette.Accent)
		a.pushCountChip(func() int {
			if a.pushReview.pull {
				return 1
			}
			return 0
		})
		badge(func() string {
			if a.pushReview.pull {
				if n := a.pushReview.review.Total; n > 0 {
					return trf("↑%d only here", n)
				}
				return ""
			}
			if n := a.pushReview.review.BehindTotal; n > 0 {
				return trf("↓%d on remote", n)
			}
			return ""
		}, s.Palette.Warning)
		a.pushCountChip(func() int {
			if a.pushReview.pull {
				return 0
			}
			return 1
		})
		a.pushContributorsGroups()
		ui.Show(live(func() bool { return a.pushReview.fetching }), func() {
			ui.Text(tr("Checking the remote…")).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Show(live(func() bool { return a.pushReview.fetchError != "" }), func() {
			ui.Text(tr("The remote could not be checked; this is as of the last fetch.")).
				Style(smallText(1), s.TextColor(s.Palette.Warning), s.SingleLine(true), s.MinWidth(0)).
				Tooltip(live(func() string { return a.pushReview.fetchError }))
		})
	})
}

// pushCountChip is the lines a set of changes adds in green and removes in red,
// after the badge that counts its commits. which says whether it is the
// outgoing (0) or the incoming (1) changes; nothing shows until they are read.
func (a *app) pushCountChip(which func() int) {
	counts := func() (repository.DiffCount, bool) {
		p := &a.pushReview
		if !p.counted {
			return repository.DiffCount{}, false
		}
		c := p.counts[which()]
		return c, c.Added+c.Removed > 0
	}
	ui.Show(live(func() bool { _, ok := counts(); return ok }), func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true), s.Padding(1, 8), cornerRadius(999),
			s.Background(s.Palette.Surface.Alpha(0.6))).Tooltip(live(func() string {
			c, _ := counts()
			return trf("%d files changed", c.Files)
		})).Children(func() {
			ui.Text(live(func() string { c, _ := counts(); return "+" + strconv.Itoa(c.Added) })).
				Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(s.Palette.Success))
			ui.Text(live(func() string { c, _ := counts(); return "−" + strconv.Itoa(c.Removed) })).
				Style(smallText(1), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(s.Palette.Danger))
		})
	})
}

func pushPane() ui.Element {
	return ui.Column().Style(s.MinWidth(0), s.MinHeight(0), s.Height(s.Fill), s.Gap(8), s.Padding(10),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
}

// pushBody is the commits beside the History page's commit panes, on a sash,
// with the commits folding away as the History list does.
func (a *app) pushBody() {
	if a.pushCommitsWidth == 0 {
		a.pushCommitsWidth = 340
	}
	side := func(padding s.Attr, content func()) func() {
		return func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), padding).Children(func() {
				pushPane().Style(s.Width(s.Fill)).Children(content)
			})
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		collapsiblePaneSplitNested(&a.pushCommitsWidth, &a.pushCommitsCollapsed, "Expand commits",
			side(s.Padding(0, 4, 0, 0), a.pushCommitsPane), side(s.Padding(0, 0, 0, 4), a.pushDetailPane))
	})
}

func (a *app) pushDetailPane() {
	view := a.pushDetailViewState()
	type shape struct{ none, all bool }
	ui.DynamicOn(live(func() shape {
		commit, ok := a.pushChosen()
		return shape{!ok, ok && pushShowsAll(commit)}
	}), func(now shape) {
		read := func() {
			if commit, ok := a.pushChosen(); ok && a.requestCommitDetailReads(commit, view, false) {
				redraw()
			}
		}
		read()
		ui.Watch(uiRevision().Get, func(_, _ int) { read() })
		switch {
		case now.none:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("Select a commit")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case now.all:
			ui.Text(live(func() string { return trf("All commits") + " · " + fmt.Sprint(len(a.pushReview.review.Commits)) })).
				Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
			a.diffViewOptionsWith(a.commitDetailsLayoutControl, false)
			a.commitFilesAndDiff(a.pushChosen, view)
		default:
			a.commitDetailBody(a.pushChosen, "Select a commit", nil, view)
		}
	})
}

func (a *app) pushCommitsPane() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
		paneTitle(historyIcon, "Commits")
		pillBadge(live(func() string {
			if a.pushReview.pull {
				return strconv.Itoa(a.pushReview.review.BehindTotal)
			}
			return strconv.Itoa(a.pushReview.review.Total)
		}))
		ui.Spacer().Style(s.Grow(1))
		paneCollapseButton(&a.pushCommitsCollapsed, "Collapse commits")
	})
	ui.Show(live(func() bool { return a.pushReview.pull && len(a.pushReview.review.Commits) > 0 }), func() {
		// A pull lists what comes in first, then what only this branch has.
		tabs := bindFunc(func() int { return 1 - a.pushReview.tab }, func(i int) { a.pushReview.tab = 1 - i })
		recordedInput(ui.Tabs(tabs, tr("To pull"), tr("Only here")).Element).Label(tr("Commits shown"))
	})
	ui.Show(live(func() bool { return !a.pushReview.pull && a.pushReview.review.BehindTotal > 0 }), func() {
		tabs := bindFunc(func() int { return a.pushReview.tab }, func(i int) { a.pushReview.tab = i })
		recordedInput(ui.Tabs(tabs, tr("To push"), tr("Only on remote")).Element).Label(tr("Commits shown"))
	})
	ui.DynamicOn(live(func() int { return a.pushReview.tab }), func(tab int) {
		if tab == 1 {
			a.pushBehindList()
			return
		}
		ui.Show(live(func() bool { return len(a.pushReview.review.Commits) == 0 }), func() {
			ui.Text(tr("No new commits to push.")).Style(s.TextColor(s.Palette.TextMuted), s.Padding(8))
		}, a.pushOutgoingList)
	})
}

// pushCommitRow is a commit as the History list shows it.
func (a *app) pushCommitRow(commit repository.PushCommit, badge string, listed ui.ListRow) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Padding(7, 8)).Children(func() {
		a.authorAvatarSized(commit.Commit, a.avatarSize)
		a.commitRowText(commit.Commit, listed, func() {
			if badge != "" {
				rowBadge(badge, listed.Selected)
			}
		})
	})
}

func (a *app) pushOutgoingList() {
	p := &a.pushReview
	p.commitList.Selected = &p.commitRow
	p.commitList.Chosen = a.choosePushCommit
	appList(&p.commitList, a.pushCommitItems, func(i int) int { return i }, func(i int, listed ui.ListRow) {
		switch {
		case i == pushAllCommits:
			ui.Box().Style(s.Width(s.Fill), s.Padding(9, 8)).Children(func() {
				ui.Text(tr("All commits")).Style(s.FontWeight(s.Bold))
			})
		case i < len(a.pushReview.review.Commits):
			commit := a.pushReview.review.Commits[i]
			badge := ""
			if len(commit.Parents) > 1 {
				badge = tr("merge")
			}
			a.pushCommitRow(commit, badge, listed)
		}
	}).Label(tr("Commits to push")).Style(s.Grow(1), s.MinHeight(0), s.Gap(pushRowGap))
}

func (a *app) pushBehindList() {
	p := &a.pushReview
	items := func() []int {
		items := make([]int, len(a.pushReview.review.Behind))
		for i := range items {
			items[i] = i
		}
		return items
	}
	p.behindList.Selected = &p.behindRow
	p.behindList.Chosen = func(row int) { a.pushReview.behindRow = row }
	appList(&p.behindList, items, func(i int) int { return i }, func(i int, listed ui.ListRow) {
		behind := a.pushReview.review.Behind
		if i >= len(behind) {
			return
		}
		badge := ""
		if behind[i].Rewritten {
			badge = tr("rewritten by you")
		}
		a.pushCommitRow(behind[i], badge, listed)
	}).Label(tr("Commits only on the remote")).Style(s.Grow(1), s.MinHeight(0), s.Gap(pushRowGap))
}

func (a *app) pushFooter() {
	ready := func() bool { p := &a.pushReview; return !p.loading && p.err == "" && !a.actionBusy }
	behind := func() bool { return a.pushReview.review.BehindTotal > 0 }
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		recordedInput(ui.Checkbox(bind(&a.pushReview.followTags), tr("Push tags on these commits")))
		ui.Spacer()
		ui.Show(live(func() bool { return ready() && !behind() && !a.pushWouldSend() }), func() {
			ui.Text(tr("Everything is already on the remote.")).Style(s.TextColor(s.Palette.TextMuted))
		})
		dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closePushReview))
		ui.Show(live(func() bool { return ready() && behind() }), func() {
			ui.Show(live(a.pushCanCompare), func() {
				dialogSecondaryButton(tr(rangeDiffLabel)).OnClick(handler(a.openRangeDiff))
			})
			dialogSecondaryButton(tr("Force push…")).OnClick(handler(a.confirmReviewedForcePush))
			ui.Show(live(func() bool { return a.pushReview.review.CanPull }), func() {
				ui.Show(live(func() bool { return a.pushReview.review.Total == 0 }), func() {
					navPrimaryButton(tr("Pull (rebase)")).OnClick(handler(a.pullThenPush))
				}, func() {
					navPrimaryButton(tr("Pull (rebase) & Push")).OnClick(handler(a.pullThenPush))
				})
			})
		}, func() {
			navPrimaryButton(tr("Push")).Disabled(liveBool(func() bool { return !ready() || !a.pushWouldSend() })).
				OnClick(handler(a.confirmReviewedPush))
		})
	})
}
