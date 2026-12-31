package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// chooseReleaseReplacementFile and chooseReleaseDownloadFolder are the native
// system pickers; tests can answer them without opening a desktop dialog.
var chooseReleaseReplacementFile = func(options mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(options)
}

var chooseReleaseDownloadFolder = func(options mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(options)
}

const releaseListDefaultWidth float32 = 360

// githubReleaseAssetRecord is one downloadable file attached to a release.
type githubReleaseAssetRecord struct {
	ID                 int64     `json:"id"`
	Name               string    `json:"name"`
	Size               int64     `json:"size"`
	ContentType        string    `json:"content_type"`
	DownloadCount      int       `json:"download_count"`
	BrowserDownloadURL string    `json:"browser_download_url"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// githubReleaseRecord is one GitHub release with its description and assets.
type githubReleaseRecord struct {
	ID          int64                      `json:"id"`
	TagName     string                     `json:"tag_name"`
	Name        string                     `json:"name"`
	Body        string                     `json:"body"`
	Draft       bool                       `json:"draft"`
	Prerelease  bool                       `json:"prerelease"`
	HTMLURL     string                     `json:"html_url"`
	CreatedAt   time.Time                  `json:"created_at"`
	PublishedAt *time.Time                 `json:"published_at"`
	Assets      []githubReleaseAssetRecord `json:"assets"`
}

// githubReleasesUIState is the GitHub Releases page's state. Its work context
// is cancelled whenever another repository replaces the one it read.
type githubReleasesUIState struct {
	workContext    context.Context
	cancelWork     context.CancelFunc
	waitingDetails bool

	token     uint64
	loading   bool
	loaded    bool
	errTitle  string
	err       string
	releases  []githubReleaseRecord
	selected  int
	list      listState
	listWidth float32

	actionToken uint64
	actionBusy  bool
	actionErr   string

	editOpen       bool
	editTag        string
	editTitle      string
	editBody       string
	editFailure    string
	editDoc        *mdeditor.Document
	editSource     *richtext.MarkdownSource
	editPreviewErr string

	replaceOpen    bool
	replaceTag     string
	replaceAsset   string
	replacePath    string
	replaceFailure string
	replaceCancel  context.CancelFunc

	downloadOpen      bool
	downloadTag       string
	downloadAsset     string
	downloadDir       string
	downloadFailure   string
	downloadCancel    context.CancelFunc
	downloadRepo      string
	downloadAssetURL  string
	downloadAssetSize int64
	downloadAssetType string
	downloadCommand   string
	downloadOutput    string
	downloadStarted   time.Time
	downloadFinished  time.Time
}

// resetGitHubReleases drops everything the Releases page read and cancels any
// request still running for the previous repository.
func (a *app) resetGitHubReleases() {
	if a.releases.cancelWork != nil {
		a.releases.cancelWork()
		a.releases.workContext, a.releases.cancelWork = nil, nil
	}
	a.releases.waitingDetails = false
	a.releases.token++
	a.releases.loading = false
	a.releases.loaded = false
	a.releases.errTitle, a.releases.err = "", ""
	a.releases.releases = nil
	a.releases.selected = -1
	a.releases.actionToken++
	a.releases.actionBusy = false
	a.releases.actionErr = ""
	a.releases.editOpen = false
	a.releases.editFailure = ""
	a.releases.editDoc, a.releases.editSource, a.releases.editPreviewErr = nil, nil, ""
	a.releases.replaceOpen = false
	a.releases.replacePath = ""
	a.releases.replaceFailure = ""
	if a.releases.replaceCancel != nil {
		a.releases.replaceCancel()
		a.releases.replaceCancel = nil
	}
	a.releases.downloadOpen = false
	a.releases.downloadDir = ""
	a.releases.downloadFailure = ""
	a.releases.downloadRepo = ""
	a.releases.downloadAssetURL = ""
	a.releases.downloadAssetSize = 0
	a.releases.downloadAssetType = ""
	a.releases.downloadCommand = ""
	a.releases.downloadOutput = ""
	a.releases.downloadStarted = time.Time{}
	a.releases.downloadFinished = time.Time{}
	if a.releases.downloadCancel != nil {
		a.releases.downloadCancel()
		a.releases.downloadCancel = nil
	}
}

func (a *app) releasesWorkContext() context.Context {
	state := &a.releases
	if state.workContext == nil {
		state.workContext, state.cancelWork = context.WithCancel(a.repositoryWork.Context())
	}
	return state.workContext
}

// selectedGitHubRelease is the release the detail pane shows.
func (a *app) selectedGitHubRelease() (githubReleaseRecord, bool) {
	if a.releases.selected < 0 || a.releases.selected >= len(a.releases.releases) {
		return githubReleaseRecord{}, false
	}
	return a.releases.releases[a.releases.selected], true
}

// refreshGitHubReleases rereads releases and their assets from GitHub.
func (a *app) refreshGitHubReleases() {
	a.loadGitHubReleases(true)
}

// loadGitHubReleases reads releases and their assets off the UI thread. The
// first read starts when the Releases page opens.
func (a *app) loadGitHubReleases(force bool) {
	if a.session == nil {
		return
	}
	if a.hostingNotApplied() {
		a.releases.token++
		a.releases.loading = false
		a.releases.loaded = true
		a.releases.errTitle = tr(hostingNotAppliedMessage)
		a.releases.err = ""
		a.releases.releases = nil
		a.releases.selected = -1
		a.notifyHostingNotApplied()
		return
	}
	if a.releases.loading {
		return
	}
	if a.repositoryDetailsLoading {
		a.releases.waitingDetails = true
		a.releases.loading = true
		a.releases.errTitle = ""
		a.releases.err = ""
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.releases.loaded = true
		a.releases.errTitle = "Unable to load GitHub releases"
		a.releases.err = tr("This repository session cannot access hosting requests.")
		return
	}
	a.applyHostingHints(a.session)
	selectedID := int64(0)
	if release, ok := a.selectedGitHubRelease(); ok {
		selectedID = release.ID
	} else if a.releases.selected >= 0 && a.releases.selected < len(a.releases.releases) {
		selectedID = a.releases.releases[a.releases.selected].ID
	}
	a.releases.token++
	token := a.releases.token
	generation := a.generation
	ctx := a.releasesWorkContext()
	a.releases.loading = true
	a.releases.errTitle = ""
	a.releases.err = ""
	go func() {
		defer a.recoverBackground()
		releases, err := readGitHubReleases(ctx, runner)
		if ctx.Err() != nil && err != nil {
			return
		}
		a.updateChanged(func() bool {
			if token != a.releases.token || generation != a.generation {
				return false
			}
			a.releases.loading = false
			a.releases.loaded = true
			if err != nil {
				if errors.Is(err, errReleasesNotGitHub) {
					a.releases.errTitle = "Releases are available only for GitHub repositories"
					a.releases.err = ""
				} else {
					a.releases.errTitle = "Unable to load GitHub releases"
					a.releases.err = safeError(err)
				}
				return a.workspaceTab == sectionReleases
			}
			a.releases.releases = releases
			a.releases.selected = -1
			for index := range releases {
				if (selectedID != 0 && releases[index].ID == selectedID) || (selectedID == 0 && force && index == 0) {
					a.releases.selected = index
					break
				}
			}
			if a.releases.selected < 0 && len(releases) > 0 {
				a.releases.selected = 0
			}
			return a.workspaceTab == sectionReleases
		})
	}()
}

func readGitHubReleases(ctx context.Context, runner forgeCommandSession) ([]githubReleaseRecord, error) {
	tool, err := runner.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	if tool != "gh" {
		return nil, errReleasesNotGitHub
	}
	output, err := runner.RunHostingCommand(ctx, "gh", []string{"api", "repos/{owner}/{repo}/releases?per_page=50"})
	if err != nil {
		return nil, err
	}
	var releases []githubReleaseRecord
	if err := json.Unmarshal([]byte(output), &releases); err != nil {
		return nil, fmt.Errorf("read release list: %w", err)
	}
	return releases, nil
}

var errReleasesNotGitHub = errors.New("Releases are available only for GitHub repositories")

// selectGitHubRelease chooses a release row in the list.
func (a *app) selectGitHubRelease(row int) {
	if row < 0 || row >= len(a.releases.releases) {
		return
	}
	a.releases.selected = row
	a.releases.actionErr = ""
	redraw()
}

// openReleaseEditModal fills the edit form from the chosen release.
func (a *app) openReleaseEditModal() {
	release, ok := a.selectedGitHubRelease()
	if !ok {
		return
	}
	a.releases.editOpen = true
	a.releases.editTag = release.TagName
	a.releases.editTitle = release.Name
	a.releases.editBody = release.Body
	a.releases.editFailure = ""
	a.releases.actionErr = ""
	a.prepareReleaseEditPreview()
	redraw()
}

// prepareReleaseEditPreview builds the Markdown preview document for the
// release description editor.
func (a *app) prepareReleaseEditPreview() {
	state := &a.releases
	doc := mdeditor.NewDocument("")
	source, err := richtext.NewMarkdownSourceWithOptions(doc.Rich(), nil,
		richtext.MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true})
	if err != nil {
		state.editDoc, state.editSource = nil, nil
		state.editPreviewErr = safeError(err)
		return
	}
	state.editDoc, state.editSource = doc, source
	state.editPreviewErr = ""
	a.syncReleaseEditPreview()
}

// syncReleaseEditPreview makes the preview follow the Markdown being typed on
// the left of the dialog.
func (a *app) syncReleaseEditPreview() {
	state := &a.releases
	if state.editSource == nil {
		return
	}
	state.editSource.Raw().Set(state.editBody)
	if _, err := state.editSource.Sync(); err != nil {
		state.editPreviewErr = safeError(err)
		return
	}
	state.editPreviewErr = ""
}

// submitReleaseEdit writes a release's title and description back to GitHub.
func (a *app) submitReleaseEdit() {
	if a.session == nil || a.releases.actionBusy {
		return
	}
	tag := strings.TrimSpace(a.releases.editTag)
	if tag == "" {
		a.releases.editFailure = tr("Release tag is missing.")
		redraw()
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.releases.editFailure = tr("This repository session cannot access hosting requests.")
		redraw()
		return
	}
	args := []string{"release", "edit", tag, "--notes", a.releases.editBody}
	if title := strings.TrimSpace(a.releases.editTitle); title != "" {
		args = append(args, "--title", title)
	}
	a.applyHostingHints(a.session)
	a.releases.actionToken++
	token := a.releases.actionToken
	generation := a.generation
	a.releases.actionBusy = true
	a.releases.actionErr = ""
	a.releases.editFailure = ""
	redraw()
	ctx := a.releasesWorkContext()
	go func() {
		defer a.recoverBackground()
		_, err := runner.RunHostingCommand(ctx, "gh", args)
		if ctx.Err() != nil && err != nil {
			return
		}
		a.updateChanged(func() bool {
			if token != a.releases.actionToken || generation != a.generation {
				return false
			}
			a.releases.actionBusy = false
			if err != nil {
				message := safeError(err)
				a.releases.editFailure = message
				a.releases.actionErr = message
				return true
			}
			a.releases.editOpen = false
			a.releases.editFailure = ""
			a.releases.editDoc, a.releases.editSource, a.releases.editPreviewErr = nil, nil, ""
			a.notify("success", "Release description updated", "")
			a.loadGitHubReleases(true)
			return true
		})
	}()
}

// openReleaseAssetReplaceModal opens the system file chooser for an asset.
func (a *app) openReleaseAssetReplaceModal(assetName string) {
	if a.session == nil || a.releases.actionBusy {
		return
	}
	release, ok := a.selectedGitHubRelease()
	if !ok {
		return
	}
	a.releases.replaceOpen = true
	a.releases.replaceTag = release.TagName
	a.releases.replaceAsset = assetName
	a.releases.replacePath = ""
	a.releases.replaceFailure = ""
	a.releases.actionErr = ""
	a.releases.actionBusy = true
	redraw()
	a.startReleaseAssetReplacePicker()
}

// retryReleaseAssetReplace asks for another replacement file after a failed
// or canceled transfer.
func (a *app) retryReleaseAssetReplace() {
	if a.session == nil || a.releases.actionBusy || !a.releases.replaceOpen {
		return
	}
	a.releases.replacePath = ""
	a.releases.replaceFailure = ""
	a.releases.actionBusy = true
	redraw()
	a.startReleaseAssetReplacePicker()
}

// cancelReleaseAssetReplace closes the replacement dialog and ignores a picker
// or upload that is still running.
func (a *app) cancelReleaseAssetReplace() {
	if a.releases.replaceCancel != nil {
		a.releases.replaceCancel()
		a.releases.replaceCancel = nil
	}
	a.releases.actionToken++
	a.releases.actionBusy = false
	a.releases.replaceOpen = false
	a.releases.replacePath = ""
	a.releases.replaceFailure = ""
	redraw()
}

func validReleaseAssetName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name
}

// startReleaseAssetReplacePicker shows the native file chooser and uploads the
// chosen file in place of the existing asset once selected.
func (a *app) startReleaseAssetReplacePicker() {
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.releases.actionBusy = false
		a.releases.replaceFailure = tr("This repository session cannot access hosting requests.")
		redraw()
		return
	}
	tag := strings.TrimSpace(a.releases.replaceTag)
	assetName := strings.TrimSpace(a.releases.replaceAsset)
	if tag == "" || !validReleaseAssetName(assetName) {
		a.releases.actionBusy = false
		a.releases.replaceFailure = tr("Choose an asset to replace.")
		redraw()
		return
	}
	a.applyHostingHints(a.session)
	a.releases.actionToken++
	token := a.releases.actionToken
	generation := a.generation
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Choose a file to replace the release asset"),
		ButtonLabel: tr("Choose"),
	}
	ctx, cancel := context.WithCancel(a.releasesWorkContext())
	a.releases.replaceCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		paths, err := chooseReleaseReplacementFile(options)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			a.finishReleaseAssetReplace(token, generation, err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		path := ""
		if len(paths) > 0 {
			path = strings.TrimSpace(paths[0])
		}
		if path == "" {
			a.updateChanged(func() bool {
				if token != a.releases.actionToken || generation != a.generation {
					return false
				}
				a.releases.actionBusy = false
				a.releases.replaceOpen = false
				a.releases.replaceFailure = ""
				a.releases.replaceCancel = nil
				return true
			})
			return
		}
		confirmed := make(chan bool, 1)
		a.updateChanged(func() bool {
			if token != a.releases.actionToken || generation != a.generation {
				confirmed <- false
				return false
			}
			if !a.releases.replaceOpen {
				a.releases.actionBusy = false
				a.releases.replacePath = ""
				a.releases.replaceCancel = nil
				confirmed <- false
				return true
			}
			a.releases.replacePath = path
			confirmed <- true
			return true
		})
		proceed := false
		select {
		case proceed = <-confirmed:
		case <-ctx.Done():
			return
		}
		if !proceed || ctx.Err() != nil {
			return
		}
		uploadPath := path
		tempDir := ""
		if err := validateReleaseUploadFile(path); err != nil {
			a.finishReleaseAssetReplace(token, generation, err)
			return
		}
		if filepath.Base(path) != assetName {
			var err error
			tempDir, err = os.MkdirTemp("", "lazygitgo-release-*")
			if err == nil {
				uploadPath = filepath.Join(tempDir, assetName)
				err = copyReleaseFile(path, uploadPath)
			}
			if err != nil {
				if tempDir != "" {
					_ = os.RemoveAll(tempDir)
				}
				a.finishReleaseAssetReplace(token, generation, err)
				return
			}
		}
		if tempDir != "" {
			defer os.RemoveAll(tempDir)
		}
		_, err = runner.RunHostingCommand(ctx, "gh", []string{"release", "upload", tag, uploadPath, "--clobber"})
		if ctx.Err() != nil && err != nil {
			return
		}
		a.finishReleaseAssetReplace(token, generation, err)
	}()
}

func (a *app) finishReleaseAssetReplace(token uint64, generation uint64, err error) {
	a.updateChanged(func() bool {
		if token != a.releases.actionToken || generation != a.generation {
			return false
		}
		a.releases.actionBusy = false
		a.releases.replaceCancel = nil
		if err != nil {
			message := safeError(err)
			a.releases.replaceFailure = message
			a.releases.actionErr = message
			return true
		}
		a.releases.replaceOpen = false
		a.releases.replacePath = ""
		a.releases.replaceFailure = ""
		a.notify("success", "Release asset replaced", "")
		a.loadGitHubReleases(true)
		return true
	})
}

func validateReleaseUploadFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s", tr("Choose a file, not a folder."))
	}
	return nil
}

func copyReleaseFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		return err
	}
	return output.Close()
}

// openReleaseDownloadModal opens the system folder chooser for an asset.
func (a *app) openReleaseDownloadModal(assetName string) {
	if a.session == nil || a.releases.actionBusy {
		return
	}
	release, ok := a.selectedGitHubRelease()
	if !ok {
		return
	}
	directory := ""
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		directory = filepath.Join(home, "Downloads")
	}
	a.releases.downloadOpen = true
	a.releases.downloadTag = release.TagName
	a.releases.downloadAsset = assetName
	a.releases.downloadDir = ""
	a.releases.downloadFailure = ""
	a.releases.actionErr = ""
	a.releases.downloadRepo = releaseRepositoryName(release)
	a.releases.downloadAssetURL = ""
	a.releases.downloadAssetSize = 0
	a.releases.downloadAssetType = ""
	for _, asset := range release.Assets {
		if asset.Name == assetName {
			a.releases.downloadAssetURL = asset.BrowserDownloadURL
			a.releases.downloadAssetSize = asset.Size
			a.releases.downloadAssetType = asset.ContentType
			break
		}
	}
	a.releases.downloadCommand = releaseDownloadCommand(release.TagName, assetName, "")
	a.releases.downloadOutput = ""
	a.releases.downloadStarted = time.Now()
	a.releases.downloadFinished = time.Time{}
	a.releases.actionBusy = true
	redraw()
	a.startReleaseDownloadPicker(directory)
}

// retryReleaseDownload asks for another download folder after a failed or
// canceled transfer.
func (a *app) retryReleaseDownload() {
	if a.session == nil || a.releases.actionBusy || !a.releases.downloadOpen {
		return
	}
	a.releases.downloadDir = ""
	a.releases.downloadFailure = ""
	a.releases.downloadOutput = ""
	a.releases.downloadCommand = releaseDownloadCommand(a.releases.downloadTag, a.releases.downloadAsset, "")
	a.releases.downloadStarted = time.Now()
	a.releases.downloadFinished = time.Time{}
	a.releases.actionBusy = true
	redraw()
	directory := ""
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		directory = filepath.Join(home, "Downloads")
	}
	a.startReleaseDownloadPicker(directory)
}

// cancelReleaseDownload closes the download dialog and ignores a picker or
// download that is still running.
func (a *app) cancelReleaseDownload() {
	if a.releases.downloadCancel != nil {
		a.releases.downloadCancel()
		a.releases.downloadCancel = nil
	}
	a.releases.actionToken++
	a.releases.actionBusy = false
	a.releases.downloadOpen = false
	a.releases.downloadDir = ""
	a.releases.downloadFailure = ""
	a.releases.downloadOutput = ""
	a.releases.downloadCommand = ""
	a.releases.downloadStarted = time.Time{}
	a.releases.downloadFinished = time.Time{}
	redraw()
}

// startReleaseDownloadPicker shows the native folder chooser and downloads the
// chosen asset into the selected folder.
func (a *app) startReleaseDownloadPicker(defaultFolder string) {
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.releases.actionBusy = false
		a.releases.downloadFailure = tr("This repository session cannot access hosting requests.")
		redraw()
		return
	}
	tag := strings.TrimSpace(a.releases.downloadTag)
	assetName := strings.TrimSpace(a.releases.downloadAsset)
	if tag == "" || !validReleaseAssetName(assetName) {
		a.releases.actionBusy = false
		a.releases.downloadFailure = tr("Choose an asset to download.")
		redraw()
		return
	}
	a.applyHostingHints(a.session)
	a.releases.actionToken++
	token := a.releases.actionToken
	generation := a.generation
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Choose a folder to download the release asset into"),
		ButtonLabel: tr("Choose"),
		Directory:   true,
		DefaultPath: defaultFolder,
	}
	ctx, cancel := context.WithCancel(a.releasesWorkContext())
	a.releases.downloadCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		paths, err := chooseReleaseDownloadFolder(options)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			a.finishReleaseDownload(token, generation, assetName, "", err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		directory := ""
		if len(paths) > 0 {
			directory = strings.TrimSpace(paths[0])
		}
		if directory == "" {
			a.updateChanged(func() bool {
				if token != a.releases.actionToken || generation != a.generation {
					return false
				}
				a.releases.actionBusy = false
				a.releases.downloadOpen = false
				a.releases.downloadFailure = ""
				a.releases.downloadCancel = nil
				return true
			})
			return
		}
		confirmed := make(chan bool, 1)
		a.updateChanged(func() bool {
			if token != a.releases.actionToken || generation != a.generation {
				confirmed <- false
				return false
			}
			if !a.releases.downloadOpen {
				a.releases.actionBusy = false
				a.releases.downloadDir = ""
				a.releases.downloadCancel = nil
				confirmed <- false
				return true
			}
			a.releases.downloadDir = directory
			a.releases.downloadCommand = releaseDownloadCommand(tag, assetName, directory)
			confirmed <- true
			return true
		})
		proceed := false
		select {
		case proceed = <-confirmed:
		case <-ctx.Done():
			return
		}
		if !proceed || ctx.Err() != nil {
			return
		}
		var output string
		err = os.MkdirAll(directory, 0o755)
		if err == nil {
			output, err = runner.RunHostingCommand(ctx, "gh", []string{"release", "download", tag, "--pattern", assetName, "--dir", directory, "--clobber"})
		}
		if ctx.Err() != nil && err != nil {
			return
		}
		a.finishReleaseDownload(token, generation, assetName, output, err)
	}()
}

func (a *app) finishReleaseDownload(token uint64, generation uint64, assetName string, output string, err error) {
	a.updateChanged(func() bool {
		if token != a.releases.actionToken || generation != a.generation {
			return false
		}
		a.releases.actionBusy = false
		a.releases.downloadCancel = nil
		a.releases.downloadFinished = time.Now()
		if err != nil {
			message := safeError(err)
			a.releases.downloadFailure = message
			a.releases.actionErr = message
			a.releases.downloadOutput = strings.TrimSpace(output)
			return true
		}
		destination := a.releases.downloadDir
		a.releases.downloadOpen = false
		a.releases.downloadDir = ""
		a.releases.downloadFailure = ""
		a.releases.downloadOutput = ""
		a.notify("success", "Release asset downloaded", filepath.Join(destination, assetName))
		return true
	})
}

// releaseDownloadCommand is the gh invocation the download dialog runs or ran.
func releaseDownloadCommand(tag, asset, directory string) string {
	if strings.TrimSpace(directory) == "" {
		directory = "<" + tr("Download folder") + ">"
	}
	return fmt.Sprintf("gh release download %s --pattern %s --dir %s --clobber", tag, asset, directory)
}

// releaseRepositoryName is owner/repo read from a release's GitHub page.
func releaseRepositoryName(release githubReleaseRecord) string {
	raw := strings.TrimSpace(release.HTMLURL)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 {
		return raw
	}
	return parsed.Host + "/" + parts[0] + "/" + parts[1]
}

// releaseDownloadReport is the complete detail block the download dialog shows,
// also copied by its troubleshooting button.
func (a *app) releaseDownloadReport() string {
	state := &a.releases
	release, _ := a.selectedGitHubRelease()
	title := release.Name
	if title == "" {
		title = state.downloadTag
	}
	status := tr("Choosing a folder")
	switch {
	case state.downloadFailure != "":
		status = tr("Failed")
	case state.actionBusy && state.downloadDir != "":
		status = tr("Downloading")
	case state.actionBusy:
		status = tr("Choosing a folder")
	case !state.downloadFinished.IsZero():
		status = tr("Completed")
	}
	lines := []string{
		tr("Release") + ": " + state.downloadTag + " (" + title + ")",
		tr("Repository") + ": " + state.downloadRepo,
		tr("Asset") + ": " + state.downloadAsset,
		tr("Size") + ": " + formatReleaseSize(state.downloadAssetSize),
		tr("Type") + ": " + state.downloadAssetType,
		tr("Release URL") + ": " + release.HTMLURL,
		tr("Download URL") + ": " + state.downloadAssetURL,
		tr("Download folder") + ": " + state.downloadDir,
		tr("Destination file") + ": " + releaseDestinationFile(state.downloadDir, state.downloadAsset),
		tr("Download command") + ": " + state.downloadCommand,
		tr("Status") + ": " + status,
		tr("Started") + ": " + formatReleaseTime(state.downloadStarted),
	}
	if !state.downloadFinished.IsZero() {
		lines = append(lines, tr("Finished")+": "+formatReleaseTime(state.downloadFinished))
	}
	if state.downloadFailure != "" {
		lines = append(lines, tr("Error")+": "+state.downloadFailure)
	}
	if state.downloadOutput != "" {
		lines = append(lines, tr("Command output")+":\n"+state.downloadOutput)
	}
	return strings.Join(lines, "\n")
}

func releaseDestinationFile(directory, asset string) string {
	if strings.TrimSpace(directory) == "" {
		return ""
	}
	return filepath.Join(directory, asset)
}

func formatReleaseTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}
