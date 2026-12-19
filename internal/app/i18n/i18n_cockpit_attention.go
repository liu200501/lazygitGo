package i18n

var cockpitAttentionTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Continue the interrupted %s":                             "继续中断的 %s 操作",
		"Resolve %d conflicted files":                             "解决 %d 个文件中的冲突",
		"Save %d unsaved editor buffers":                          "保存 %d 个未保存的编辑器缓冲区",
		"%d Agent tasks need input":                               "%d 个智能体任务等待输入",
		"%d Agent tasks have failed tests":                        "%d 个智能体任务未通过测试",
		"%d Agent tasks are blocked":                              "%d 个智能体任务已阻塞",
		"%d Agent results are ready for review":                   "%d 个智能体任务的结果可供审查",
		"%d transfers failed or completed partially":              "%d 个传输失败或部分完成",
		"Open Remotes to inspect the failed or partial transfer.": "打开远程仓库，检查失败或部分完成的传输。",
		"Push %d local commits":                                   "推送 %d 个本地提交",
		"Pull %d upstream commits":                                "拉取 %d 个上游提交",
		"Commit %d staged files":                                  "提交 %d 个已暂存文件",
	},
	"zh-Hant": {
		"Continue the interrupted %s":                             "繼續中斷的 %s 操作",
		"Resolve %d conflicted files":                             "解決 %d 個檔案中的衝突",
		"Save %d unsaved editor buffers":                          "儲存 %d 個未儲存的編輯器緩衝區",
		"%d Agent tasks need input":                               "%d 個 AI 代理任務等待輸入",
		"%d Agent tasks have failed tests":                        "%d 個 AI 代理任務未通過測試",
		"%d Agent tasks are blocked":                              "%d 個 AI 代理任務受阻",
		"%d Agent results are ready for review":                   "%d 個 AI 代理任務的結果可供審查",
		"%d transfers failed or completed partially":              "%d 個傳輸失敗或部分完成",
		"Open Remotes to inspect the failed or partial transfer.": "開啟「遠端儲存庫」，檢查失敗或部分完成的傳輸。",
		"Push %d local commits":                                   "推送 %d 個本機提交",
		"Pull %d upstream commits":                                "拉取 %d 個上游提交",
		"Commit %d staged files":                                  "提交 %d 個已暫存檔案",
	},
	"ja": {
		"Continue the interrupted %s":                             "中断した %s 操作を続行",
		"Resolve %d conflicted files":                             "%d 個のファイルの競合を解決",
		"Save %d unsaved editor buffers":                          "未保存のエディターバッファー %d 個を保存",
		"%d Agent tasks need input":                               "%d 件のエージェントタスクが入力を待っています",
		"%d Agent tasks have failed tests":                        "%d 件のエージェントタスクでテストが失敗しています",
		"%d Agent tasks are blocked":                              "%d 件のエージェントタスクがブロックされています",
		"%d Agent results are ready for review":                   "%d 件のエージェントタスクの結果をレビューできます",
		"%d transfers failed or completed partially":              "%d 個の転送が失敗または部分的に完了しました",
		"Open Remotes to inspect the failed or partial transfer.": "リモートを開いて、失敗または部分的に完了した転送を確認してください。",
		"Push %d local commits":                                   "ローカルのコミット %d 件をプッシュ",
		"Pull %d upstream commits":                                "上流ブランチのコミット %d 件をプル",
		"Commit %d staged files":                                  "%d 個のステージ済みファイルをコミット",
	},
	"es": {
		"Continue the interrupted %s":                             "Continuar la operación %s interrumpida",
		"Resolve %d conflicted files":                             "Resolver conflictos · archivos afectados: %d",
		"Save %d unsaved editor buffers":                          "Guardar búferes del editor con cambios sin guardar: %d",
		"%d Agent tasks need input":                               "Tareas de agente que necesitan una respuesta: %d",
		"%d Agent tasks have failed tests":                        "Tareas de agente con pruebas fallidas: %d",
		"%d Agent tasks are blocked":                              "Tareas de agente bloqueadas: %d",
		"%d Agent results are ready for review":                   "Resultados de tareas de agente pendientes de revisión: %d",
		"%d transfers failed or completed partially":              "Transferencias fallidas o completadas parcialmente: %d",
		"Open Remotes to inspect the failed or partial transfer.": "Abre Remotos para inspeccionar las transferencias fallidas o parciales.",
		"Push %d local commits":                                   "Hacer push de commits locales · total: %d",
		"Pull %d upstream commits":                                "Hacer pull de commits upstream · total: %d",
		"Commit %d staged files":                                  "Hacer commit de %d archivos preparados",
	},
	"fr": {
		"Continue the interrupted %s":                             "Poursuivre l’opération %s interrompue",
		"Resolve %d conflicted files":                             "Résoudre les conflits · fichiers concernés : %d",
		"Save %d unsaved editor buffers":                          "Enregistrer les tampons de l’éditeur avec modifications non enregistrées : %d",
		"%d Agent tasks need input":                               "Tâches d’agent qui attendent une réponse : %d",
		"%d Agent tasks have failed tests":                        "Tâches d’agent dont les tests ont échoué : %d",
		"%d Agent tasks are blocked":                              "Tâches d’agent bloquées : %d",
		"%d Agent results are ready for review":                   "Résultats de tâches d’agent prêts pour la revue : %d",
		"%d transfers failed or completed partially":              "Transferts échoués ou partiellement effectués : %d",
		"Open Remotes to inspect the failed or partial transfer.": "Ouvrez Dépôts distants pour inspecter les transferts échoués ou partiels.",
		"Push %d local commits":                                   "Pousser les commits locaux · total : %d",
		"Pull %d upstream commits":                                "Tirer les commits de la branche amont · total : %d",
		"Commit %d staged files":                                  "Créer un commit avec les %d fichiers indexés",
	},
}

func init() {
	for language, entries := range cockpitAttentionTranslations {
		for english, translated := range entries {
			Translations[language][english] = translated
		}
	}
}
