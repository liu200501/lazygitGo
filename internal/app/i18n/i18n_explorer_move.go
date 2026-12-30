package i18n

// Confirming and undoing a move made by dragging in the explorer.
func explorerMoveTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"From: %s\nTo: %s": "从：%s\n到：%s",
			"Move file":        "移动文件",
			"Move folder":      "移动文件夹",
			"Move %s into %s?": "将 %s 移到 %s 中？",
			"You can undo the move from its notification.": "可以在通知中撤销此次移动。",
			"the workspace root":                           "工作区根目录",
		},
		"zh-Hant": {
			"From: %s\nTo: %s": "從：%s\n到：%s",
			"Move file":        "移動檔案",
			"Move folder":      "移動資料夾",
			"Move %s into %s?": "將 %s 移到 %s 中？",
			"You can undo the move from its notification.": "可以在通知中復原此次移動。",
			"the workspace root":                           "工作區根目錄",
		},
		"ja": {
			"From: %s\nTo: %s": "移動元: %s\n移動先: %s",
			"Move file":        "ファイルを移動",
			"Move folder":      "フォルダーを移動",
			"Move %s into %s?": "%s を %s に移動しますか？",
			"You can undo the move from its notification.": "移動は通知から元に戻せます。",
			"the workspace root":                           "ワークスペースのルート",
		},
		"es": {
			"From: %s\nTo: %s": "De: %s\nA: %s",
			"Move file":        "Mover archivo",
			"Move folder":      "Mover carpeta",
			"Move %s into %s?": "¿Mover %s a %s?",
			"You can undo the move from its notification.": "Puedes deshacer el movimiento desde la notificación.",
			"the workspace root":                           "la raíz del espacio de trabajo",
		},
		"fr": {
			"From: %s\nTo: %s": "De : %s\nVers : %s",
			"Move file":        "Déplacer le fichier",
			"Move folder":      "Déplacer le dossier",
			"Move %s into %s?": "Déplacer %s dans %s ?",
			"You can undo the move from its notification.": "Vous pouvez annuler le déplacement depuis la notification.",
			"the workspace root":                           "la racine de l'espace de travail",
		},
		"ko": {
			"From: %s\nTo: %s": "원래 위치: %s\n새 위치: %s",
			"Move file":        "파일 이동",
			"Move folder":      "폴더 이동",
			"Move %s into %s?": "%s을(를) %s(으)로 이동할까요?",
			"You can undo the move from its notification.": "알림에서 이동을 실행 취소할 수 있습니다.",
			"the workspace root":                           "작업 공간 루트",
		},
	}
}

func addExplorerMoveWords(all catalogSet) {
	for language, additions := range explorerMoveTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addExplorerMoveWords) }
