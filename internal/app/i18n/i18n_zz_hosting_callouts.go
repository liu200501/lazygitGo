package i18n

// The titles of the notes a description or comment can hold.
func addCalloutNames(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Note":      {"注意", "注意", "メモ", "Nota", "Remarque", "참고"},
		"Tip":       {"提示", "提示", "ヒント", "Consejo", "Astuce", "팁"},
		"Important": {"重要", "重要", "重要", "Importante", "Important", "중요"},
		"Caution":   {"当心", "當心", "注意", "Precaución", "Attention", "주의"},
	})
}

func init() { register(addCalloutNames) }
