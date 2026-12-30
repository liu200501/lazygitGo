package i18n

// The whole-file reading of the Changes diff.
func wholeFileTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Reset diff view": "重置差异视图",
			"Fold the expanded lines again and clear the selection": "重新折叠已展开的行并清除选择",
			"Show the whole file with its changes.":                 "显示带改动标记的完整文件。",
			"The whole file could not be read":                      "无法读取完整文件",
			"Turn off Show whole file to add a hunk to the patch.":  "要将差异块加入补丁，请先关闭“显示完整文件”。",
			"Show whole file": "显示完整文件",
			"Show the whole file with its changes. Picking changes by hunk or line is off while it shows.": "显示带改动标记的完整文件。显示期间不能按块或按行挑选改动。",
			"Turn off Show whole file to stage or discard by hunk.":                                        "要按差异块暂存或丢弃更改，请先关闭“显示完整文件”。",
			"Too large to show whole":                               "文件太大，无法完整显示",
			"The usual lines around each change are shown instead.": "改为显示每处更改前后默认行数的上下文。",
		},
		"zh-Hant": {
			"Reset diff view": "重設差異檢視",
			"Fold the expanded lines again and clear the selection": "重新收合已展開的行並清除選取",
			"Show the whole file with its changes.":                 "顯示帶有變更標記的完整檔案。",
			"The whole file could not be read":                      "無法讀取完整檔案",
			"Turn off Show whole file to add a hunk to the patch.":  "若要將差異區塊加入修補檔，請先關閉「顯示完整檔案」。",
			"Show whole file": "顯示完整檔案",
			"Show the whole file with its changes. Picking changes by hunk or line is off while it shows.": "顯示帶有變更標記的完整檔案。顯示期間無法依區塊或行挑選變更。",
			"Turn off Show whole file to stage or discard by hunk.":                                        "若要依差異區塊暫存或捨棄變更，請先關閉「顯示完整檔案」。",
			"Too large to show whole":                               "檔案太大，無法完整顯示",
			"The usual lines around each change are shown instead.": "改為顯示每處變更前後預設行數的上下文。",
		},
		"ja": {
			"Reset diff view": "差分表示をリセット",
			"Fold the expanded lines again and clear the selection": "展開した行を再び折りたたみ、選択を解除します",
			"Show the whole file with its changes.":                 "変更を示したままファイル全体を表示します。",
			"The whole file could not be read":                      "ファイル全体を読み込めませんでした",
			"Turn off Show whole file to add a hunk to the patch.":  "ハンクをパッチに追加するには、「ファイル全体を表示」をオフにしてください。",
			"Show whole file": "ファイル全体を表示",
			"Show the whole file with its changes. Picking changes by hunk or line is off while it shows.": "変更を示したままファイル全体を表示します。表示中はハンクや行単位で変更を選ぶことはできません。",
			"Turn off Show whole file to stage or discard by hunk.":                                        "ハンク単位でステージや破棄をするには、「ファイル全体を表示」をオフにしてください。",
			"Too large to show whole":                               "ファイルが大きすぎて全体を表示できません",
			"The usual lines around each change are shown instead.": "代わりに各変更の前後の通常の行を表示します。",
		},
		"es": {
			"Reset diff view": "Restablecer la vista del diff",
			"Fold the expanded lines again and clear the selection": "Vuelve a plegar las líneas expandidas y borra la selección",
			"Show the whole file with its changes.":                 "Muestra el archivo completo con sus cambios.",
			"The whole file could not be read":                      "No se pudo leer el archivo completo",
			"Turn off Show whole file to add a hunk to the patch.":  "Desactiva «Mostrar el archivo completo» para añadir un bloque al parche.",
			"Show whole file": "Mostrar el archivo completo",
			"Show the whole file with its changes. Picking changes by hunk or line is off while it shows.": "Muestra el archivo completo con sus cambios. Mientras tanto no se pueden elegir cambios por bloque ni por línea.",
			"Turn off Show whole file to stage or discard by hunk.":                                        "Desactiva «Mostrar el archivo completo» para preparar o descartar por bloque.",
			"Too large to show whole":                               "Demasiado grande para mostrarlo completo",
			"The usual lines around each change are shown instead.": "En su lugar se muestran las líneas habituales alrededor de cada cambio.",
		},
		"fr": {
			"Reset diff view": "Réinitialiser l’affichage du diff",
			"Fold the expanded lines again and clear the selection": "Replie les lignes développées et efface la sélection",
			"Show the whole file with its changes.":                 "Affiche le fichier entier avec ses modifications.",
			"The whole file could not be read":                      "Impossible de lire le fichier entier",
			"Turn off Show whole file to add a hunk to the patch.":  "Désactivez « Afficher le fichier entier » pour ajouter un bloc au patch.",
			"Show whole file": "Afficher le fichier entier",
			"Show the whole file with its changes. Picking changes by hunk or line is off while it shows.": "Affiche le fichier entier avec ses modifications. Le choix des modifications par bloc ou par ligne est désactivé pendant ce temps.",
			"Turn off Show whole file to stage or discard by hunk.":                                        "Désactivez « Afficher le fichier entier » pour indexer ou abandonner les modifications par bloc.",
			"Too large to show whole":                               "Trop volumineux pour être affiché en entier",
			"The usual lines around each change are shown instead.": "Les lignes habituelles autour de chaque modification sont affichées à la place.",
		},
	}
}

func addWholeFileWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range wholeFileTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addWholeFileWords) }
