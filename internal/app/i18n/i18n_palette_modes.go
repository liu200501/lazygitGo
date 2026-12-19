package i18n

// Command palette modes, sections and paging hints.
var paletteModeTranslations = map[string]map[string]string{
	"zh-Hans": paletteModesZhHans,
	"zh-Hant": paletteModesZhHant,
	"ja":      paletteModesJapanese,
	"es":      paletteModesSpanish,
	"fr":      paletteModesFrench,
}

func init() {
	for language, entries := range paletteModeTranslations {
		for english, translated := range entries {
			if _, exists := Translations[language][english]; !exists {
				Translations[language][english] = translated
			}
		}
	}
}
