package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// beginNetworkSettings prepares the Network page: drafts come from the saved
// settings, and the Git proxy already present in Git's global configuration is
// read again so it shows up in the field.
func (a *app) beginNetworkSettings() {
	a.settingsUI.softwareProxyDraft = a.settings.SoftwareProxy
	a.settingsUI.softwareProxyMessage = ""
	a.settingsUI.softwareProxyFailed = false
	a.settingsUI.gitProxyDraft = a.settings.GitProxy
	a.settingsUI.gitProxyMessage = ""
	a.settingsUI.gitProxyFailed = false
	a.detectGitProxySetting()
}

// detectGitProxySetting reads Git's global proxy off the UI thread, then fills
// the Git proxy field when one is found. The token keeps a slow read from
// overwriting a newer opening of the page.
func (a *app) detectGitProxySetting() {
	a.settingsUI.gitProxyToken++
	token := a.settingsUI.gitProxyToken
	a.settingsUI.gitProxyChecking = true
	a.settingsUI.gitProxyDetected = false
	a.settingsUI.gitProxyDetectedFrom = ""
	a.settingsUI.gitProxyDetectedVal = ""
	draftBefore := a.settingsUI.gitProxyDraft
	go func() {
		defer a.recoverBackground()
		detected := detectGitGlobalProxy(context.Background())
		a.updateChanged(func() bool {
			if token != a.settingsUI.gitProxyToken {
				return false
			}
			a.settingsUI.gitProxyChecking = false
			if a.settingsUI.gitProxyDraft == draftBefore {
				a.settingsUI.gitProxyDraft = detected.Value
			}
			if detected.Value != "" {
				a.settingsUI.gitProxyDetected = true
				a.settingsUI.gitProxyDetectedFrom = detected.Source
				a.settingsUI.gitProxyDetectedVal = detected.Value
			}
			a.settings.GitProxy = detected.Value
			return true
		})
	}()
}

// applySoftwareProxySetting validates the draft and applies it to the app's
// requests and child commands. Only this process is affected.
func (a *app) applySoftwareProxySetting() {
	draft := strings.TrimSpace(a.settingsUI.softwareProxyDraft)
	normalized, err := normalizeProxyAddress(draft)
	if err != nil {
		a.settingsUI.softwareProxyFailed = true
		a.settingsUI.softwareProxyMessage = tr("Enter a valid proxy address such as http://127.0.0.1:7890 or socks5://127.0.0.1:1080.")
		redraw()
		return
	}
	if err := applySoftwareProxy(normalized); err != nil {
		a.settingsUI.softwareProxyFailed = true
		a.settingsUI.softwareProxyMessage = tr("Could not apply the software proxy.") + " " + safeError(err)
		redraw()
		return
	}
	a.settings.SoftwareProxy = normalized
	a.settingsUI.softwareProxyDraft = normalized
	a.settingsUI.softwareProxyFailed = false
	if normalized == "" {
		a.settingsUI.softwareProxyMessage = tr("Software proxy cleared.")
	} else {
		a.settingsUI.softwareProxyMessage = tr("Software proxy applied.")
	}
	a.saveSettings()
	redraw()
}

// applyGitProxySetting validates the draft and writes it to Git's global
// http.proxy and https.proxy configuration, or unsets both when it is empty.
func (a *app) applyGitProxySetting() {
	a.settingsUI.gitProxyToken++
	a.settingsUI.gitProxyChecking = false
	draft := strings.TrimSpace(a.settingsUI.gitProxyDraft)
	normalized, err := normalizeProxyAddress(draft)
	if err != nil {
		a.settingsUI.gitProxyFailed = true
		a.settingsUI.gitProxyMessage = tr("Enter a valid proxy address such as http://127.0.0.1:7890 or socks5://127.0.0.1:1080.")
		redraw()
		return
	}
	if err := applyGitProxy(context.Background(), normalized); err != nil {
		a.settingsUI.gitProxyFailed = true
		a.settingsUI.gitProxyMessage = tr("Could not update Git's global proxy configuration.") + " " + safeError(err)
		redraw()
		return
	}
	a.settings.GitProxy = normalized
	a.settingsUI.gitProxyDraft = normalized
	a.settingsUI.gitProxyFailed = false
	if normalized == "" {
		a.settingsUI.gitProxyMessage = tr("Git proxy cleared from the global Git configuration.")
		a.settingsUI.gitProxyDetected = false
		a.settingsUI.gitProxyDetectedFrom = ""
		a.settingsUI.gitProxyDetectedVal = ""
	} else {
		a.settingsUI.gitProxyMessage = tr("Git proxy saved to the global Git configuration.")
		a.settingsUI.gitProxyDetected = true
		a.settingsUI.gitProxyDetectedFrom = "http.proxy"
		a.settingsUI.gitProxyDetectedVal = normalized
	}
	a.saveSettings()
	redraw()
}

