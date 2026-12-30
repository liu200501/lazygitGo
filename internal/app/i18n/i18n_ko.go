package i18n

// addKorean adds to the Korean catalog, which is assembled from the
// i18n_ko_*.go parts, so that the per-feature catalogs of the other languages
// stay as they are.
func addKorean(all catalogSet, entries map[string]string) {
	for english, translated := range entries {
		all["ko"][english] = translated
	}
}
