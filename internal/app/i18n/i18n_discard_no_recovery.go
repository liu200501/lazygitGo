package i18n

func discardNoRecoveryTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored.": "安全日志已关闭，因此不会保留恢复副本。当前更改将被移除且无法恢复。",
			"Staged and unstaged changes are removed. No recovery copy is kept because the Safety Journal is off.":                    "已暂存和未暂存的更改将被移除。安全日志已关闭，因此不会保留恢复副本。",
		},
		"zh-Hant": {
			"No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored.": "安全日誌已關閉，因此不會保留復原副本。目前變更將被移除且無法還原。",
			"Staged and unstaged changes are removed. No recovery copy is kept because the Safety Journal is off.":                    "已暫存及未暫存的變更將被移除。安全日誌已關閉，因此不會保留復原副本。",
		},
		"ja": {
			"No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored.": "セーフティジャーナルがオフのため、復元コピーは保持されません。現在の変更は削除され、元に戻せません。",
			"Staged and unstaged changes are removed. No recovery copy is kept because the Safety Journal is off.":                    "ステージ済みと未ステージの変更を削除します。セーフティジャーナルがオフのため、復元コピーは保持されません。",
		},
		"es": {
			"No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored.": "No se conserva ninguna copia de recuperación porque el Diario de seguridad está desactivado. Los cambios actuales se eliminarán y no se podrán restaurar.",
			"Staged and unstaged changes are removed. No recovery copy is kept because the Safety Journal is off.":                    "Los cambios preparados y no preparados se eliminan. No se conserva ninguna copia de recuperación porque el Diario de seguridad está desactivado.",
		},
		"fr": {
			"No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored.": "Aucune copie de récupération n’est conservée car le journal de sécurité est désactivé. Les modifications actuelles seront supprimées et ne pourront pas être restaurées.",
			"Staged and unstaged changes are removed. No recovery copy is kept because the Safety Journal is off.":                    "Les modifications indexées et non indexées sont supprimées. Aucune copie de récupération n’est conservée car le journal de sécurité est désactivé.",
		},
	}
}

func addDiscardNoRecoveryWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range discardNoRecoveryTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addDiscardNoRecoveryWords) }
