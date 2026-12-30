package i18n

func recoveryNoteTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"The saved changes will be removed. A recovery copy is kept for 7 days in Saved work.":                     "储藏中的更改将被删除。恢复副本会在“已保存的工作”中保留 7 天。",
			"The file's change will be removed from the saved work. A recovery copy is kept for 7 days in Saved work.": "该文件的更改将从储藏中移除。恢复副本会在“已保存的工作”中保留 7 天。",
			"Uncommitted changes are set aside and will return when this operation finishes or is aborted.":            "未提交的更改已暂时搁置，本次操作完成或中止后会自动恢复。",
		},
		"zh-Hant": {
			"The saved changes will be removed. A recovery copy is kept for 7 days in Saved work.":                     "儲藏的變更會刪除。復原副本會在「已儲存的工作」中保留 7 天。",
			"The file's change will be removed from the saved work. A recovery copy is kept for 7 days in Saved work.": "該檔案的變更會從儲藏中移除。復原副本會在「已儲存的工作」中保留 7 天。",
			"Uncommitted changes are set aside and will return when this operation finishes or is aborted.":            "未提交的變更已暫時擱置，本次操作完成或中止後會自動恢復。",
		},
		"ja": {
			"The saved changes will be removed. A recovery copy is kept for 7 days in Saved work.":                     "保存された変更は削除されます。復元用コピーは「保存した作業」に 7 日間保持されます。",
			"The file's change will be removed from the saved work. A recovery copy is kept for 7 days in Saved work.": "このファイルの変更は保存した作業から削除されます。復元用コピーは「保存した作業」に 7 日間保持されます。",
			"Uncommitted changes are set aside and will return when this operation finishes or is aborted.":            "未コミットの変更は一時退避されています。この操作の完了または中止後に戻ります。",
		},
		"es": {
			"The saved changes will be removed. A recovery copy is kept for 7 days in Saved work.":                     "Se eliminarán los cambios guardados. Se conserva una copia de recuperación 7 días en el trabajo guardado.",
			"The file's change will be removed from the saved work. A recovery copy is kept for 7 days in Saved work.": "El cambio del archivo se eliminará del trabajo guardado. Se conserva una copia de recuperación 7 días en el trabajo guardado.",
			"Uncommitted changes are set aside and will return when this operation finishes or is aborted.":            "Los cambios sin confirmar se han apartado y volverán cuando esta operación termine o se anule.",
		},
		"fr": {
			"The saved changes will be removed. A recovery copy is kept for 7 days in Saved work.":                     "Les modifications enregistrées seront supprimées. Une copie de récupération est conservée 7 jours dans le travail enregistré.",
			"The file's change will be removed from the saved work. A recovery copy is kept for 7 days in Saved work.": "La modification du fichier sera retirée du travail enregistré. Une copie de récupération est conservée 7 jours dans le travail enregistré.",
			"Uncommitted changes are set aside and will return when this operation finishes or is aborted.":            "Les modifications non validées sont mises de côté et reviendront à la fin ou à l’abandon de cette opération.",
		},
	}
}

func addRecoveryNoteWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range recoveryNoteTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addRecoveryNoteWords) }
