package i18n

// Tray menu: status line, recent repositories, Settings and updates.
var trayTranslations = map[string]map[string]string{
	"zh-Hans": {
		"How long the command ran": "命令运行时长",
		"%d changed":               "已更改 %d 项", "%d agent tasks need attention": "%d 个智能体任务需要处理",
		"Recent repositories": "最近的仓库", "Settings": "设置", "Check for updates": "检查更新",
	},
	"zh-Hant": {
		"How long the command ran": "命令執行時間",
		"%d changed":               "%d 項變更", "%d agent tasks need attention": "%d 個 AI 代理任務需要處理",
		"Recent repositories": "最近使用的儲存庫", "Settings": "設定", "Check for updates": "檢查更新",
	},
	"ja": {
		"How long the command ran": "コマンドの実行時間",
		"%d changed":               "%d 件の変更", "%d agent tasks need attention": "%d 件のエージェントタスクに対応が必要です",
		"Recent repositories": "最近のリポジトリ", "Settings": "設定", "Check for updates": "更新を確認",
	},
	"es": {
		"How long the command ran": "Duración de la ejecución del comando",
		"%d changed":               "Cambios: %d", "%d agent tasks need attention": "%d tareas de agente requieren atención",
		"Recent repositories": "Repositorios recientes", "Settings": "Configuración", "Check for updates": "Buscar actualizaciones",
	},
	"fr": {
		"How long the command ran": "Durée d’exécution de la commande",
		"%d changed":               "Modifications : %d", "%d agent tasks need attention": "%d tâches d’agent demandent votre attention",
		"Recent repositories": "Dépôts récents", "Settings": "Paramètres", "Check for updates": "Rechercher des mises à jour",
	},
}

func init() {
	for language, additions := range trayTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			// Words other screens already translate keep their existing text.
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}
