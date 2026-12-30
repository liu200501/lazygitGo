package i18n

// The card of a problem a language server reports.
func diagnosticCardTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Information":          "信息",
			"Hint":                 "提示",
			"Explain this problem": "查看此问题的说明",
			"Copy the message":     "复制消息",
		},
		"zh-Hant": {
			"Information":          "資訊",
			"Hint":                 "提示",
			"Explain this problem": "查看此問題的說明",
			"Copy the message":     "複製訊息",
		},
		"ja": {
			"Information":          "情報",
			"Hint":                 "ヒント",
			"Explain this problem": "この問題の説明を開く",
			"Copy the message":     "メッセージをコピー",
		},
		"ko": {
			"Information":          "정보",
			"Hint":                 "힌트",
			"Explain this problem": "이 문제 설명 보기",
			"Copy the message":     "메시지 복사",
		},
		"es": {
			"Information":          "Información",
			"Hint":                 "Sugerencia",
			"Explain this problem": "Explicar este problema",
			"Copy the message":     "Copiar el mensaje",
		},
		"fr": {
			"Information":          "Information",
			"Hint":                 "Conseil",
			"Explain this problem": "Expliquer ce problème",
			"Copy the message":     "Copier le message",
		},
	}
}

func init() {
	register(func(all catalogSet) {
		for language, additions := range diagnosticCardTranslations() {
			registerTranslations(all, language, additions)
		}
	})
}
