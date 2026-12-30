package i18n

import "testing"

func TestGerritTranslationsCoverEveryLanguage(t *testing.T) {
	for _, choice := range Choices {
		if choice.Code == "en" {
			continue
		}
		entries, ok := gerritTranslations()[choice.Code]
		if !ok {
			t.Errorf("no Gerrit catalog for %s", choice.Code)
			continue
		}
		for english, translated := range entries {
			if translated == "" || Catalog(choice.Code)[english] != translated {
				t.Errorf("%s: missing translation for %q", choice.Code, english)
			}
		}
	}
	if len(gerritTranslations()) != len(Choices)-1 {
		t.Fatalf("catalogs = %d, languages except English = %d", len(gerritTranslations()), len(Choices)-1)
	}
}
