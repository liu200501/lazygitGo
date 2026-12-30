package i18n

func addCommitWindowWords(all catalogSet) {
	for language, words := range map[string][3]string{
		"zh-Hans": {"这里没有加载较新的提交。", "加载较新的提交", "回到最新"},
		"zh-Hant": {"這裡沒有載入較新的提交。", "載入較新的提交", "回到最新"},
		"ja":      {"新しいコミットはここに読み込まれていません。", "新しいコミットを読み込む", "最新に戻る"},
		"ko":      {"더 최근 커밋은 여기에 불러오지 않았습니다.", "최근 커밋 불러오기", "최신으로 돌아가기"},
		"es":      {"Los commits más recientes no están cargados aquí.", "Cargar más recientes", "Volver a los más recientes"},
		"fr":      {"Les commits plus récents ne sont pas chargés ici.", "Charger les plus récents", "Revenir aux plus récents"},
	} {
		for i, english := range []string{"Newer commits are not loaded here.", "Load newer", "Back to newest"} {
			if _, ok := all[language][english]; !ok {
				all[language][english] = words[i]
			}
		}
	}
}

func init() { register(addCommitWindowWords) }
