package i18n

// Native-speaker review corrections for the existing catalogs. Keeping the
// reviewed fixes together makes the terminology pass auditable; the English
// strings remain the source keys.
var nativeReviewFixes = map[string]map[string]string{
	"zh-Hans": nativeReviewZhHans,
	"zh-Hant": nativeReviewZhHant,
	"ja":      nativeReviewJapanese,
	"ko":      nativeReviewKorean,
	"es":      nativeReviewSpanish,
	"fr":      nativeReviewFrench,
}

func init() {
	for language, entries := range nativeReviewFixes {
		for english, translated := range entries {
			Translations[language][english] = translated
		}
	}
}
