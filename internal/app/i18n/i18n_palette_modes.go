package i18n

// Command palette modes, sections and paging hints.
func paletteModeTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": paletteModesZhHans(),
		"zh-Hant": paletteModesZhHant(),
		"ja":      paletteModesJapanese(),
		"es":      paletteModesSpanish(),
		"fr":      paletteModesFrench(),
	}
}

func addPaletteModesWords(all catalogSet) {
	for language, entries := range paletteModeTranslations() {
		for english, translated := range entries {
			if _, exists := all[language][english]; !exists {
				all[language][english] = translated
			}
		}
	}
}

func init() { register(addPaletteModesWords) }
