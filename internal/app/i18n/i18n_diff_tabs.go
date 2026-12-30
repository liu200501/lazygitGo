package i18n

// Diff tabs are the files kept open above a diff.
func diffTabTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Show tabs above diffs": "在差异上方显示标签页", "The files you have open, above the diff of Changes, commits and comparisons. Turn it off to give the code more room.": "在更改、提交和比较的差异上方列出打开的文件。关闭后可为代码腾出更多空间。", "Diff tab": "差异标签页", "Open diffs": "打开的差异", "Maximize panel": "最大化面板", "Restore panel": "还原面板", "Show the side panes again": "重新显示侧边面板", "Give this panel the whole window": "让此面板占满整个窗口", "Preview tab. Double-click to keep it open.": "预览标签页。双击可保持打开。", "Kept tab. Double-click to make it a preview again.": "保留的标签页。双击可重新设为预览。"},
		"zh-Hant": {"Show tabs above diffs": "在差異上方顯示分頁", "The files you have open, above the diff of Changes, commits and comparisons. Turn it off to give the code more room.": "在變更、提交和比較的差異上方列出開啟的檔案。關閉後可為程式碼騰出更多空間。", "Diff tab": "差異分頁", "Open diffs": "開啟的差異", "Maximize panel": "最大化面板", "Restore panel": "還原面板", "Show the side panes again": "重新顯示側邊面板", "Give this panel the whole window": "讓此面板佔滿整個視窗", "Preview tab. Double-click to keep it open.": "預覽分頁。按兩下可保持開啟。", "Kept tab. Double-click to make it a preview again.": "保留的分頁。按兩下可重新設為預覽。"},
		"ja":      {"Show tabs above diffs": "差分の上にタブを表示", "The files you have open, above the diff of Changes, commits and comparisons. Turn it off to give the code more room.": "変更、コミット、比較の差分の上に、開いているファイルを表示します。オフにするとコードの表示領域が広がります。", "Diff tab": "差分タブ", "Open diffs": "開いている差分", "Maximize panel": "パネルを最大化", "Restore panel": "パネルを元に戻す", "Show the side panes again": "サイドパネルを再表示します", "Give this panel the whole window": "このパネルをウィンドウ全体に広げます", "Preview tab. Double-click to keep it open.": "プレビュータブ。ダブルクリックで開いたままにします。", "Kept tab. Double-click to make it a preview again.": "開いたままのタブ。ダブルクリックでプレビューに戻します。"},
		"es":      {"Show tabs above diffs": "Mostrar pestañas sobre los diffs", "The files you have open, above the diff of Changes, commits and comparisons. Turn it off to give the code more room.": "Los archivos abiertos, encima del diff de Cambios, commits y comparaciones. Desactívalo para dar más espacio al código.", "Diff tab": "Pestaña de diff", "Open diffs": "Diferencias abiertas", "Maximize panel": "Maximizar panel", "Restore panel": "Restaurar panel", "Show the side panes again": "Mostrar de nuevo los paneles laterales", "Give this panel the whole window": "Dar a este panel toda la ventana", "Preview tab. Double-click to keep it open.": "Pestaña de vista previa. Haz doble clic para mantenerla abierta.", "Kept tab. Double-click to make it a preview again.": "Pestaña conservada. Haz doble clic para volver a la vista previa."},
		"fr":      {"Show tabs above diffs": "Afficher les onglets au-dessus des diffs", "The files you have open, above the diff of Changes, commits and comparisons. Turn it off to give the code more room.": "Les fichiers ouverts, au-dessus du diff des modifications, des commits et des comparaisons. Désactivez pour laisser plus de place au code.", "Diff tab": "Onglet de diff", "Open diffs": "Différences ouvertes", "Maximize panel": "Agrandir le panneau", "Restore panel": "Restaurer le panneau", "Show the side panes again": "Afficher de nouveau les panneaux latéraux", "Give this panel the whole window": "Donner toute la fenêtre à ce panneau", "Preview tab. Double-click to keep it open.": "Onglet d'aperçu. Double-cliquez pour le garder ouvert.", "Kept tab. Double-click to make it a preview again.": "Onglet conservé. Double-cliquez pour le repasser en aperçu."},
	}
}

func addDiffTabsWords(all catalogSet) {
	for language, additions := range diffTabTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addDiffTabsWords) }
