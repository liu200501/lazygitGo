package i18n

func fileRecoveryTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Conflict recovery": "冲突恢复", "Restore an original unresolved file and its index stages": "恢复原始未解决状态的文件及其索引阶段",
			"Conflict recovery restores the original unresolved file and Git stages. Discard copies and named checkpoints stay separate.": "冲突恢复会将文件还原到冲突尚未解决时的状态，并恢复 Git 暂存区中各阶段的版本。丢弃更改时生成的恢复副本和命名检查点会单独保留。",
			"Restores saved marker bytes, deletions, executable modes, and exact unmerged index stages.":                                  "精确还原保存的冲突标记字节、删除状态、可执行模式及未合并索引阶段。",
			"Restored unresolved conflict %s": "已恢复未解决冲突 %s", "Restore unresolved %s": "恢复未解决冲突 %s",
			"Restore the original conflict markers and index stages 1/2/3":       "恢复原始冲突标记及索引阶段 1/2/3",
			"Restore resolved conflicts individually before unstaging all files": "请先逐个恢复已解决的冲突，再取消暂存所有文件",
			"Restore Unresolved Conflict":                                        "恢复未解决的冲突", "Restore unresolved": "恢复未解决冲突",
			"Retry File Recovery": "重试文件恢复", "Retry restore": "重试恢复", "Retry": "重试",
			"This replaces the current file and index entry with the saved unresolved worktree and original stages 1/2/3. Unrelated files stay untouched. New changes to this file stop the restore before overwriting them.": "这会将当前文件恢复到保存的冲突状态，并还原暂存区中的原始版本（阶段 1、2、3）。其他文件不受影响。如果此文件有新更改，恢复会在覆盖前停止。",
			"Retry resumes the saved worktree/index step after verifying the current file against its after-state. Any newer work on this file is preserved when verification fails.":                                         "重试会先根据记录的操作后状态验证当前文件，再继续执行保存的工作区／暂存区步骤。验证失败时，此文件的后续更改都会保留。",
			"Saved file and ordinary index entry": "已保存的文件和普通暂存区条目", "Original index stages %s": "原始索引阶段 %s",
			"Restored": "已恢复", "Original unresolved state restored": "已恢复原始未解决状态",
			"Interrupted · index pending": "已中断 · 等待恢复暂存区", "The file step finished; retry verifies and resumes the index step": "文件已恢复。重试时将先验证当前状态，再继续恢复暂存区",
			"Interrupted": "已中断", "Retry verifies the after-state before resuming": "重试会先验证记录的操作后状态，再继续恢复",
			"Ready": "就绪", "Ready to restore": "可以恢复",
			"Restore this saved state; newer changes to the same file stop the compare-and-swap": "恢复此保存状态；同一文件的新更改会使比较并交换（CAS）中止",
		},
		"zh-Hant": {
			"Conflict recovery": "衝突復原", "Restore an original unresolved file and its index stages": "還原原始未解決狀態的檔案及其索引階段",
			"Conflict recovery restores the original unresolved file and Git stages. Discard copies and named checkpoints stay separate.": "衝突復原會將檔案還原到衝突尚未解決時的狀態，並還原 Git 暫存區中各階段的版本。捨棄變更時產生的復原副本和具名檢查點會分開保留。",
			"Restores saved marker bytes, deletions, executable modes, and exact unmerged index stages.":                                  "精確還原儲存的衝突標記位元組、刪除狀態、可執行模式及未合併索引階段。",
			"Restored unresolved conflict %s": "已還原未解決衝突 %s", "Restore unresolved %s": "還原未解決衝突 %s",
			"Restore the original conflict markers and index stages 1/2/3":       "還原原始衝突標記及索引階段 1/2/3",
			"Restore resolved conflicts individually before unstaging all files": "請先逐一還原已解決的衝突，再取消暫存所有檔案",
			"Restore Unresolved Conflict":                                        "還原未解決的衝突", "Restore unresolved": "還原未解決衝突",
			"Retry File Recovery": "重試檔案復原", "Retry restore": "重試還原", "Retry": "重試",
			"This replaces the current file and index entry with the saved unresolved worktree and original stages 1/2/3. Unrelated files stay untouched. New changes to this file stop the restore before overwriting them.": "這會將目前檔案還原至已儲存的衝突狀態，並還原暫存區中的原始版本（階段 1、2、3）。其他檔案不受影響。如果此檔案有新變更，還原會在覆寫前停止。",
			"Retry resumes the saved worktree/index step after verifying the current file against its after-state. Any newer work on this file is preserved when verification fails.":                                         "重試會先根據記錄的操作後狀態驗證目前檔案，再繼續執行儲存的工作區／暫存區步驟。驗證失敗時，此檔案的後續變更都會保留。",
			"Saved file and ordinary index entry": "已儲存的檔案和普通暫存區項目", "Original index stages %s": "原始索引階段 %s",
			"Restored": "已還原", "Original unresolved state restored": "已還原原始未解決狀態",
			"Interrupted · index pending": "已中斷 · 等待還原暫存區", "The file step finished; retry verifies and resumes the index step": "檔案已還原。重試時會先驗證目前狀態，再繼續還原暫存區",
			"Interrupted": "已中斷", "Retry verifies the after-state before resuming": "重試會先驗證記錄的操作後狀態，再繼續還原",
			"Ready": "就緒", "Ready to restore": "可以還原",
			"Restore this saved state; newer changes to the same file stop the compare-and-swap": "還原此儲存狀態；同一檔案的新變更會使比較並交換（CAS）中止",
		},
		"ja": {
			"Conflict recovery": "競合の復元", "Restore an original unresolved file and its index stages": "元の未解決状態のファイルとインデックスステージを復元",
			"Conflict recovery restores the original unresolved file and Git stages. Discard copies and named checkpoints stay separate.": "競合の復元では、元の未解決状態のファイルと Git ステージを復元します。破棄時の復元コピーと名前付きチェックポイントは別個に保持されます。",
			"Restores saved marker bytes, deletions, executable modes, and exact unmerged index stages.":                                  "保存した競合マーカーのバイト列、削除状態、実行モード、未マージのインデックスステージを正確に復元します。",
			"Restored unresolved conflict %s": "未解決の競合 %s を復元しました", "Restore unresolved %s": "未解決の競合 %s を復元",
			"Restore the original conflict markers and index stages 1/2/3":       "元の競合マーカーとインデックスステージ 1/2/3 を復元",
			"Restore resolved conflicts individually before unstaging all files": "すべてのファイルのステージを解除する前に、解決済みの競合を個別に復元してください",
			"Restore Unresolved Conflict":                                        "未解決の競合を復元", "Restore unresolved": "未解決の競合を復元",
			"Retry File Recovery": "ファイル復元を再試行", "Retry restore": "復元を再試行", "Retry": "再試行",
			"This replaces the current file and index entry with the saved unresolved worktree and original stages 1/2/3. Unrelated files stay untouched. New changes to this file stop the restore before overwriting them.": "現在のファイルとインデックス項目を、保存した未解決状態のファイルと元のインデックスステージ 1/2/3 で置き換えます。他のファイルは変更しません。このファイルに新しい変更がある場合は、上書きする前に復元を中止します。",
			"Retry resumes the saved worktree/index step after verifying the current file against its after-state. Any newer work on this file is preserved when verification fails.":                                         "再試行では、現在のファイルを記録された操作後の状態と照合してから、保存したワークツリー／インデックスの手順を再開します。照合に失敗した場合、このファイルに対する新しい変更は保持されます。",
			"Saved file and ordinary index entry": "保存したファイルと通常のインデックス項目", "Original index stages %s": "元のインデックスステージ %s",
			"Restored": "復元済み", "Original unresolved state restored": "元の未解決状態を復元しました",
			"Interrupted · index pending": "中断 · インデックスの復元待ち", "The file step finished; retry verifies and resumes the index step": "ファイルの手順は完了しています。再試行では、操作後の状態を照合してからインデックスの手順を再開します",
			"Interrupted": "中断", "Retry verifies the after-state before resuming": "再試行では、再開前に記録された操作後の状態を照合します",
			"Ready": "準備完了", "Ready to restore": "復元できます",
			"Restore this saved state; newer changes to the same file stop the compare-and-swap": "この保存状態を復元します。同じファイルに新しい変更があると、比較・交換（CAS）処理を中止します",
		},
		"es": {
			"Conflict recovery": "Recuperación de conflictos", "Restore an original unresolved file and its index stages": "Restaurar el archivo original con el conflicto sin resolver y sus etapas del índice",
			"Conflict recovery restores the original unresolved file and Git stages. Discard copies and named checkpoints stay separate.": "La recuperación de conflictos restaura el archivo original con el conflicto sin resolver y las etapas de Git. Las copias de recuperación creadas al descartar cambios y los puntos de control con nombre se conservan por separado.",
			"Restores saved marker bytes, deletions, executable modes, and exact unmerged index stages.":                                  "Restaura los bytes guardados de los marcadores de conflicto, las eliminaciones, los modos ejecutables y las etapas exactas del índice sin fusionar.",
			"Restored unresolved conflict %s": "Conflicto sin resolver %s restaurado", "Restore unresolved %s": "Restaurar conflicto sin resolver %s",
			"Restore the original conflict markers and index stages 1/2/3":       "Restaurar los marcadores de conflicto originales y las etapas 1/2/3 del índice",
			"Restore resolved conflicts individually before unstaging all files": "Restaura cada conflicto resuelto antes de quitar del área de preparación todos los archivos",
			"Restore Unresolved Conflict":                                        "Restaurar conflicto sin resolver", "Restore unresolved": "Restaurar conflicto sin resolver",
			"Retry File Recovery": "Reintentar recuperación de archivo", "Retry restore": "Reintentar restauración", "Retry": "Reintentar",
			"This replaces the current file and index entry with the saved unresolved worktree and original stages 1/2/3. Unrelated files stay untouched. New changes to this file stop the restore before overwriting them.": "Esto sustituye el archivo y la entrada del índice actuales por el archivo sin resolver guardado del árbol de trabajo y las etapas originales 1/2/3 del índice. Los demás archivos no cambian. Los cambios nuevos en este archivo detienen la restauración antes de sobrescribirlos.",
			"Retry resumes the saved worktree/index step after verifying the current file against its after-state. Any newer work on this file is preserved when verification fails.":                                         "Reintentar comprueba el archivo actual con el estado posterior registrado y reanuda el paso guardado del árbol de trabajo/índice. Si falla la comprobación, se conservan los cambios más recientes de este archivo.",
			"Saved file and ordinary index entry": "Archivo guardado y entrada normal del índice", "Original index stages %s": "Etapas originales del índice %s",
			"Restored": "Restaurado", "Original unresolved state restored": "Estado original sin resolver restaurado",
			"Interrupted · index pending": "Interrumpido · índice pendiente de restauración", "The file step finished; retry verifies and resumes the index step": "El paso del archivo terminó; reintentar comprueba el estado posterior y reanuda el paso del índice",
			"Interrupted": "Interrumpido", "Retry verifies the after-state before resuming": "Reintentar comprueba el estado posterior registrado antes de reanudar",
			"Ready": "Listo", "Ready to restore": "Listo para restaurar",
			"Restore this saved state; newer changes to the same file stop the compare-and-swap": "Restaurar este estado guardado; los cambios nuevos en el mismo archivo detienen la operación de comparación e intercambio (CAS)",
		},
		"fr": {
			"Conflict recovery": "Récupération de conflit", "Restore an original unresolved file and its index stages": "Restaurer le fichier d’origine avec son conflit non résolu et ses étapes d’index",
			"Conflict recovery restores the original unresolved file and Git stages. Discard copies and named checkpoints stay separate.": "La récupération de conflit restaure le fichier d’origine avec son conflit non résolu et les étapes Git. Les copies de récupération créées lors d’abandons et les points de contrôle nommés sont conservés séparément.",
			"Restores saved marker bytes, deletions, executable modes, and exact unmerged index stages.":                                  "Restaure exactement les octets enregistrés des marqueurs de conflit, les suppressions, les modes exécutables et les étapes non fusionnées de l’index.",
			"Restored unresolved conflict %s": "Conflit non résolu %s restauré", "Restore unresolved %s": "Restaurer le conflit non résolu %s",
			"Restore the original conflict markers and index stages 1/2/3":       "Restaurer les marqueurs de conflit d’origine et les étapes d’index 1/2/3",
			"Restore resolved conflicts individually before unstaging all files": "Restaurez chaque conflit résolu avant de retirer tous les fichiers de l’index",
			"Restore Unresolved Conflict":                                        "Restaurer le conflit non résolu", "Restore unresolved": "Restaurer le conflit non résolu",
			"Retry File Recovery": "Réessayer la récupération du fichier", "Retry restore": "Réessayer la restauration", "Retry": "Réessayer",
			"This replaces the current file and index entry with the saved unresolved worktree and original stages 1/2/3. Unrelated files stay untouched. New changes to this file stop the restore before overwriting them.": "Cette action remplace le fichier et l’entrée d’index actuels par le fichier non résolu enregistré dans l’arbre de travail et les étapes d’index d’origine 1/2/3. Les autres fichiers restent intacts. Toute nouvelle modification de ce fichier interrompt la restauration avant écrasement.",
			"Retry resumes the saved worktree/index step after verifying the current file against its after-state. Any newer work on this file is preserved when verification fails.":                                         "Réessayer vérifie le fichier actuel par rapport à son état ultérieur enregistré, puis reprend l’étape enregistrée de l’arbre de travail/de l’index. Si la vérification échoue, les modifications plus récentes de ce fichier sont conservées.",
			"Saved file and ordinary index entry": "Fichier enregistré et entrée d’index normale", "Original index stages %s": "Étapes d’index d’origine %s",
			"Restored": "Restauré", "Original unresolved state restored": "État non résolu d’origine restauré",
			"Interrupted · index pending": "Interrompu · index en attente de restauration", "The file step finished; retry verifies and resumes the index step": "La restauration du fichier est terminée ; réessayer vérifie l’état ultérieur, puis reprend celle de l’index",
			"Interrupted": "Interrompue", "Retry verifies the after-state before resuming": "Réessayer vérifie l’état ultérieur enregistré avant de reprendre",
			"Ready": "Prêt", "Ready to restore": "Prêt à restaurer",
			"Restore this saved state; newer changes to the same file stop the compare-and-swap": "Restaurer cet état enregistré ; toute modification plus récente du même fichier arrête l’opération de comparaison-échange (CAS)",
		},
	}
}

func addFileRecoveryWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range fileRecoveryTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addFileRecoveryWords) }
