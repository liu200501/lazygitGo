package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"testing"
)

func stubScopedTranslationCatalog(t *testing.T, entries map[string]string) {
	t.Helper()
	const language = "scoped-test"
	previousLanguage := currentLanguage
	restore := i18n.StubCatalog(language, entries)
	currentLanguage = language
	t.Cleanup(func() {
		currentLanguage = previousLanguage
		restore()
	})
}
