package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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

	editOpen    bool
	editTag     string
	editTitle   string
	editBody    string
	editFailure string

	replaceOpen    bool
	replaceTag     string
	replaceAsset   string
	replacePath    string
	replaceFailure string

	downloadOpen    bool
	downloadTag     string
	downloadAsset   string
	downloadDir     string
	downloadFailure string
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
	a.releases.replaceOpen = false
	a.releases.replaceFailure = ""
	a.releases.downloadOpen = false
	a.releases.downloadFailure = ""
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
	redraw()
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
			a.notify("success", "Release description updated", "")
			a.loadGitHubReleases(true)
			return true
		})
	}()
}

// openReleaseAssetReplaceModal opens the replacement form for an asset.
func (a *app) openReleaseAssetReplaceModal(assetName string) {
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
	redraw()
}

func validReleaseAssetName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name
}

// submitReleaseAssetReplace uploads a local file in place of an asset,
// keeping the existing asset name even when the local file is named
// differently.
func (a *app) submitReleaseAssetReplace() {
	if a.session == nil || a.releases.actionBusy {
		return
	}
	tag := strings.TrimSpace(a.releases.replaceTag)
	assetName := strings.TrimSpace(a.releases.replaceAsset)
	path := strings.TrimSpace(a.releases.replacePath)
	if tag == "" || !validReleaseAssetName(assetName) {
		a.releases.replaceFailure = tr("Choose an asset to replace.")
		redraw()
		return
	}
	if path == "" {
		a.releases.replaceFailure = tr("Enter the path of the replacement file.")
		redraw()
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.releases.replaceFailure = tr("This repository session cannot access hosting requests.")
		redraw()
		return
	}
	localPath := expandReleaseLocalPath(path)
	a.applyHostingHints(a.session)
	a.releases.actionToken++
	token := a.releases.actionToken
	generation := a.generation
	a.releases.actionBusy = true
	a.releases.actionErr = ""
	a.releases.replaceFailure = ""
	redraw()
	ctx := a.releasesWorkContext()
	go func() {
		defer a.recoverBackground()
		uploadPath := localPath
		tempDir := ""
		if err := validateReleaseUploadFile(localPath); err != nil {
			a.finishReleaseAssetReplace(token, generation, err)
			return
		}
		if filepath.Base(localPath) != assetName {
			var err error
			tempDir, err = os.MkdirTemp("", "lazygitgo-release-*")
			if err == nil {
				uploadPath = filepath.Join(tempDir, assetName)
				err = copyReleaseFile(localPath, uploadPath)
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
		_, err := runner.RunHostingCommand(ctx, "gh", []string{"release", "upload", tag, uploadPath, "--clobber"})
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
		if err != nil {
			message := safeError(err)
			a.releases.replaceFailure = message
			a.releases.actionErr = message
			return true
		}
		a.releases.replaceOpen = false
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

// openReleaseDownloadModal opens the download form for an asset.
func (a *app) openReleaseDownloadModal(assetName string) {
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
	a.releases.downloadDir = directory
	a.releases.downloadFailure = ""
	a.releases.actionErr = ""
	redraw()
}

// submitReleaseDownload downloads one release asset into a local folder.
func (a *app) submitReleaseDownload() {
	if a.session == nil || a.releases.actionBusy {
		return
	}
	tag := strings.TrimSpace(a.releases.downloadTag)
	assetName := strings.TrimSpace(a.releases.downloadAsset)
	directory := strings.TrimSpace(a.releases.downloadDir)
	if tag == "" || !validReleaseAssetName(assetName) {
		a.releases.downloadFailure = tr("Choose an asset to download.")
		redraw()
		return
	}
	if directory == "" {
		a.releases.downloadFailure = tr("Enter a download folder.")
		redraw()
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.releases.downloadFailure = tr("This repository session cannot access hosting requests.")
		redraw()
		return
	}
	destination := expandReleaseLocalPath(directory)
	a.applyHostingHints(a.session)
	a.releases.actionToken++
	token := a.releases.actionToken
	generation := a.generation
	a.releases.actionBusy = true
	a.releases.actionErr = ""
	a.releases.downloadFailure = ""
	redraw()
	ctx := a.releasesWorkContext()
	go func() {
		defer a.recoverBackground()
		err := os.MkdirAll(destination, 0o755)
		if err == nil {
			_, err = runner.RunHostingCommand(ctx, "gh", []string{"release", "download", tag, "--pattern", assetName, "--dir", destination, "--clobber"})
		}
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
				a.releases.downloadFailure = message
				a.releases.actionErr = message
				return true
			}
			a.releases.downloadOpen = false
			a.releases.downloadFailure = ""
			a.notify("success", "Release asset downloaded", filepath.Join(destination, assetName))
			return true
		})
	}()
}

func expandReleaseLocalPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if value == "~" || strings.HasPrefix(value, "~/") || strings.HasPrefix(value, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if value == "~" {
				return home
			}
			return filepath.Join(home, value[2:])
		}
	}
	return filepath.Clean(value)
}
