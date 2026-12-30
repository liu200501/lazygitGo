package i18n

// Which branches hold the commit the Graph highlights.
func addGraphBranchWords(all catalogSet) {
	for language, text := range map[string]string{
		"zh-Hans": "所在分支", "zh-Hant": "所在分支", "ja": "所属ブランチ",
		"ko": "포함 브랜치", "es": "En la rama", "fr": "Sur la branche",
	} {
		all[language]["On branch"] = text
	}
}

func init() { register(addGraphBranchWords) }