type networkProxyMessage struct {
	text   string
	failed bool
}

type gitProxyDetection struct {
	checking bool
	detected bool
	value    string
	source   string
}

func networkProxyMessageView(text *string, failed *bool) {
	ui.DynamicOn(live(func() networkProxyMessage {
		return networkProxyMessage{text: *text, failed: *failed}
	}), func(message networkProxyMessage) {
		if message.text == "" {
			return
		}
		color := s.TextColor(s.Palette.Success)
		if message.failed {
			color = s.TextColor(s.Palette.Danger)
		}
		ui.Text(message.text).Style(color, smallText(1)).Selectable()
	})
}

func (a *app) networkSettings() {
	settingsSection(func() {
		settingsGroup(plugIcon, "Network", "Proxy settings for lazyGitGo and Git")
		settingRow("Software proxy", "HTTP, HTTPS or SOCKS5 proxy for lazyGitGo's own network requests and the commands it starts. Leave blank to follow the system.", func() {
			input := ui.TextInput(bind(&a.settingsUI.softwareProxyDraft))
			input.Placeholder(tr("http://127.0.0.1:7890")).Label(tr("Software proxy")).Style(s.Grow(1))
			input.OnSubmit(handler(a.applySoftwareProxySetting))
			recordedField(input.Element)
			navPrimaryButton(tr("Apply")).OnClick(handler(a.applySoftwareProxySetting))
			dialogSecondaryButton(tr("Clear")).OnClick(handler(func() {
				a.settingsUI.softwareProxyDraft = ""
				a.applySoftwareProxySetting()
			}))
		})
		networkProxyMessageView(&a.settingsUI.softwareProxyMessage, &a.settingsUI.softwareProxyFailed)
		ui.Divider()
		settingRow("Git proxy", "Global Git proxy, written to Git's http.proxy and https.proxy configuration. Leave blank to clear.", func() {
			input := ui.TextInput(bind(&a.settingsUI.gitProxyDraft))
			input.Placeholder(tr("socks5://127.0.0.1:1080")).Label(tr("Git proxy")).Style(s.Grow(1))
			input.OnSubmit(handler(a.applyGitProxySetting))
			recordedField(input.Element)
			navPrimaryButton(tr("Apply")).OnClick(handler(a.applyGitProxySetting))
			dialogSecondaryButton(tr("Clear")).OnClick(handler(func() {
				a.settingsUI.gitProxyDraft = ""
				a.applyGitProxySetting()
			}))
		})
		ui.DynamicOn(live(func() gitProxyDetection {
			return gitProxyDetection{
				checking: a.settingsUI.gitProxyChecking,
				detected: a.settingsUI.gitProxyDetected,
				value:    a.settingsUI.gitProxyDetectedVal,
				source:   a.settingsUI.gitProxyDetectedFrom,
			}
		}), func(state gitProxyDetection) {
			var text string
			switch {
			case state.checking:
				text = tr("Checking Git's global proxy…")
			case state.detected:
				text = trf("Git global proxy detected (%s): %s", state.source, state.value)
			default:
				text = tr("No Git proxy is configured in Git's global configuration.")
			}
			settingsNote(text, 1).Selectable()
		})
		networkProxyMessageView(&a.settingsUI.gitProxyMessage, &a.settingsUI.gitProxyFailed)
		ui.Divider()
		settingsNote(tr("The software proxy applies only to this running app and the commands it starts; system and user environment variables are never changed. The Git proxy changes your global Git configuration."), 1).Selectable()
	})
}
