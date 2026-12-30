package i18n

func addWorkspaceToolsWords(all catalogSet) {
	for key, values := range map[string][5]string{
		"Automate bisect":                   {"自动二分查找", "自動二分搜尋", "二分探索を自動化", "Automatizar bisect", "Automatiser la bissection"},
		"Test %d · %s":                      {"第 %d 次测试 · %s", "第 %d 次測試 · %s", "テスト %d · %s", "Prueba %d · %s", "Test %d · %s"},
		"Stop tests":                        {"停止测试", "停止測試", "テストを停止", "Detener pruebas", "Arrêter les tests"},
		"Run a test command on each commit": {"在每个候选提交上运行测试命令", "在每個候選提交上執行測試命令", "候補の各コミットでテストコマンドを実行", "Ejecutar una prueba en cada commit", "Exécuter une commande de test sur chaque commit"},
		"Run only trusted commands. Each checkout runs the command in the repository root.": {
			"请只运行可信命令。每次检出后，都会在仓库根目录执行该命令。",
			"請只執行可信任的命令。每次簽出後，都會在儲存庫根目錄執行該命令。",
			"信頼できるコマンドのみ実行してください。チェックアウトごとにリポジトリのルートで実行します。",
			"Usa solo comandos de confianza. Se ejecutan en la raíz del repositorio tras cada cambio de revisión.",
			"Utilisez uniquement une commande de confiance. Elle sera exécutée à la racine du dépôt à chaque changement de révision.",
		},
		"Exit 0 = good · 1–124 = bad · 125 = skip · other = stop": {
			"退出码 0 表示正常 · 1–124 表示有问题 · 125 跳过 · 其他值停止",
			"結束碼 0 表示正常 · 1–124 表示有問題 · 125 略過 · 其他值停止",
			"終了コード 0 = 正常 · 1–124 = 不良 · 125 = スキップ · その他 = 停止",
			"Salida 0 = correcto · 1–124 = fallo · 125 = omitir · otro = detener",
			"Code 0 = bon · 1–124 = mauvais · 125 = ignorer · autre = arrêter",
		},
		"Test command":         {"测试命令", "測試命令", "テストコマンド", "Comando de prueba", "Commande de test"},
		"Bisect tests stopped": {"二分查找测试已停止", "二分搜尋測試已停止", "二分探索のテストを停止しました", "Pruebas de bisect detenidas", "Tests de bissection arrêtés"},
		"The bisect candidate changed. Check the current revision before continuing.": {
			"候选提交已变更，请核对当前提交后再继续。", "候選提交已變更，請核對目前的提交後再繼續。",
			"候補が変わりました。現在のリビジョンを確認してから続行してください。",
			"El candidato ha cambiado. Comprueba la revisión actual antes de continuar.",
			"Le commit candidat a changé. Vérifiez la révision actuelle avant de continuer.",
		},
		"Tracked files have changed. Review them before continuing.": {
			"已跟踪的文件有改动，请检查后再继续。", "已追蹤的檔案有變更，請檢查後再繼續。",
			"追跡中のファイルに変更があります。確認してから続行してください。",
			"Hay cambios en archivos rastreados. Revísalos antes de continuar.",
			"Des fichiers suivis ont changé. Vérifiez-les avant de continuer.",
		},
		"Saved filters":                {"收藏的筛选条件", "收藏的篩選條件", "保存したフィルター", "Filtros guardados", "Filtres enregistrés"},
		"Could not load saved filters": {"无法加载收藏的筛选条件", "無法載入收藏的篩選條件", "保存したフィルターを読み込めません", "No se pudieron cargar los filtros guardados", "Impossible de charger les filtres enregistrés"},
		"Could not save filters":       {"无法保存筛选条件", "無法儲存篩選條件", "フィルターを保存できません", "No se pudieron guardar los filtros", "Impossible d’enregistrer les filtres"},
		"Filter saved":                 {"已保存筛选条件", "已儲存篩選條件", "フィルターを保存しました", "Filtro guardado", "Filtre enregistré"},
		"Save the current filter or choose one to edit before searching.": {
			"保存当前筛选条件，或选择已收藏的条件，调整后再搜索。", "儲存目前的篩選條件，或選擇已收藏的條件，調整後再搜尋。",
			"現在の条件を保存するか、保存済みの条件を選んで検索前に編集できます。",
			"Guarda el filtro actual o elige uno para editarlo antes de buscar.",
			"Enregistrez le filtre actuel ou choisissez-en un à modifier avant la recherche.",
		},
		"Filter name":         {"筛选名称", "篩選名稱", "フィルター名", "Nombre del filtro", "Nom du filtre"},
		"Save filter":         {"收藏筛选条件", "收藏篩選條件", "フィルターを保存", "Guardar filtro", "Enregistrer le filtre"},
		"Update filter":       {"更新筛选条件", "更新篩選條件", "フィルターを更新", "Actualizar filtro", "Mettre à jour le filtre"},
		"Delete filter":       {"删除筛选条件", "刪除篩選條件", "フィルターを削除", "Eliminar filtro", "Supprimer le filtre"},
		"Back to filters":     {"返回筛选", "返回篩選", "フィルターに戻る", "Volver a los filtros", "Retour aux filtres"},
		"Resume my workspace": {"恢复工作现场", "還原工作狀態", "前回の作業を再開", "Retomar mi espacio de trabajo", "Reprendre mon espace de travail"},
		"Reopen the repositories that were open when the app starts, and each one on its last page with its filters, selection and scroll position": {
			"启动时重新打开上次的仓库，并恢复每个仓库的页面、筛选条件、选中项和滚动位置",
			"啟動時重新開啟上次的儲存庫，並還原每個儲存庫的頁面、篩選條件、選取項目和捲動位置",
			"起動時に前回のリポジトリを開き直し、それぞれのページ、フィルター、選択項目、スクロール位置を復元します",
			"Reabrir al iniciar los repositorios que estaban abiertos, cada uno en su última página con sus filtros, selección y posición de desplazamiento",
			"Rouvrir au démarrage les dépôts qui étaient ouverts, chacun à sa dernière page avec ses filtres, sa sélection et sa position de défilement",
		},
		"Could not save workspace position": {"无法保存工作现场", "無法儲存工作狀態", "作業位置を保存できません", "No se pudo guardar la posición de trabajo", "Impossible d’enregistrer la position de travail"},
	} {
		for i, lang := range []string{"zh-Hans", "zh-Hant", "ja", "es", "fr"} {
			all[lang][key] = values[i]
		}
	}
}

func init() { register(addWorkspaceToolsWords) }
