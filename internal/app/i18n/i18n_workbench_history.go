package i18n

func addWorkbenchHistoryWords(all catalogSet) {
	for language, entries := range map[string]map[string]string{
		"zh-Hans": {"Read this history again": "重新读取这段历史", "Message, or @author": "提交信息，或 @作者", "Filter this history": "筛选这段历史", "Maximize history": "最大化历史", "Restore history": "还原历史", "Show the details again": "重新显示详情", "Give the history the room of the details": "收起详情，扩大历史区域", "Search and filter this history": "搜索并筛选这段历史", "Clear the filter and show every commit": "清除筛选并显示所有提交"},
		"zh-Hant": {"Read this history again": "重新讀取這段歷史", "Message, or @author": "提交訊息，或 @作者", "Filter this history": "篩選這段歷史", "Maximize history": "最大化歷史", "Restore history": "還原歷史", "Show the details again": "重新顯示詳細資料", "Give the history the room of the details": "收合詳細資料，擴大歷史區域", "Search and filter this history": "搜尋並篩選這段歷史", "Clear the filter and show every commit": "清除篩選並顯示所有提交"},
		"ja":      {"Read this history again": "この履歴を読み直す", "Message, or @author": "メッセージ、または @作者", "Filter this history": "この履歴を絞り込む", "Maximize history": "履歴を最大化", "Restore history": "履歴を元に戻す", "Show the details again": "詳細を再表示", "Give the history the room of the details": "詳細の場所を履歴に使う", "Search and filter this history": "この履歴を検索・絞り込み", "Clear the filter and show every commit": "絞り込みを解除してすべてのコミットを表示"},
		"ko":      {"Read this history again": "이 기록 다시 읽기", "Message, or @author": "메시지 또는 @작성자", "Filter this history": "이 기록 필터링", "Maximize history": "기록 최대화", "Restore history": "기록 복원", "Show the details again": "세부 정보 다시 표시", "Give the history the room of the details": "세부 정보 영역을 기록에 할당", "Search and filter this history": "이 기록 검색 및 필터링", "Clear the filter and show every commit": "필터를 지우고 모든 커밋 표시"},
		"es":      {"Read this history again": "Volver a leer este historial", "Message, or @author": "Mensaje o @autor", "Filter this history": "Filtrar este historial", "Maximize history": "Maximizar el historial", "Restore history": "Restaurar el historial", "Show the details again": "Mostrar los detalles de nuevo", "Give the history the room of the details": "Dar al historial el espacio de los detalles", "Search and filter this history": "Buscar y filtrar este historial", "Clear the filter and show every commit": "Quitar el filtro y mostrar todos los commits"},
		"fr":      {"Read this history again": "Relire cet historique", "Message, or @author": "Message, ou @auteur", "Filter this history": "Filtrer cet historique", "Maximize history": "Agrandir l’historique", "Restore history": "Restaurer l’historique", "Show the details again": "Réafficher les détails", "Give the history the room of the details": "Donner à l’historique la place des détails", "Search and filter this history": "Rechercher et filtrer cet historique", "Clear the filter and show every commit": "Effacer le filtre et afficher tous les commits"},
	} {
		for english, localized := range entries {
			if _, exists := all[language][english]; !exists {
				all[language][english] = localized
			}
		}
	}
}

func init() { register(addWorkbenchHistoryWords) }
