package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// releasesView is the GitHub Releases workspace page: releases on the left
// and the chosen release's description and assets on the right.
func (a *app) releasesView() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(&a.releases.listWidth, &a.workspacePaneCollapsed[sectionReleases],
			"Expand list pane", a.releasesListPane, a.releasesDetailPane)
	})
}

type releasesListSnapshot struct {
	token    uint64
	loading  bool
	loaded   bool
	errTitle string
	errText  string
	count    int
}

func (a *app) releasesListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			paneTitle(releasesIcon, "Releases")
			ui.Spacer()
			listRefreshButton(listRefresh{
				label:   "Refresh releases",
				tooltip: "Read GitHub releases again",
				busy:    func() bool { return a.releases.loading },
				run:     a.refreshGitHubReleases,
			})
			paneCollapseButton(&a.workspacePaneCollapsed[sectionReleases], "Collapse list pane")
		})
		ui.DynamicOn(live(func() releasesListSnapshot {
			return releasesListSnapshot{
				token:    a.releases.token,
				loading:  a.releases.loading,
				loaded:   a.releases.loaded,
				errTitle: a.releases.errTitle,
				errText:  a.releases.err,
				count:    len(a.releases.releases),
			}
		}), func(state releasesListSnapshot) {
			switch {
			case state.errTitle != "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr(state.errTitle)).Style(s.TextColor(s.Palette.Danger))
					if state.errText != "" {
						ui.Text(state.errText).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
					}
					navButton(tr("Retry")).OnClick(handler(func() {
						a.releases.loaded = false
						a.refreshGitHubReleases()
						redraw()
					}))
				})
			case state.loading && state.count == 0:
				loadingPane("Loading releases", "Loading releases…")
			case state.count == 0:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("No releases yet.")).Style(s.TextColor(s.Palette.TextMuted))
				})
			default:
				a.releases.list.Chosen = a.selectGitHubRelease
				list := a.keyboardList(&a.releases.list, func() []githubReleaseRecord { return a.releases.releases },
					func(release githubReleaseRecord) int64 { return release.ID }, a.releaseRow)
				list.Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
			}
		})
	})
}

func (a *app) releaseRow(release githubReleaseRecord, row ui.ListRow) {
	choose := func() {
		if a.releases.selected != row.Index() {
			a.selectGitHubRelease(row.Index())
		}
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.MinWidth(0), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(7, 8+scrollbarGutter(t), 7, 8)
	}))
	element.Children(func() {
		ui.Icon(releasesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			title := release.Name
			if title == "" {
				title = release.TagName
			}
			ui.Text(title).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(title)
			secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
			ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Align(s.Center)).Children(func() {
				ui.Text(release.TagName).Style(secondary, s.SingleLine(true), s.MinWidth(0))
				if release.Draft {
					ui.Text(tr("Draft")).Style(secondary)
				}
				if release.Prerelease {
					ui.Text(tr("Pre-release")).Style(secondary)
				}
				ui.Text(trf("%d assets", len(release.Assets))).Style(secondary)
				if !release.CreatedAt.IsZero() {
					ui.Text(relTime(release.CreatedAt.Unix())).Style(secondary)
				}
			})
		})
	})
	element.OnClick(handler(func() {
		choose()
		a.releases.list.Focus()
	}))
	element.ObserveInput(a.rightClickChooses(handler(choose)))
}

type releaseDetailSnapshot struct {
	token      uint64
	releaseID  int64
	assetCount int
	bodyLen    int
	busy       bool
	err        string
}

func (a *app) releasesDetailPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(func() {
		ui.DynamicOn(live(func() releaseDetailSnapshot {
			snapshot := releaseDetailSnapshot{
				token: a.releases.token,
				busy:  a.releases.actionBusy,
				err:   a.releases.actionErr,
			}
			if release, ok := a.selectedGitHubRelease(); ok {
				snapshot.releaseID = release.ID
				snapshot.assetCount = len(release.Assets)
				snapshot.bodyLen = len(release.Body)
			}
			return snapshot
		}), func(state releaseDetailSnapshot) {
			release, hasRelease := a.selectedGitHubRelease()
			switch {
			case state.releaseID == 0 || !hasRelease:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(releasesIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Select a release")).Style(s.FontWeight(s.Bold))
					ui.Text(tr("Choose a release on the left to see its description and assets.")).
						Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			default:
				a.releaseDetail(release, state)
			}
		})
	})
}

