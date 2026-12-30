package i18n

// The palette's fixed suggestions.
func paletteSuggestionTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Find files": "查找文件", "Find commits": "查找提交", "Find a commit by its message or hash (type # in the palette)": "按说明或哈希查找提交（在命令面板中输入 #）", "Show or hide this section": "显示或隐藏此分组", "Show everything run or searched here": "显示此处运行或搜索过的全部内容", "No recent history": "没有最近记录"},
		"zh-Hant": {"Find files": "尋找檔案", "Find commits": "尋找提交", "Find a commit by its message or hash (type # in the palette)": "依說明或雜湊尋找提交（在命令面板中輸入 #）", "Show or hide this section": "顯示或隱藏此群組", "Show everything run or searched here": "顯示此處執行或搜尋過的全部內容", "No recent history": "沒有最近記錄"},
		"ja":      {"Find files": "ファイルを探す", "Find commits": "コミットを探す", "Find a commit by its message or hash (type # in the palette)": "メッセージまたはハッシュでコミットを探します（パレットで # を入力）", "Show or hide this section": "このセクションを表示/非表示", "Show everything run or searched here": "ここで実行・検索したすべてを表示", "No recent history": "最近の履歴はありません"},
		"es":      {"Find files": "Buscar archivos", "Find commits": "Buscar commits", "Find a commit by its message or hash (type # in the palette)": "Busca un commit por su mensaje o hash (escribe # en la paleta)", "Show or hide this section": "Mostrar u ocultar esta sección", "Show everything run or searched here": "Mostrar todo lo ejecutado o buscado aquí", "No recent history": "No hay historial reciente"},
		"fr":      {"Find files": "Rechercher des fichiers", "Find commits": "Rechercher des commits", "Find a commit by its message or hash (type # in the palette)": "Recherchez un commit par son message ou son hash (tapez # dans la palette)", "Show or hide this section": "Afficher ou masquer cette section", "Show everything run or searched here": "Afficher tout ce qui a été lancé ou recherché ici", "No recent history": "Aucun historique récent"},
		"ko":      {"Find files": "파일 찾기", "Find commits": "커밋 찾기", "Find a commit by its message or hash (type # in the palette)": "메시지나 해시로 커밋을 찾습니다 (팔레트에 # 입력)", "Show or hide this section": "이 섹션 표시 또는 숨기기", "Show everything run or searched here": "여기서 실행하거나 검색한 모든 항목 보기", "No recent history": "최근 기록이 없습니다"},
	}
}

func addPaletteSuggestionsWords(all catalogSet) {
	for language, additions := range paletteSuggestionTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addPaletteSuggestionsWords) }
