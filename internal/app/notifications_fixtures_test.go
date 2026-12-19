package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"testing"
)

func stubScopedTranslationCatalog(t *testing.T, entries map[string]string) {
	t.Helper()
	const language = "scoped-test"
	previousLanguage := currentLanguage
	previousCatalog, previouslyRegistered := i18n.Translations[language]
	i18n.Translations[language] = entries
	currentLanguage = language
	t.Cleanup(func() {
		currentLanguage = previousLanguage
		if previouslyRegistered {
			i18n.Translations[language] = previousCatalog
		} else {
			delete(i18n.Translations, language)
		}
	})
}