func (a *app) releaseDetail(release githubReleaseRecord, state releaseDetailSnapshot) {
	title := release.Name
	if title == "" {
		title = release.TagName
	}
	url := strings.TrimSpace(release.HTMLURL)
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true), s.MinWidth(0)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(16), s.SingleLine(true), s.MinWidth(0)).Tooltip(title)
			meta := []string{release.TagName}
			if release.Draft {
				meta = append(meta, tr("Draft"))
			}
			if release.Prerelease {
				meta = append(meta, tr("Pre-release"))
			}
			if !release.CreatedAt.IsZero() {
				meta = append(meta, relTime(release.CreatedAt.Unix()))
			}
			ui.Text(strings.Join(meta, " · ")).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
		})
		iconTextButtonState("Copy browser link", "Copy this release's browser link", copyIcon, false,
			func() bool { return url == "" || !ui.SafeToOpen(url) }, func() {
				a.notifyCopied(a.services, "release browser link", url)
			})
		iconTextButtonState("Open in browser", "Open this release on GitHub", externalLinkIcon, false,
			func() bool { return url == "" || !ui.SafeToOpen(url) || a.openExternalURL == nil }, func() {
				if a.openExternalURL != nil && ui.SafeToOpen(url) {
					a.openExternalURL(url)
				}
			})
		iconTextButtonState("Edit description", "Edit this release's title and description", editIcon, false,
			func() bool { return state.busy }, a.openReleaseEditModal)
	})
	if state.err != "" {
		ui.Text(state.err).Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
	}
	ui.Divider()
	ui.Text(tr("Description")).Style(s.FontWeight(s.Bold), smallText(-1))
	if strings.TrimSpace(release.Body) == "" {
		ui.Text(tr("No release description yet.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	} else {
		ui.ScrollView().Style(s.MaxHeight(240), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				a.readMarkdown(release.Body, hostedReading{onLink: a.markdownLinks(release.HTMLURL)})
			})
		})
	}
	ui.Divider()
	ui.Text(tr("Assets")).Style(s.FontWeight(s.Bold), smallText(-1))
	if len(release.Assets) == 0 {
		ui.Text(tr("No assets attached to this release.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		return
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			for _, asset := range release.Assets {
				asset := asset
				a.releaseAssetCard(asset, state.busy)
			}
		})
	})
}

func (a *app) releaseAssetCard(asset githubReleaseAssetRecord, busy bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
			ui.Icon(downloadIcon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(asset.Name).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(asset.Name)
				meta := []string{formatReleaseSize(asset.Size), trf("%d downloads", asset.DownloadCount)}
				if strings.TrimSpace(asset.ContentType) != "" {
					meta = append(meta, asset.ContentType)
				}
				ui.Text(strings.Join(meta, " · ")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			iconTextButtonState("Replace", "Replace this release asset with a local file", uploadIcon, false,
				func() bool { return busy }, func() { a.openReleaseAssetReplaceModal(asset.Name) })
			downloadURL := strings.TrimSpace(asset.BrowserDownloadURL)
			iconTextButtonState("Copy download link", "Copy this asset's direct download link", copyIcon, false,
				func() bool { return downloadURL == "" || !ui.SafeToOpen(downloadURL) }, func() {
					a.notifyCopied(a.services, "release asset download link", downloadURL)
				})
			iconTextButtonState("Download", "Download this release asset to a local folder", downloadIcon, false,
				func() bool { return busy }, func() { a.openReleaseDownloadModal(asset.Name) })
		})
	})
}

func formatReleaseSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	value := float64(size)
	for _, unit := range units {
		value /= 1024
		if value < 1024 || unit == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%d B", size)
}

