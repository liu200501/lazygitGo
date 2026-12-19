package i18n

// The Korean catalog is assembled from the i18n_ko_*.go parts, so that the
// per-feature catalogs of the other languages stay as they are.
var korean = map[string]string{}

func addKorean(entries map[string]string) {
	for english, translated := range entries {
		korean[english] = translated
	}
}
