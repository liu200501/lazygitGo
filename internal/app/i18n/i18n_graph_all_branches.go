package i18n

// Graph scope and commit order.
var graphPreferenceTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Open the Graph on every branch", "提交图默认显示所有分支", "提交圖預設顯示所有分支", "グラフをすべてのブランチで開く", "Abrir el grafo con todas las ramas", "Ouvrir le graphe sur toutes les branches"},
	{"The Graph shows all branches when it opens, not only the one checked out. History always shows the checked-out branch.",
		"提交图打开时显示所有分支，而不只是当前检出的分支。历史记录始终显示当前检出的分支。",
		"提交圖開啟時顯示所有分支，而不只是目前簽出的分支。歷史記錄一律顯示目前簽出的分支。",
		"グラフは開いたときにチェックアウト中のブランチだけでなく、すべてのブランチを表示します。履歴は常にチェックアウト中のブランチを表示します。",
		"El grafo muestra todas las ramas al abrirse, no solo la que está activa. El historial siempre muestra la rama activa.",
		"Le graphe affiche toutes les branches à l’ouverture, pas seulement celle qui est extraite. L’historique affiche toujours la branche extraite."},
	{"Toggle opening the Graph on every branch", "切换提交图默认是否显示所有分支", "切換提交圖預設是否顯示所有分支", "グラフをすべてのブランチで開くかを切り替え", "Alternar abrir el grafo con todas las ramas", "Basculer l’ouverture du graphe sur toutes les branches"},
	{"Open the Graph on all branches, or on the branch checked out", "打开提交图时显示所有分支，或仅显示当前检出的分支", "開啟提交圖時顯示所有分支，或僅顯示目前簽出的分支", "グラフをすべてのブランチで開くか、チェックアウト中のブランチで開く", "Abre el grafo con todas las ramas o con la rama activa", "Ouvrir le graphe sur toutes les branches ou uniquement sur la branche active"},
	{"Sort graph", "提交图排序", "提交圖排序", "グラフの並べ替え", "Ordenar el grafo", "Trier le graphe"},
	{"Date order", "日期顺序", "日期順序", "日付順", "Orden por fecha", "Ordre chronologique"},
	{"Topological order", "拓扑顺序", "拓撲順序", "トポロジカル順", "Orden topológico", "Ordre topologique"},
	{"Show newer commits first, keeping parents below their children",
		"优先显示较新的提交，父提交始终位于子提交下方",
		"優先顯示較新的提交，父提交一律位於子提交下方",
		"新しいコミットを優先し、親コミットは常に子コミットの下に表示します",
		"Mostrar primero los commits más recientes, con los padres debajo de sus hijos",
		"Afficher les commits récents en premier, avec les parents sous leurs enfants"},
	{"Keep commits on the same branch together", "将同一分支的提交排在一起", "將同一分支的提交排在一起", "同じブランチのコミットをまとめて表示します", "Agrupar los commits de una misma rama", "Regrouper les commits d’une même branche"},
}

func addGraphAllBranchesWords(all catalogSet) {
	for _, entry := range graphPreferenceTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addGraphAllBranchesWords) }