// releaseEditModal changes a release's title and description in a large
// side-by-side editor: Markdown source on the left, live preview on the right.
func (a *app) releaseEditModal() {
	a.repositoryFormModal(&a.releases.editOpen, 1120, "Edit release description",
		"Edit Markdown on the left and preview it on the right", editIcon, func() {
			ui.Column().Style(s.Gap(12), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
					ui.Text(trf("Release %s", a.releases.editTag)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
					title := ui.TextInput(bind(&a.releases.editTitle))
					title.Placeholder(tr("Release title")).Label(tr("Release title")).Style(s.Grow(1), s.MinWidth(0))
					recordedField(title.Element)
				})
				ui.Row().Style(s.Width(s.Fill), s.Height(560), s.Gap(12), s.MinWidth(0), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(0), s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(6)).Children(func() {
						ui.Text(tr("Markdown editor")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
						ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
							area := ui.TextArea(bindFunc(func() string {
								return a.releases.editBody
							}, func(value string) {
								a.releases.editBody = value
								a.syncReleaseEditPreview()
							}))
							area.Placeholder(tr("Describe what changed in this release")).
								Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
						})
					})
					ui.Column().Style(s.Width(0), s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(6)).Children(func() {
						ui.Text(tr("Markdown preview")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
						ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0),
							s.Padding(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8)).Children(func() {
							a.releaseEditPreview()
						})
					})
				})
				ui.Show(live(func() bool { return a.releases.editFailure != "" }), func() {
					ui.Text(live(func() string { return a.releases.editFailure })).
						Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() {
						a.releases.editOpen = false
						redraw()
					}))
					navPrimaryButton(tr("Save changes")).
						Disabled(liveBool(func() bool { return a.releases.actionBusy })).
						OnClick(handler(a.submitReleaseEdit))
				})
			})
		})
}

// releaseEditPreview shows the Markdown source as rendered rich text.
func (a *app) releaseEditPreview() {
	ui.DynamicOn(live(func() string { return a.releases.editPreviewErr }), func(previewErr string) {
		if previewErr != "" {
			ui.Text(previewErr).Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
			return
		}
		if a.releases.editDoc == nil {
			return
		}
		view := mdeditor.Editor(a.releases.editDoc, mdeditor.Options{
			Preset:     mdeditor.Simple,
			Label:      tr("Markdown preview"),
			ReadOnly:   true,
			LineHeight: a.markdownLineHeight(),
			FontSize:   a.markdownFontSize(),
			Messages:   markdownEditorMessages(),
		})
		view.Root.Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0))
	})
}

// releaseTransferStatus is the progress shown while a native picker or a
// release transfer is running.
type releaseTransferStatus struct {
	busy     bool
	path     string
	failure  string
	command  string
	output   string
	started  time.Time
	finished time.Time
}

