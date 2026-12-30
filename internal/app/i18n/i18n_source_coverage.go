package i18n

// Source coverage additions keep established and newly wired interface text
// available in every supported language. The source-coverage test requires
// future additions to be translated in the same change.
func sourceCoverageTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": sourceCoverageZhHans(),
		"zh-Hant": sourceCoverageZhHant(),
		"ja":      sourceCoverageJapanese(),
		"es":      sourceCoverageSpanish(),
		"fr":      sourceCoverageFrench(),
	}
}

func addSourceCoverageWords(all catalogSet) {
	for _, catalogs := range []map[string]map[string]string{sourceCoverageTranslations(), cacheRepositoryTranslations()} {
		for language, additions := range catalogs {
			for english, translated := range additions {
				all[language][english] = translated
			}
		}
	}
}

func init() { register(addSourceCoverageWords) }
