package i18n

// Native-speaker review corrections for the existing catalogs. Keeping the
// reviewed fixes together makes the terminology pass auditable; the English
// strings remain the source keys.
func nativeReviewFixes() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": nativeReviewZhHans(),
		"zh-Hant": nativeReviewZhHant(),
		"ja":      nativeReviewJapanese(),
		"ko":      nativeReviewKorean(),
		"es":      nativeReviewSpanish(),
		"fr":      nativeReviewFrench(),
	}
}

func addReviewFixesWords(all catalogSet) {
	for language, entries := range nativeReviewFixes() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addReviewFixesWords) }
