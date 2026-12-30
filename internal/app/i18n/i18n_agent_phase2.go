package i18n

func agentPhase2Translations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Status":          "状态",
			"Tests":           "测试",
			"Session":         "会话",
			"Reference":       "引用",
			"Snapshot":        "快照",
			"Recent activity": "最近活动",
		},
		"zh-Hant": {
			"Status":          "狀態",
			"Tests":           "測試",
			"Session":         "工作階段",
			"Reference":       "參照",
			"Snapshot":        "快照",
			"Recent activity": "最近活動",
		},
		"ja": {
			"Status":          "ステータス",
			"Tests":           "テスト",
			"Session":         "セッション",
			"Reference":       "参照",
			"Snapshot":        "スナップショット",
			"Recent activity": "最近のアクティビティ",
		},
		"es": {
			"Status":          "Estado",
			"Tests":           "Pruebas",
			"Session":         "Sesión",
			"Reference":       "Referencia",
			"Snapshot":        "Instantánea",
			"Recent activity": "Actividad reciente",
		},
		"fr": {
			"Status":          "Statut",
			"Tests":           "Tests",
			"Session":         "Session",
			"Reference":       "Référence",
			"Snapshot":        "Instantané",
			"Recent activity": "Activité récente",
		},
	}
}

func addAgentPhase2Words(all catalogSet) {
	for language, entries := range agentPhase2Translations() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addAgentPhase2Words) }
