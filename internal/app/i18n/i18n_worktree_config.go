package i18n

// The branch menu item that opens the New Worktree form first.
func worktreeConfigTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Open in new worktree (with config)": "在新工作树中打开（带配置）", "Choose the folder, sparse checkout and other options first": "先选择文件夹、稀疏检出和其他选项"},
		"zh-Hant": {"Open in new worktree (with config)": "在新工作樹中開啟（含設定）", "Choose the folder, sparse checkout and other options first": "先選擇資料夾、稀疏簽出和其他選項"},
		"ja":      {"Open in new worktree (with config)": "新しいワークツリーで開く（設定あり）", "Choose the folder, sparse checkout and other options first": "先にフォルダー、スパースチェックアウトなどを選びます"},
		"ko":      {"Open in new worktree (with config)": "새 워크트리에서 열기 (설정 포함)", "Choose the folder, sparse checkout and other options first": "먼저 폴더, 스파스 체크아웃 등 옵션을 선택합니다"},
		"es":      {"Open in new worktree (with config)": "Abrir en un worktree nuevo (con configuración)", "Choose the folder, sparse checkout and other options first": "Elige antes la carpeta, el sparse checkout y otras opciones"},
		"fr":      {"Open in new worktree (with config)": "Ouvrir dans un nouveau worktree (avec configuration)", "Choose the folder, sparse checkout and other options first": "Choisir d’abord le dossier, le sparse checkout et les autres options"},
	}
}

func addWorktreeConfigWords(all catalogSet) {
	for language, additions := range worktreeConfigTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addWorktreeConfigWords) }
