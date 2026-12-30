package i18n

// What the app says about the tags of commit types; the tags are the
// commit's own words and stay as written. Each row is Simplified Chinese, Traditional
// Chinese, Japanese, Korean, Spanish, French.
func commitTypeTagTranslations() map[string][6]string {
	return map[string][6]string{
		"Language of commit types": {"提交类型的语言", "提交類型的語言", "コミットの種類の言語", "커밋 유형의 언어", "Idioma de los tipos de commit", "Langue des types de commit"},
		"The language the type is written in. Release tools and commit checks often read only the English ones.": {"提交类型用哪种语言写入。发布工具和提交检查往往只认英文类型。", "提交類型以哪種語言寫入。發布工具和提交檢查往往只認得英文類型。", "コミットの種類を書く言語です。リリースツールやコミットの検査は英語の種類しか読めないことがよくあります。", "커밋 유형을 적을 언어입니다. 릴리스 도구와 커밋 검사는 영어 유형만 인식하는 경우가 많습니다.", "Idioma en que se escribe el tipo. Las herramientas de publicación y las comprobaciones de commits suelen reconocer solo los tipos en inglés.", "Langue dans laquelle le type est écrit. Les outils de publication et les contrôles de commits ne lisent souvent que les types anglais."},
		"Breaking change":           {"不兼容的变更", "不相容的變更", "互換性のない変更", "호환되지 않는 변경", "Cambio incompatible", "Changement incompatible"},
		"Show commit types as tags": {"用标签显示提交类型", "以標籤顯示提交類型", "コミットの種類をタグで表示", "커밋 유형을 태그로 표시", "Mostrar los tipos de commit como etiquetas", "Afficher les types de commit en étiquettes"},
		"The type a commit starts with, such as feat: or fix:, becomes a colored tag wherever commits are listed or opened. Turn it off to read commits as they were written.": {"在所有提交列表和提交详情中，把提交开头的类型（如 feat: 或 fix:）显示为彩色标签。关闭后按原文显示。", "在所有提交列表和提交詳細資料中，將提交開頭的類型（如 feat: 或 fix:）顯示為彩色標籤。關閉後依原文顯示。", "コミットの一覧と詳細で、feat: や fix: などコミット先頭の種類を色付きのタグで表示します。オフにすると書かれたとおりに表示します。", "커밋 목록과 상세 정보에서 feat: 또는 fix:처럼 커밋 앞에 적힌 유형을 색상 태그로 표시합니다. 끄면 작성된 그대로 표시합니다.", "En las listas y los detalles de commits, el tipo con el que empieza un commit, como feat: o fix:, se muestra como una etiqueta de color. Desactívalo para leer los commits tal como se escribieron.", "Dans les listes et les détails des commits, le type au début d’un commit, comme feat: ou fix:, devient une étiquette colorée. Désactivez cette option pour lire les commits tels qu’ils ont été écrits."},
	}
}

func addCommitTypeTagsWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range commitTypeTagTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addCommitTypeTagsWords) }