// releaseAssetReplaceModal shows the system file chooser's progress for
// replacing an existing asset.
func (a *app) releaseAssetReplaceModal() {
	a.repositoryFormModalClosable(&a.releases.replaceOpen, 560, "Replace release asset",
		"Upload a local file in place of an existing GitHub release asset", uploadIcon, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Text(trf("The replacement keeps the existing asset name “%s”.", a.releases.replaceAsset)).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
				ui.Text(trf("Release %s", a.releases.replaceTag)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
				ui.DynamicOn(live(func() releaseTransferStatus {
					return releaseTransferStatus{
						busy:    a.releases.actionBusy,
						path:    a.releases.replacePath,
						failure: a.releases.replaceFailure,
					}
				}), func(state releaseTransferStatus) {
					switch {
					case state.failure != "":
						ui.Text(state.failure).Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
					case state.path != "":
						ui.Column().Style(s.Gap(4), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
							ui.Text(tr("Replacement file")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
							ui.Text(state.path).Style(s.Width(s.Fill), s.MinWidth(0)).Selectable()
							if state.busy {
								ui.Text(tr("Uploading the replacement file…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
							}
						})
					default:
						ui.Text(tr("Opening the file chooser…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					}
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.cancelReleaseAssetReplace))
					ui.Show(live(func() bool {
						return !a.releases.actionBusy && a.releases.replaceFailure != ""
					}), func() {
						navPrimaryButton(tr("Choose file again")).OnClick(handler(a.retryReleaseAssetReplace))
					})
				})
			})
		}, a.cancelReleaseAssetReplace)
}

// releaseDownloadModal shows the system folder chooser's progress and every
// detail of the download, so a failure can be told apart and copied.
func (a *app) releaseDownloadModal() {
	a.repositoryFormModalClosable(&a.releases.downloadOpen, 620, "Download release asset",
		"Download a GitHub release asset into a local folder", downloadIcon, func() {
			ui.Column().Style(s.Gap(10)).Children(func() {
				ui.Text(trf("Download “%s” from release %s.", a.releases.downloadAsset, a.releases.downloadTag)).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
				field := func(label, value string) {
					if strings.TrimSpace(value) == "" {
						return
					}
					ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
						ui.Text(label).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
						ui.Text(value).Style(s.Width(s.Fill), s.MinWidth(0)).Selectable()
					})
				}
				ui.ScrollView().Style(s.MaxHeight(320), s.MinWidth(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Gap(8), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
						title := ""
						if release, ok := a.selectedGitHubRelease(); ok {
							title = release.Name
							field(tr("Release URL"), release.HTMLURL)
						}
						if title != "" && title != a.releases.downloadTag {
							field(tr("Release"), a.releases.downloadTag+" ("+title+")")
						} else {
							field(tr("Release"), a.releases.downloadTag)
						}
						field(tr("Repository"), a.releases.downloadRepo)
						field(tr("Asset"), a.releases.downloadAsset)
						field(tr("Size"), formatReleaseSize(a.releases.downloadAssetSize))
						field(tr("Type"), a.releases.downloadAssetType)
						field(tr("Download URL"), a.releases.downloadAssetURL)
						ui.DynamicOn(live(func() releaseTransferStatus {
							return releaseTransferStatus{
								busy:     a.releases.actionBusy,
								path:     a.releases.downloadDir,
								failure:  a.releases.downloadFailure,
								command:  a.releases.downloadCommand,
								output:   a.releases.downloadOutput,
								started:  a.releases.downloadStarted,
								finished: a.releases.downloadFinished,
							}
						}), func(state releaseTransferStatus) {
							status := tr("Choosing a folder")
							switch {
							case state.failure != "":
								status = tr("Failed")
							case state.busy && state.path != "":
								status = tr("Downloading")
							case state.busy:
								status = tr("Choosing a folder")
							case !state.finished.IsZero():
								status = tr("Completed")
							}
							field(tr("Status"), status)
							field(tr("Download folder"), state.path)
							field(tr("Destination file"), releaseDestinationFile(state.path, a.releases.downloadAsset))
							field(tr("Download command"), state.command)
							field(tr("Started"), formatReleaseTime(state.started))
							field(tr("Finished"), formatReleaseTime(state.finished))
							if !state.started.IsZero() {
								end := state.finished
								if end.IsZero() && state.busy {
									end = time.Now()
								}
								if !end.IsZero() {
									elapsed := end.Sub(state.started)
									if elapsed < 0 {
										elapsed = 0
									}
									field(tr("Elapsed"), elapsed.Round(time.Second).String())
								}
							}
							if state.failure != "" {
								ui.Text(tr("Error")).Style(s.TextColor(s.Palette.Danger), smallText(1))
								ui.Text(state.failure).Style(s.TextColor(s.Palette.Danger), s.Width(s.Fill), s.MinWidth(0)).Selectable()
							}
							if state.output != "" {
								field(tr("Command output"), state.output)
							}
							if state.busy && state.path == "" {
								ui.Text(tr("Opening the folder chooser…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
							}
						})
					})
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					iconTextButton("Copy troubleshooting info", "Copy all download details for troubleshooting", copyIcon, false, func() {
						a.notifyCopied(a.services, "download troubleshooting info", a.releaseDownloadReport())
					})
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.cancelReleaseDownload))
					ui.Show(live(func() bool {
						return !a.releases.actionBusy && a.releases.downloadFailure != ""
					}), func() {
						navPrimaryButton(tr("Choose folder again")).OnClick(handler(a.retryReleaseDownload))
					})
				})
			})
		}, a.cancelReleaseDownload)
}
