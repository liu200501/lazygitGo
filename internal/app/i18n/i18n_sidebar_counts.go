package i18n

// The Workspace settings that choose which sidebar tabs show a count.
func sidebarCountTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Sidebar counts": "侧边栏计数",
			"Choose which tabs show their item count": "选择要显示项目数量的标签页",
			"Show %s count": "显示%s数量",
		},
		"zh-Hant": {
			"Sidebar counts": "側欄計數",
			"Choose which tabs show their item count": "選擇哪些分頁顯示數量",
			"Show %s count": "顯示%s數量",
		},
		"ja": {
			"Sidebar counts": "サイドバーの件数",
			"Choose which tabs show their item count": "件数を表示するタブを選択",
			"Show %s count": "%sの件数を表示",
		},
		"es": {
			"Sidebar counts": "Contadores de la barra lateral",
			"Choose which tabs show their item count": "Elige qué pestañas muestran su número de elementos",
			"Show %s count": "Mostrar el contador de %s",
		},
		"fr": {
			"Sidebar counts": "Compteurs de la barre latérale",
			"Choose which tabs show their item count": "Choisissez les onglets qui affichent leur nombre d’éléments",
			"Show %s count": "Afficher le compteur de %s",
		},
	}
}

func addSidebarCountsWords(all catalogSet) {
	for language, additions := range sidebarCountTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addSidebarCountsWords) }
