package i18n

// The code search index button where the index cannot be built (Windows).
var searchIndexUnsupportedTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Code search index is not available":                                            "代码搜索索引不可用",
		"This platform cannot build the code search index yet, so search uses ripgrep.": "此平台暂时无法建立代码搜索索引，搜索使用 ripgrep。",
	},
	"zh-Hant": {
		"Code search index is not available":                                            "程式碼搜尋索引無法使用",
		"This platform cannot build the code search index yet, so search uses ripgrep.": "此平台暫時無法建立程式碼搜尋索引，搜尋使用 ripgrep。",
	},
	"ja": {
		"Code search index is not available":                                            "コード検索インデックスは利用できません",
		"This platform cannot build the code search index yet, so search uses ripgrep.": "このプラットフォームではまだコード検索インデックスを作成できないため、検索には ripgrep を使います。",
	},
	"es": {
		"Code search index is not available":                                            "El índice de búsqueda de código no está disponible",
		"This platform cannot build the code search index yet, so search uses ripgrep.": "Esta plataforma aún no puede crear el índice de búsqueda de código, así que la búsqueda usa ripgrep.",
	},
	"fr": {
		"Code search index is not available":                                            "L'index de recherche de code n'est pas disponible",
		"This platform cannot build the code search index yet, so search uses ripgrep.": "Cette plateforme ne peut pas encore créer l'index de recherche de code, la recherche utilise donc ripgrep.",
	},
}

func init() {
	catalogs := map[string]map[string]string{"zh-Hans": ZhHans, "zh-Hant": zhHant, "ja": japanese, "es": spanish, "fr": french}
	for language, additions := range searchIndexUnsupportedTranslations {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}
