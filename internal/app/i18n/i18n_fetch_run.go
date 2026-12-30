package i18n

// Fetch progress and cancel.
func fetchRunTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Fetching %s…":    "正在抓取 %s…",
			"Cancel fetch":    "取消抓取",
			"Fetch cancelled": "抓取已取消",
			"A fetch is already running. Cancel it to start another.": "已有抓取在进行。取消后才能开始新的。",
		},
		"zh-Hant": {
			"Fetching %s…":    "正在擷取 %s…",
			"Cancel fetch":    "取消擷取",
			"Fetch cancelled": "已取消擷取",
			"A fetch is already running. Cancel it to start another.": "已有擷取在進行。取消後才能開始新的。",
		},
		"ja": {
			"Fetching %s…":    "%s をフェッチ中…",
			"Cancel fetch":    "フェッチをキャンセル",
			"Fetch cancelled": "フェッチをキャンセルしました",
			"A fetch is already running. Cancel it to start another.": "フェッチを実行中です。新しく始めるにはキャンセルしてください。",
		},
		"es": {
			"Fetching %s…":    "Haciendo fetch de %s…",
			"Cancel fetch":    "Cancelar fetch",
			"Fetch cancelled": "Fetch cancelado",
			"A fetch is already running. Cancel it to start another.": "Ya hay un fetch en curso. Cancélalo para iniciar otro.",
		},
		"fr": {
			"Fetching %s…":    "Récupération de %s…",
			"Cancel fetch":    "Annuler la récupération",
			"Fetch cancelled": "Récupération annulée",
			"A fetch is already running. Cancel it to start another.": "Une récupération est déjà en cours. Annulez-la pour en lancer une autre.",
		},
	}
}

func addFetchRunWords(all catalogSet) {
	for language, additions := range fetchRunTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addFetchRunWords) }
