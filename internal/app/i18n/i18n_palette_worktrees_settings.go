package i18n

func addPaletteWorktreesSettingsWords(all catalogSet) {
	for language, entries := range map[string]map[string]string{
		"zh-Hans": {"Open worktree: %s": "打开工作树：%s", "Open a terminal in it": "在其中打开终端", "Start a new worktree from it": "以它为起点新建工作树", "Copy its path": "复制它的路径", "Find a setting by its name and jump to it.": "按名称查找设置并跳转过去。", "Open this settings page": "打开这个设置页"},
		"zh-Hant": {"Open worktree: %s": "開啟工作樹：%s", "Open a terminal in it": "在其中開啟終端機", "Start a new worktree from it": "以它為起點新增工作樹", "Copy its path": "複製它的路徑", "Find a setting by its name and jump to it.": "依名稱尋找設定並跳過去。", "Open this settings page": "開啟這個設定頁"},
		"ja":      {"Open worktree: %s": "ワークツリーを開く: %s", "Open a terminal in it": "その中でターミナルを開く", "Start a new worktree from it": "それを起点に新しいワークツリーを作る", "Copy its path": "そのパスをコピー", "Find a setting by its name and jump to it.": "名前で設定を探して、そこへ移動します。", "Open this settings page": "この設定ページを開く"},
		"ko":      {"Open worktree: %s": "워크트리 열기: %s", "Open a terminal in it": "그 안에서 터미널 열기", "Start a new worktree from it": "이것을 기준으로 새 워크트리 만들기", "Copy its path": "경로 복사", "Find a setting by its name and jump to it.": "이름으로 설정을 찾아 바로 이동합니다.", "Open this settings page": "이 설정 페이지 열기"},
		"es":      {"Open worktree: %s": "Abrir worktree: %s", "Open a terminal in it": "Abrir una terminal en él", "Start a new worktree from it": "Crear un worktree nuevo a partir de él", "Copy its path": "Copiar su ruta", "Find a setting by its name and jump to it.": "Busca un ajuste por su nombre y salta a él.", "Open this settings page": "Abrir esta página de ajustes"},
		"fr":      {"Open worktree: %s": "Ouvrir le worktree : %s", "Open a terminal in it": "Ouvrir un terminal dedans", "Start a new worktree from it": "Créer un worktree à partir de celui-ci", "Copy its path": "Copier son chemin", "Find a setting by its name and jump to it.": "Trouver un réglage par son nom et y aller.", "Open this settings page": "Ouvrir cette page de réglages"},
	} {
		for english, localized := range entries {
			if _, exists := all[language][english]; !exists {
				all[language][english] = localized
			}
		}
	}
}

func init() { register(addPaletteWorktreesSettingsWords) }
