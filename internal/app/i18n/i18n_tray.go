package i18n

// Tray menu: status line, recent repositories, Settings and updates.
func trayTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"How long the command ran": "命令运行时长",
			"%d changed":               "已更改 %d 项",
			"Recent repositories":      "最近的仓库", "Settings": "设置", "Check for updates": "检查更新",
		},
		"zh-Hant": {
			"How long the command ran": "命令執行時間",
			"%d changed":               "%d 項變更",
			"Recent repositories":      "最近使用的儲存庫", "Settings": "設定", "Check for updates": "檢查更新",
		},
		"ja": {
			"How long the command ran": "コマンドの実行時間",
			"%d changed":               "%d 件の変更",
			"Recent repositories":      "最近のリポジトリ", "Settings": "設定", "Check for updates": "更新を確認",
		},
		"es": {
			"How long the command ran": "Duración de la ejecución del comando",
			"%d changed":               "Cambios: %d",
			"Recent repositories":      "Repositorios recientes", "Settings": "Configuración", "Check for updates": "Buscar actualizaciones",
		},
		"fr": {
			"How long the command ran": "Durée d’exécution de la commande",
			"%d changed":               "Modifications : %d",
			"Recent repositories":      "Dépôts récents", "Settings": "Paramètres", "Check for updates": "Rechercher des mises à jour",
		},
	}
}

func addTrayWords(all catalogSet) {
	for language, additions := range trayTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			// Words other screens already translate keep their existing text.
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addTrayWords) }
