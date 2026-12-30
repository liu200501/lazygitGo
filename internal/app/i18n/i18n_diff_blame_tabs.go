package i18n

// The group of the Diff and Blame tabs above a changed file's details.
func diffBlameTabsTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Diff and Blame": "差异与追溯", "This tab only shows the blame. To edit the file, open it in the Editor.": "此标签页只显示追溯结果。要编辑文件，请在编辑器中打开。", "Blame tab": "追溯标签页", "The blame of %s": "%s 的追溯", "Loading blame info…": "正在加载追溯信息…", "Go back": "返回", "Go back to where you were before opening this commit from a blame": "返回从追溯打开此提交之前的位置", "Maximize file history": "最大化文件历史", "Restore file history width": "恢复文件历史宽度", "Give the drawer the whole width": "将面板展开至全宽", "Show the drawer at the width it had": "恢复面板原有宽度", "Blame in a tab": "在标签页中追溯", "Blame in built-in editor": "在内置编辑器中追溯"},
		"zh-Hant": {"Diff and Blame": "差異與逐行追溯", "This tab only shows the blame. To edit the file, open it in the Editor.": "此分頁只顯示逐行追溯結果。要編輯檔案，請在編輯器中開啟。", "Blame tab": "逐行追溯分頁", "The blame of %s": "%s 的逐行追溯", "Loading blame info…": "正在載入逐行追溯資訊…", "Go back": "返回", "Go back to where you were before opening this commit from a blame": "返回從逐行追溯開啟此提交之前的位置", "Maximize file history": "最大化檔案歷史", "Restore file history width": "還原檔案歷史寬度", "Give the drawer the whole width": "將面板展開至全寬", "Show the drawer at the width it had": "還原面板原有寬度", "Blame in a tab": "在分頁中逐行追溯", "Blame in built-in editor": "在內建編輯器中逐行追溯"},
		"ja":      {"Diff and Blame": "差分と Blame", "This tab only shows the blame. To edit the file, open it in the Editor.": "このタブは Blame を表示するだけです。ファイルを編集するには、エディターで開いてください。", "Blame tab": "Blame タブ", "The blame of %s": "%s の Blame", "Loading blame info…": "Blame 情報を読み込み中…", "Go back": "戻る", "Go back to where you were before opening this commit from a blame": "Blame からこのコミットを開く前の場所に戻ります", "Maximize file history": "ファイル履歴を最大化", "Restore file history width": "ファイル履歴の幅を戻す", "Give the drawer the whole width": "ドロワーを全幅にします", "Show the drawer at the width it had": "ドロワーを元の幅に戻します", "Blame in a tab": "タブで Blame", "Blame in built-in editor": "内蔵エディターで Blame"},
		"es":      {"Diff and Blame": "Diff y Blame", "This tab only shows the blame. To edit the file, open it in the Editor.": "Esta pestaña solo muestra el blame. Para editar el archivo, ábrelo en el Editor.", "Blame tab": "Pestaña Blame", "The blame of %s": "El blame de %s", "Loading blame info…": "Cargando información de blame…", "Go back": "Volver", "Go back to where you were before opening this commit from a blame": "Volver a donde estabas antes de abrir este commit desde un blame", "Maximize file history": "Maximizar el historial del archivo", "Restore file history width": "Restaurar el ancho del historial", "Give the drawer the whole width": "Dar al panel todo el ancho", "Show the drawer at the width it had": "Volver al ancho que tenía el panel", "Blame in a tab": "Blame en una pestaña", "Blame in built-in editor": "Blame en el editor integrado"},
		"fr":      {"Diff and Blame": "Diff et annotations", "This tab only shows the blame. To edit the file, open it in the Editor.": "Cet onglet n’affiche que les annotations. Pour modifier le fichier, ouvrez-le dans l’éditeur.", "Blame tab": "Onglet annotations", "The blame of %s": "Les annotations de %s", "Loading blame info…": "Chargement des annotations…", "Go back": "Retour", "Go back to where you were before opening this commit from a blame": "Revenir à l’emplacement précédent dans les annotations du fichier", "Maximize file history": "Agrandir l’historique du fichier", "Restore file history width": "Rétablir la largeur de l’historique", "Give the drawer the whole width": "Donner toute la largeur au panneau", "Show the drawer at the width it had": "Revenir à la largeur précédente du panneau", "Blame in a tab": "Annotations dans un onglet", "Blame in built-in editor": "Annotations dans l’éditeur intégré"},
	}
}

func addDiffBlameTabsWords(all catalogSet) {
	for language, additions := range diffBlameTabsTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addDiffBlameTabsWords) }
