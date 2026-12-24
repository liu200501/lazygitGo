package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
				list := a.keyboardList(&a.releases.list, func() []githubRelease { return a.releases.releases },
					func(release githubRelease) int64 { return release.ID }, a.releaseRow)
				list.Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
			}
		})
	})
}

func (a *app) releaseRow(release githubRelease, row ui.ListRow) {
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

func (a *app) releaseDetail(release githubRelease, state releaseDetailSnapshot) {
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
		ui.ScrollView().Style(s.MaxHeight(220), s.MinHeight(0)).Children(func() {
			ui.Text(release.Body).Style(s.Width(s.Fill)).Selectable()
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

func (a *app) releaseAssetCard(asset githubReleaseAsset, busy bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10), s.BorderWidth(1), themed(func(t *ui.Theme) s.Attr {
		return s.BorderColor(t.Palette.Border)
	}), s.Radius(8)).Children(func() {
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

// releaseEditModal changes a release's title and description.
func (a *app) releaseEditModal() {
	a.repositoryFormModal(&a.releases.editOpen, 620, "Edit release description",
		"Change the title and description of this GitHub release", editIcon, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Text(trf("Release %s", a.releases.editTag)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
				title := ui.TextInput(bind(&a.releases.editTitle))
				title.Placeholder(tr("Release title")).Label(tr("Release title")).Style(s.Width(s.Fill))
				recordedField(title.Element)
				body := ui.TextInput(bind(&a.releases.editBody))
				body.Placeholder(tr("Describe what changed in this release")).Label(tr("Release description")).Style(s.Width(s.Fill))
				recordedField(body.Element)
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

// releaseAssetReplaceModal chooses a local file to replace an existing asset.
func (a *app) releaseAssetReplaceModal() {
	a.repositoryFormModal(&a.releases.replaceOpen, 620, "Replace release asset",
		"Upload a local file in place of an existing GitHub release asset", uploadIcon, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Text(trf("The replacement keeps the existing asset name “%s”.", a.releases.replaceAsset)).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
				field := ui.TextInput(bind(&a.releases.replacePath))
				field.Placeholder(tr("Path to the local replacement file")).Label(tr("Replacement file")).Style(s.Width(s.Fill))
				recordedField(field.Element)
				ui.Text(trf("Release %s", a.releases.replaceTag)).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
				ui.Show(live(func() bool { return a.releases.replaceFailure != "" }), func() {
					ui.Text(live(func() string { return a.releases.replaceFailure })).
						Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() {
						a.releases.replaceOpen = false
						redraw()
					}))
					navPrimaryButton(tr("Replace asset")).
						Disabled(liveBool(func() bool { return a.releases.actionBusy })).
						OnClick(handler(a.submitReleaseAssetReplace))
				})
			})
		})
}

// releaseDownloadModal downloads an asset into a chosen local folder.
func (a *app) releaseDownloadModal() {
	a.repositoryFormModal(&a.releases.downloadOpen, 620, "Download release asset",
		"Download a GitHub release asset into a local folder", downloadIcon, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Text(trf("Download “%s” from release %s.", a.releases.downloadAsset, a.releases.downloadTag)).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
				field := ui.TextInput(bind(&a.releases.downloadDir))
				field.Placeholder(tr("~/Downloads")).Label(tr("Download folder")).Style(s.Width(s.Fill))
				recordedField(field.Element)
				ui.Show(live(func() bool { return a.releases.downloadFailure != "" }), func() {
					ui.Text(live(func() string { return a.releases.downloadFailure })).
						Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() {
						a.releases.downloadOpen = false
						redraw()
					}))
					navPrimaryButton(tr("Download file")).
						Disabled(liveBool(func() bool { return a.releases.actionBusy })).
						OnClick(handler(a.submitReleaseDownload))
				})
			})
		})
}
