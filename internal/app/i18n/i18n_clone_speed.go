package i18n

// Clone speed options: partial, shallow and sparse clones.
func cloneSpeedTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Clone mode": "克隆方式", "Full clone": "完整克隆",
			"Blobless: full history, files on demand":                                  "不含 Blob：完整历史，文件按需下载",
			"Treeless: commits only, fastest":                                          "不含树对象：仅下载提交，速度最快",
			"Shallow: recent commits only":                                             "浅克隆：仅最近的提交",
			"Downloads every commit and file. Best for small and medium repositories.": "下载所有提交和文件。适合中小型仓库。",
			"Recommended for large repositories. History, blame and log stay complete; file contents download when Git first needs them.": "推荐用于大型仓库。历史、逐行追溯和日志保持完整；Git 首次需要文件内容时才会下载。",
			"For builds and one-off checkouts. Browsing old history downloads trees on demand and can be slow.":                           "适合构建和一次性检出。浏览旧历史时会按需下载目录树，可能较慢。",
			"Downloads only the newest commits. Older history, blame and merge bases are unavailable until you fetch more.":               "只下载最新的提交。获取更多提交前，无法查看较早的历史、逐行追溯或查找合并基点。",
			"Commits to fetch": "获取的提交数", "Enter a positive number of commits.": "请输入大于零的整数作为提交数。",
			"Fetch only the cloned branch":                             "只获取克隆的分支",
			"Skips other branches and their history (--single-branch)": "跳过其他分支及其历史 (--single-branch)",
			"Sparse checkout folders (optional)":                       "稀疏检出文件夹（可选）",
			"app, docs/api — empty checks out everything":              "app, docs/api — 留空则检出全部",
			"Sparse checkout was not applied":                          "未能应用稀疏检出",
		},
		"zh-Hant": {
			"Clone mode": "複製方式", "Full clone": "完整複製",
			"Blobless: full history, files on demand":                                  "不含 Blob：完整歷史，檔案按需下載",
			"Treeless: commits only, fastest":                                          "不含樹狀物件：僅下載提交，速度最快",
			"Shallow: recent commits only":                                             "淺複製：僅最近的提交",
			"Downloads every commit and file. Best for small and medium repositories.": "下載所有提交和檔案。適合中小型儲存庫。",
			"Recommended for large repositories. History, blame and log stay complete; file contents download when Git first needs them.": "建議用於大型儲存庫。歷史、逐行追溯和日誌保持完整；Git 首次需要檔案內容時才會下載。",
			"For builds and one-off checkouts. Browsing old history downloads trees on demand and can be slow.":                           "適合建置和一次性簽出。瀏覽舊歷史時會依需下載目錄樹，可能較慢。",
			"Downloads only the newest commits. Older history, blame and merge bases are unavailable until you fetch more.":               "只下載最新的提交。擷取更多提交前，無法查看較早的歷史、逐行追溯或尋找合併基點。",
			"Commits to fetch": "擷取的提交數", "Enter a positive number of commits.": "請輸入大於零的整數作為提交數。",
			"Fetch only the cloned branch":                             "只擷取複製的分支",
			"Skips other branches and their history (--single-branch)": "略過其他分支及其歷史 (--single-branch)",
			"Sparse checkout folders (optional)":                       "稀疏簽出資料夾（選填）",
			"app, docs/api — empty checks out everything":              "app, docs/api — 留空則簽出全部",
			"Sparse checkout was not applied":                          "未能套用稀疏簽出",
		},
		"ja": {
			"Clone mode": "クローン方式", "Full clone": "完全クローン",
			"Blobless: full history, files on demand":                                  "Blob なし：履歴は完全、ファイルは必要時に取得",
			"Treeless: commits only, fastest":                                          "ツリーなし：コミットのみ（最速）",
			"Shallow: recent commits only":                                             "シャロークローン：最近のコミットのみ",
			"Downloads every commit and file. Best for small and medium repositories.": "すべてのコミットとファイルをダウンロードします。小規模・中規模のリポジトリ向けです。",
			"Recommended for large repositories. History, blame and log stay complete; file contents download when Git first needs them.": "大規模リポジトリにおすすめ。履歴、blame、ログは完全なままで、ファイル内容は Git が初めて必要としたときにダウンロードされます。",
			"For builds and one-off checkouts. Browsing old history downloads trees on demand and can be slow.":                           "ビルドや一時的なチェックアウト向け。古い履歴を見るとツリーを都度ダウンロードするため遅くなることがあります。",
			"Downloads only the newest commits. Older history, blame and merge bases are unavailable until you fetch more.":               "最新のコミットのみをダウンロードします。追加でフェッチするまで、古い履歴、blame、マージベースは使えません。",
			"Commits to fetch": "フェッチするコミット数", "Enter a positive number of commits.": "正のコミット数を入力してください。",
			"Fetch only the cloned branch":                             "クローンするブランチのみをフェッチ",
			"Skips other branches and their history (--single-branch)": "他のブランチとその履歴はフェッチしません (--single-branch)",
			"Sparse checkout folders (optional)":                       "スパースチェックアウトするフォルダー（任意）",
			"app, docs/api — empty checks out everything":              "app, docs/api — 空欄ですべてをチェックアウト",
			"Sparse checkout was not applied":                          "スパースチェックアウトを適用できませんでした",
		},
		"es": {
			"Clone mode": "Modo de clonación", "Full clone": "Clonación completa",
			"Blobless: full history, files on demand":                                  "Sin blobs: historial completo, archivos bajo demanda",
			"Treeless: commits only, fastest":                                          "Sin árboles: solo commits, lo más rápido",
			"Shallow: recent commits only":                                             "Clonación superficial: solo commits recientes",
			"Downloads every commit and file. Best for small and medium repositories.": "Descarga todos los commits y archivos. Ideal para repositorios pequeños y medianos.",
			"Recommended for large repositories. History, blame and log stay complete; file contents download when Git first needs them.": "Recomendado para repositorios grandes. El historial, el blame y el log siguen completos; Git descarga el contenido de cada archivo la primera vez que lo necesita.",
			"For builds and one-off checkouts. Browsing old history downloads trees on demand and can be slow.":                           "Para compilaciones y checkouts de un solo uso. Al consultar el historial antiguo, Git descarga los árboles bajo demanda, lo que puede ser lento.",
			"Downloads only the newest commits. Older history, blame and merge bases are unavailable until you fetch more.":               "Descarga solo los commits más recientes. El historial más antiguo, el blame y las bases de fusión no estarán disponibles hasta que obtengas más commits.",
			"Commits to fetch": "Commits a obtener", "Enter a positive number of commits.": "Introduce un número positivo de commits.",
			"Fetch only the cloned branch":                             "Obtener solo la rama clonada",
			"Skips other branches and their history (--single-branch)": "Omite las demás ramas y su historial (--single-branch)",
			"Sparse checkout folders (optional)":                       "Carpetas del sparse checkout (opcional)",
			"app, docs/api — empty checks out everything":              "app, docs/api — vacío para hacer checkout de todo",
			"Sparse checkout was not applied":                          "No se pudo aplicar el sparse checkout",
		},
		"fr": {
			"Clone mode": "Mode de clonage", "Full clone": "Clonage complet",
			"Blobless: full history, files on demand":                                  "Sans blobs : historique complet, fichiers à la demande",
			"Treeless: commits only, fastest":                                          "Sans arbres : commits seulement, le plus rapide",
			"Shallow: recent commits only":                                             "Clonage superficiel : commits récents seulement",
			"Downloads every commit and file. Best for small and medium repositories.": "Télécharge tous les commits et fichiers. Idéal pour les petits et moyens dépôts.",
			"Recommended for large repositories. History, blame and log stay complete; file contents download when Git first needs them.": "Recommandé pour les grands dépôts. L’historique, le blame et le log restent complets ; Git télécharge le contenu de chaque fichier lorsqu’il en a besoin pour la première fois.",
			"For builds and one-off checkouts. Browsing old history downloads trees on demand and can be slow.":                           "Pour les builds et les checkouts ponctuels. Parcourir l’ancien historique télécharge les arbres à la demande et peut être lent.",
			"Downloads only the newest commits. Older history, blame and merge bases are unavailable until you fetch more.":               "Télécharge seulement les commits les plus récents. L’ancien historique, le blame et les bases de fusion sont indisponibles tant que vous n’en récupérez pas davantage.",
			"Commits to fetch": "Commits à récupérer", "Enter a positive number of commits.": "Saisissez un nombre positif de commits.",
			"Fetch only the cloned branch":                             "Récupérer uniquement la branche clonée",
			"Skips other branches and their history (--single-branch)": "Ignore les autres branches et leur historique (--single-branch)",
			"Sparse checkout folders (optional)":                       "Dossiers du sparse checkout (facultatif)",
			"app, docs/api — empty checks out everything":              "app, docs/api — vide pour faire un checkout de tout",
			"Sparse checkout was not applied":                          "Le sparse checkout n’a pas été appliqué",
		},
	}
}

func addCloneSpeedWords(all catalogSet) {
	for language, additions := range cloneSpeedTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addCloneSpeedWords) }
