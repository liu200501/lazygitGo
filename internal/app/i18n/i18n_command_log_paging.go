package i18n

func addCommandLogPagingWords(all catalogSet) {
	registerTranslations(all, "zh-Hans", map[string]string{
		"Last hour": "最近 1 小时", "Last 3 hours": "最近 3 小时", "Last 24 hours": "最近 24 小时",
		"Last 3 days": "最近 3 天", "Last week": "最近一周", "All time": "全部时间",
		"All statuses": "全部状态", "Keyboard": "键盘", "lazygitGo actions": "lazygitGo 操作",
		"Status filter": "状态筛选", "Source filter": "来源筛选", "Time range filter": "时间范围筛选",
		"Choose a filter": "选择筛选条件", "Matching commands": "匹配的命令",
		"Try a different search, status, source or time range.": "请尝试其他搜索词、状态、来源或时间范围。",
		"Command history": "命令历史", "Command status": "命令状态", "Command actions": "命令操作",
		"Copy or inspect this command": "复制或查看此命令", "Show output": "显示输出", "Hide output": "隐藏输出",
		"Copy command": "复制命令", "Copy output": "复制输出",
		"Showing %d of %d commands": "正在显示 %d 条命令，共 %d 条",
		"Scroll down to load more":  "向下滚动以加载更多", "Open Command log": "打开命令日志",
	})
	registerTranslations(all, "zh-Hant", map[string]string{
		"Last hour": "最近 1 小時", "Last 3 hours": "最近 3 小時", "Last 24 hours": "最近 24 小時",
		"Last 3 days": "最近 3 天", "Last week": "最近一週", "All time": "全部時間",
		"All statuses": "全部狀態", "Keyboard": "鍵盤", "lazygitGo actions": "lazygitGo 操作",
		"Status filter": "狀態篩選", "Source filter": "來源篩選", "Time range filter": "時間範圍篩選",
		"Choose a filter": "選擇篩選條件", "Matching commands": "符合的命令",
		"Try a different search, status, source or time range.": "請嘗試其他搜尋內容、狀態、來源或時間範圍。",
		"Command history": "命令歷史", "Command status": "命令狀態", "Command actions": "命令操作",
		"Copy or inspect this command": "複製或檢視此命令", "Show output": "顯示輸出", "Hide output": "隱藏輸出",
		"Copy command": "複製命令", "Copy output": "複製輸出",
		"Showing %d of %d commands": "正在顯示 %d 個命令，共 %d 個",
		"Scroll down to load more":  "向下捲動以載入更多", "Open Command log": "開啟命令日誌",
	})
	registerTranslations(all, "ja", map[string]string{
		"Last hour": "過去1時間", "Last 3 hours": "過去3時間", "Last 24 hours": "過去24時間",
		"Last 3 days": "過去3日間", "Last week": "過去1週間", "All time": "全期間",
		"All statuses": "すべてのステータス", "Keyboard": "キーボード", "lazygitGo actions": "lazygitGo の操作",
		"Status filter": "ステータスフィルター", "Source filter": "ソースフィルター", "Time range filter": "期間フィルター",
		"Choose a filter": "フィルターを選択", "Matching commands": "一致するコマンド",
		"Try a different search, status, source or time range.": "検索条件、ステータス、ソース、期間を変更してください。",
		"Command history": "コマンド履歴", "Command status": "コマンドステータス", "Command actions": "コマンド操作",
		"Copy or inspect this command": "このコマンドをコピーするか、詳細を確認", "Show output": "出力を表示", "Hide output": "出力を非表示",
		"Copy command": "コマンドをコピー", "Copy output": "出力をコピー",
		"Showing %d of %d commands": "全 %[2]d 件中 %[1]d 件のコマンドを表示中",
		"Scroll down to load more":  "下にスクロールしてさらに読み込む", "Open Command log": "コマンドログを開く",
	})
	registerTranslations(all, "es", map[string]string{
		"Last hour": "Última hora", "Last 3 hours": "Últimas 3 horas", "Last 24 hours": "Últimas 24 horas",
		"Last 3 days": "Últimos 3 días", "Last week": "Últimos 7 días", "All time": "Todo el periodo",
		"All statuses": "Todos los estados", "Keyboard": "Teclado", "lazygitGo actions": "Acciones de lazygitGo",
		"Status filter": "Filtro de estado", "Source filter": "Filtro de origen", "Time range filter": "Filtro de periodo",
		"Choose a filter": "Elegir un filtro", "Matching commands": "Comandos coincidentes",
		"Try a different search, status, source or time range.": "Prueba con otra búsqueda, otro estado, otro origen u otro periodo.",
		"Command history": "Historial de comandos", "Command status": "Estado del comando", "Command actions": "Acciones del comando",
		"Copy or inspect this command": "Copiar o inspeccionar este comando", "Show output": "Mostrar salida", "Hide output": "Ocultar salida",
		"Copy command": "Copiar comando", "Copy output": "Copiar salida",
		"Showing %d of %d commands": "Mostrando %d de %d comandos",
		"Scroll down to load more":  "Desplázate hacia abajo para cargar más", "Open Command log": "Abrir el registro de comandos",
	})
	registerTranslations(all, "fr", map[string]string{
		"Last hour": "Dernière heure", "Last 3 hours": "3 dernières heures", "Last 24 hours": "Dernières 24 heures",
		"Last 3 days": "3 derniers jours", "Last week": "7 derniers jours", "All time": "Toute la période",
		"All statuses": "Tous les statuts", "Keyboard": "Clavier", "lazygitGo actions": "Actions lazygitGo",
		"Status filter": "Filtre de statut", "Source filter": "Filtre de source", "Time range filter": "Filtre de période",
		"Choose a filter": "Choisir un filtre", "Matching commands": "Commandes correspondantes",
		"Try a different search, status, source or time range.": "Essayez une autre recherche, un autre statut, une autre source ou une autre période.",
		"Command history": "Historique des commandes", "Command status": "Statut de la commande", "Command actions": "Actions de la commande",
		"Copy or inspect this command": "Copier ou examiner cette commande", "Show output": "Afficher la sortie", "Hide output": "Masquer la sortie",
		"Copy command": "Copier la commande", "Copy output": "Copier la sortie",
		"Showing %d of %d commands": "Affichage de %d commandes sur %d",
		"Scroll down to load more":  "Faites défiler vers le bas pour charger la suite", "Open Command log": "Ouvrir le journal des commandes",
	})
}

func init() { register(addCommandLogPagingWords) }

// registerTranslations adds one independently owned language catalog without
// allowing later locale literals to leak into another language's table.
func registerTranslations(all catalogSet, language string, entries map[string]string) {
	for english, translated := range entries {
		all[language][english] = translated
	}
}
