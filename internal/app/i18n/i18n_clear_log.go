package i18n

// Clearing the command log asks first.
func clearLogTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Clear Command Log": "清空命令日志", "Clear the command log?": "清空命令日志？", "Clear": "清空",
			"Every recorded command and its output is removed, including the ones not shown by the current filter. This cannot be undone.": "所有已记录的命令及其输出都会被删除，包括当前筛选未显示的内容。此操作无法撤销。"},
		"zh-Hant": {"Clear Command Log": "清空命令日誌", "Clear the command log?": "清空命令日誌？", "Clear": "清空",
			"Every recorded command and its output is removed, including the ones not shown by the current filter. This cannot be undone.": "所有已記錄的命令及其輸出都會被刪除，包括目前篩選未顯示的內容。此操作無法復原。"},
		"ja": {"Clear Command Log": "コマンドログを消去", "Clear the command log?": "コマンドログを消去しますか？", "Clear": "消去",
			"Every recorded command and its output is removed, including the ones not shown by the current filter. This cannot be undone.": "記録されたすべてのコマンドとその出力が削除されます。現在のフィルターで表示されていないものも含まれます。元に戻せません。"},
		"es": {"Clear Command Log": "Borrar el registro de comandos", "Clear the command log?": "¿Borrar el registro de comandos?", "Clear": "Borrar",
			"Every recorded command and its output is removed, including the ones not shown by the current filter. This cannot be undone.": "Se elimina cada comando registrado y su salida, incluidos los que el filtro actual no muestra. No se puede deshacer."},
		"fr": {"Clear Command Log": "Effacer le journal des commandes", "Clear the command log?": "Effacer le journal des commandes ?", "Clear": "Effacer",
			"Every recorded command and its output is removed, including the ones not shown by the current filter. This cannot be undone.": "Chaque commande enregistrée et sa sortie sont supprimées, y compris celles que le filtre actuel ne montre pas. Cette action est irréversible."},
	}
}

func addClearLogWords(all catalogSet) {
	for language, additions := range clearLogTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addClearLogWords) }
