package i18n

// Context-specific polish for interface text that cannot be expressed by
// reusing a general button label or by concatenating compact English units.
// English keeps its established compact UI; these formats are selected only
// for localized interfaces.
func contextPolishTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Toggle diff connectors":                  "切换差异连接带",
			"Show connecting bands between the sides": "显示两侧之间的连接带",
			"Hide connecting bands between the sides": "隐藏两侧之间的连接带",
			"Open change request status":              "开放",
			"Contributor name":                        "姓名",
			"Primary theme button":                    "主要",
			"Pinned commands section":                 "已固定的命令",
			"%d week ago":                             "%d 周前",
			"%d weeks ago":                            "%d 周前",
		},
		"zh-Hant": {
			"Toggle diff connectors":                  "切換差異連接帶",
			"Show connecting bands between the sides": "顯示兩側之間的連接帶",
			"Hide connecting bands between the sides": "隱藏兩側之間的連接帶",
			"Open change request status":              "開放",
			"Contributor name":                        "姓名",
			"Primary theme button":                    "主要",
			"Pinned commands section":                 "已釘選的命令",
			"%d week ago":                             "%d 週前",
			"%d weeks ago":                            "%d 週前",
		},
		"ja": {
			"Toggle diff connectors":                  "差分コネクタの切り替え",
			"Show connecting bands between the sides": "両側をつなぐ帯を表示",
			"Hide connecting bands between the sides": "両側をつなぐ帯を非表示",
			"Open change request status":              "オープン",
			"Contributor name":                        "名前",
			"Primary theme button":                    "プライマリ",
			"Pinned commands section":                 "固定済みのコマンド",
			"%d week ago":                             "%d週間前",
			"%d weeks ago":                            "%d週間前",
		},
		"es": {
			"Toggle diff connectors":                  "Alternar conectores del diff",
			"Show connecting bands between the sides": "Mostrar bandas de conexión entre los lados",
			"Hide connecting bands between the sides": "Ocultar bandas de conexión entre los lados",
			"Open change request status":              "Abierta",
			"Contributor name":                        "Nombre",
			"Primary theme button":                    "Principal",
			"Pinned commands section":                 "Comandos fijados",
			"%d week ago":                             "hace %d semana",
			"%d weeks ago":                            "hace %d semanas",
		},
		"fr": {
			"Toggle diff connectors":                  "Activer ou désactiver les connecteurs du diff",
			"Show connecting bands between the sides": "Afficher les bandes de liaison entre les côtés",
			"Hide connecting bands between the sides": "Masquer les bandes de liaison entre les côtés",
			"Open change request status":              "Ouverte",
			"Contributor name":                        "Nom",
			"Primary theme button":                    "Principal",
			"Pinned commands section":                 "Commandes épinglées",
			"%d week ago":                             "il y a %d semaine",
			"%d weeks ago":                            "il y a %d semaines",
		},
	}
}

func addContextPolishWords(all catalogSet) {
	for language, additions := range contextPolishTranslations() {
		for english, translated := range additions {
			all[language][english] = translated
		}
	}
}

func init() { register(addContextPolishWords) }
