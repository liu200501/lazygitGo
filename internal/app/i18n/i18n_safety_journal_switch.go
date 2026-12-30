package i18n

// The safety journal switch and the redesigned Recovery & checkpoints dialog.
func safetyJournalSwitchTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Recovery sections":     "恢复标签页",
			"Safety journal":        "安全日志",
			"Safety journal is on":  "安全日志已开启",
			"Safety journal is off": "安全日志已关闭",
			"Save a recovery point before actions so they can be undone": "在执行操作前保存恢复点，以便撤销",
			"Turn the safety journal off":                                "关闭安全日志",
			"Turn the safety journal on":                                 "开启安全日志",
			"Commit, amend, stash, rebase, soft and mixed reset, checkout, merge, branch changes and similar actions run faster while it is off, but no recovery point is saved for them. Staging, discarding selected lines, hard reset, Continue, Skip and Abort can still be recovered.": "关闭后，提交、修改提交、储藏、变基、soft 和 mixed 重置、检出、合并、分支变更等操作会更快，但不会为它们保存恢复点。暂存、丢弃选中行、hard 重置以及继续、跳过和中止仍可恢复。",
			"The safety journal is off. Commit, stash, checkout, merge and similar actions are not backed up. Staging and discarding selected lines can still be undone.":                                                                                                                   "安全日志已关闭。提交、储藏、检出、合并等操作不会被备份；暂存和丢弃选中行仍可撤销。",
			"Turn on": "开启",
			"Recovery points and undo for your actions": "操作的恢复点与撤销",
			"Nothing recorded yet":                      "暂无记录",
			"Commit, stash, checkout, merge and similar actions are not recorded while the safety journal is off. Staging and discarding selected lines still are.": "安全日志关闭期间，提交、储藏、检出、合并等操作不会被记录；暂存和丢弃选中行仍会被记录。",
			"Recovery points appear here": "恢复点会显示在这里",
			"No recent change can be undone safely. The safety journal is off, so commit, stash, checkout, merge and similar actions are not recorded; staging and discarding selected lines always are.":                                                               "最近没有可以安全撤销的更改。安全日志已关闭，提交、储藏、检出、合并等操作不会被记录；暂存和丢弃选中行始终会被记录。",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this off, commit, stash, discarding whole files, checkout, merge, revert and branch changes take no recovery point and run faster. Click to turn it on.":                      "暂存和丢弃选中行的操作始终可用 Ctrl+Z 撤销。关闭安全日志时，提交、储藏、丢弃整个文件的更改、检出、合并、回退提交和分支变更不会创建恢复点，执行速度更快。点击开启。",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this on, commit, stash, discarding whole files, checkout, merge, revert and branch changes are also backed up first, which costs time on each of them. Click to turn it off.": "暂存和丢弃选中行的操作始终可用 Ctrl+Z 撤销。开启安全日志后，提交、储藏、丢弃整个文件的更改、检出、合并、回退提交和分支变更前也会先备份，每次操作都需要更多时间。点击关闭。",
		},
		"zh-Hant": {
			"Recovery sections":     "復原分頁",
			"Safety journal":        "安全日誌",
			"Safety journal is on":  "安全日誌已開啟",
			"Safety journal is off": "安全日誌已關閉",
			"Save a recovery point before actions so they can be undone": "在執行操作前儲存復原點，以便復原",
			"Turn the safety journal off":                                "關閉安全日誌",
			"Turn the safety journal on":                                 "開啟安全日誌",
			"Commit, amend, stash, rebase, soft and mixed reset, checkout, merge, branch changes and similar actions run faster while it is off, but no recovery point is saved for them. Staging, discarding selected lines, hard reset, Continue, Skip and Abort can still be recovered.": "關閉後，提交、修改提交、儲藏、rebase、soft 和 mixed 重設、簽出、合併、分支變更等操作會更快，但不會為它們儲存復原點。暫存、捨棄選取行、hard 重設以及繼續、略過和中止仍可復原。",
			"The safety journal is off. Commit, stash, checkout, merge and similar actions are not backed up. Staging and discarding selected lines can still be undone.":                                                                                                                   "安全日誌已關閉。提交、儲藏、簽出、合併等操作不會被備份；暫存和捨棄選取行仍可復原。",
			"Turn on": "開啟",
			"Recovery points and undo for your actions": "操作的復原點與復原",
			"Nothing recorded yet":                      "尚無記錄",
			"Commit, stash, checkout, merge and similar actions are not recorded while the safety journal is off. Staging and discarding selected lines still are.": "安全日誌關閉期間，提交、儲藏、簽出、合併等操作不會被記錄；暫存和捨棄選取行仍會被記錄。",
			"Recovery points appear here": "復原點會顯示在這裡",
			"No recent change can be undone safely. The safety journal is off, so commit, stash, checkout, merge and similar actions are not recorded; staging and discarding selected lines always are.":                                                               "最近沒有可以安全復原的變更。安全日誌已關閉，提交、儲藏、簽出、合併等操作不會被記錄；暫存和捨棄選取行一律會被記錄。",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this off, commit, stash, discarding whole files, checkout, merge, revert and branch changes take no recovery point and run faster. Click to turn it on.":                      "暫存和捨棄選取行一律可以用 Ctrl+Z 復原。關閉後，提交、儲藏、捨棄整個檔案、簽出、合併、反向提交和分支變更不建立復原點，執行更快。按一下即可開啟。",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this on, commit, stash, discarding whole files, checkout, merge, revert and branch changes are also backed up first, which costs time on each of them. Click to turn it off.": "暫存和捨棄選取行一律可以用 Ctrl+Z 復原。開啟後，提交、儲藏、捨棄整個檔案、簽出、合併、反向提交和分支變更也會先被備份，每次都會多花時間。按一下即可關閉。",
		},
		"ja": {
			"Recovery sections":     "復元のセクション",
			"Safety journal":        "安全ジャーナル",
			"Safety journal is on":  "安全ジャーナルはオンです",
			"Safety journal is off": "安全ジャーナルはオフです",
			"Save a recovery point before actions so they can be undone": "操作の前に復元ポイントを保存し、元に戻せるようにします",
			"Turn the safety journal off":                                "安全ジャーナルをオフにする",
			"Turn the safety journal on":                                 "安全ジャーナルをオンにする",
			"Commit, amend, stash, rebase, soft and mixed reset, checkout, merge, branch changes and similar actions run faster while it is off, but no recovery point is saved for them. Staging, discarding selected lines, hard reset, Continue, Skip and Abort can still be recovered.": "オフにすると、コミット、コミットの修正、スタッシュ、リベース、soft と mixed のリセット、チェックアウト、マージ、ブランチの変更などは速くなりますが、復元ポイントは保存されません。ステージ、選択行の破棄、hard リセット、続行、スキップ、中止は引き続き復元できます。",
			"The safety journal is off. Commit, stash, checkout, merge and similar actions are not backed up. Staging and discarding selected lines can still be undone.":                                                                                                                   "安全ジャーナルはオフです。コミット、スタッシュ、チェックアウト、マージなどはバックアップされません。ステージと選択行の破棄は引き続き元に戻せます。",
			"Turn on": "オンにする",
			"Recovery points and undo for your actions": "操作の復元ポイントと取り消し",
			"Nothing recorded yet":                      "まだ記録はありません",
			"Commit, stash, checkout, merge and similar actions are not recorded while the safety journal is off. Staging and discarding selected lines still are.": "安全ジャーナルがオフの間、コミット、スタッシュ、チェックアウト、マージなどは記録されません。ステージと選択行の破棄は引き続き記録されます。",
			"Recovery points appear here": "復元ポイントはここに表示されます",
			"No recent change can be undone safely. The safety journal is off, so commit, stash, checkout, merge and similar actions are not recorded; staging and discarding selected lines always are.":                                                               "最近の変更で、安全に元に戻せるものはありません。安全ジャーナルがオフのため、コミット、スタッシュ、チェックアウト、マージなどは記録されません。ステージと選択行の破棄は常に記録されます。",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this off, commit, stash, discarding whole files, checkout, merge, revert and branch changes take no recovery point and run faster. Click to turn it on.":                      "ステージと選択行の破棄は、いつでも Ctrl+Z で元に戻せます。オフにすると、コミット、スタッシュ、ファイル全体の破棄、チェックアウト、マージ、リバート、ブランチの変更は復元ポイントを作成せず、速く動作します。クリックでオンにします。",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this on, commit, stash, discarding whole files, checkout, merge, revert and branch changes are also backed up first, which costs time on each of them. Click to turn it off.": "ステージと選択行の破棄は、いつでも Ctrl+Z で元に戻せます。オンにすると、コミット、スタッシュ、ファイル全体の破棄、チェックアウト、マージ、リバート、ブランチの変更も先にバックアップされ、そのたびに時間がかかります。クリックでオフにします。",
		},
		"es": {
			"Recovery sections":     "Secciones de recuperación",
			"Safety journal":        "Diario de seguridad",
			"Safety journal is on":  "El diario de seguridad está activado",
			"Safety journal is off": "El diario de seguridad está desactivado",
			"Save a recovery point before actions so they can be undone": "Guarda un punto de recuperación antes de las acciones para poder deshacerlas",
			"Turn the safety journal off":                                "Desactivar el diario de seguridad",
			"Turn the safety journal on":                                 "Activar el diario de seguridad",
			"Commit, amend, stash, rebase, soft and mixed reset, checkout, merge, branch changes and similar actions run faster while it is off, but no recovery point is saved for them. Staging, discarding selected lines, hard reset, Continue, Skip and Abort can still be recovered.": "Con el diario desactivado, el commit, amend, stash, rebase, reset soft y mixed, checkout, la fusión, los cambios de ramas y acciones similares se ejecutan más rápido, pero no generan un punto de recuperación. Preparar, descartar líneas seleccionadas, reset hard, continuar, omitir y abortar se pueden seguir recuperando.",
			"The safety journal is off. Commit, stash, checkout, merge and similar actions are not backed up. Staging and discarding selected lines can still be undone.":                                                                                                                   "El diario de seguridad está desactivado. El commit, stash, checkout, la fusión y acciones similares no generan copias de seguridad. Preparar y descartar líneas seleccionadas sí se pueden deshacer.",
			"Turn on": "Activar",
			"Recovery points and undo for your actions": "Puntos de recuperación y opciones para deshacer acciones",
			"Nothing recorded yet":                      "Aún no hay nada registrado",
			"Commit, stash, checkout, merge and similar actions are not recorded while the safety journal is off. Staging and discarding selected lines still are.": "No se registran el commit, stash, checkout, las fusiones y acciones similares mientras el diario de seguridad está desactivado. Preparar y descartar líneas seleccionadas sí se registran.",
			"Recovery points appear here": "Los puntos de recuperación aparecen aquí",
			"No recent change can be undone safely. The safety journal is off, so commit, stash, checkout, merge and similar actions are not recorded; staging and discarding selected lines always are.":                                                               "No hay ningún cambio reciente que se pueda deshacer con seguridad. El diario de seguridad está desactivado, así que el commit, stash, checkout, la fusión y acciones similares no se registran; preparar y descartar líneas seleccionadas siempre se registran.",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this off, commit, stash, discarding whole files, checkout, merge, revert and branch changes take no recovery point and run faster. Click to turn it on.":                      "Preparar y descartar líneas seleccionadas siempre se pueden deshacer con Ctrl+Z. Con el diario desactivado, el commit, stash, descartar archivos completos, checkout, la fusión, la reversión y los cambios de ramas no crean un punto de recuperación y se ejecutan más rápido. Haz clic para activarlo.",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this on, commit, stash, discarding whole files, checkout, merge, revert and branch changes are also backed up first, which costs time on each of them. Click to turn it off.": "Preparar y descartar líneas seleccionadas siempre se pueden deshacer con Ctrl+Z. Con el diario activado, el commit, stash, descartar archivos completos, checkout, la fusión, la reversión y los cambios de ramas también generan primero una copia de seguridad, lo que tarda en cada operación. Haz clic para desactivarlo.",
		},
		"fr": {
			"Recovery sections":     "Sections de récupération",
			"Safety journal":        "Journal de sécurité",
			"Safety journal is on":  "Le journal de sécurité est activé",
			"Safety journal is off": "Le journal de sécurité est désactivé",
			"Save a recovery point before actions so they can be undone": "Enregistre un point de récupération avant les actions pour pouvoir les annuler",
			"Turn the safety journal off":                                "Désactiver le journal de sécurité",
			"Turn the safety journal on":                                 "Activer le journal de sécurité",
			"Commit, amend, stash, rebase, soft and mixed reset, checkout, merge, branch changes and similar actions run faster while it is off, but no recovery point is saved for them. Staging, discarding selected lines, hard reset, Continue, Skip and Abort can still be recovered.": "Lorsque le journal est désactivé, le commit, l’amendement, la mise en stash, le rebase, la réinitialisation soft et mixed, le checkout, la fusion, les modifications de branches et les actions similaires sont plus rapides, mais sans point de récupération. L’indexation, l’abandon de lignes sélectionnées, la réinitialisation hard, la poursuite, le saut et l’abandon d’opération restent récupérables.",
			"The safety journal is off. Commit, stash, checkout, merge and similar actions are not backed up. Staging and discarding selected lines can still be undone.":                                                                                                                   "Le journal de sécurité est désactivé. Le commit, la mise en stash, le basculement, la fusion et les actions similaires ne sont pas sauvegardés. L’indexation et l’abandon de lignes sélectionnées peuvent toujours être annulés.",
			"Turn on": "Activer",
			"Recovery points and undo for your actions": "Points de récupération et annulation de vos actions",
			"Nothing recorded yet":                      "Rien d’enregistré pour l’instant",
			"Commit, stash, checkout, merge and similar actions are not recorded while the safety journal is off. Staging and discarding selected lines still are.": "Le commit, la mise en stash, le basculement, la fusion et les actions similaires ne sont pas enregistrés tant que le journal de sécurité est désactivé. L’indexation et l’abandon de lignes sélectionnées le sont toujours.",
			"Recovery points appear here": "Les points de récupération apparaissent ici",
			"No recent change can be undone safely. The safety journal is off, so commit, stash, checkout, merge and similar actions are not recorded; staging and discarding selected lines always are.":                                                               "Aucune modification récente ne peut être annulée en toute sécurité. Le journal de sécurité est désactivé : le commit, la mise en stash, le basculement, la fusion et les actions similaires ne sont pas enregistrés ; l’indexation et l’abandon de lignes sélectionnées le sont toujours.",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this off, commit, stash, discarding whole files, checkout, merge, revert and branch changes take no recovery point and run faster. Click to turn it on.":                      "L’indexation et l’abandon de lignes sélectionnées peuvent toujours être annulés avec Ctrl+Z. Lorsque le journal est désactivé, le commit, la mise en stash, l’abandon de fichiers entiers, le checkout, la fusion, le revert et les modifications de branches ne créent pas de point de récupération et sont plus rapides. Cliquez pour l’activer.",
			"Staging and discarding selected lines can always be undone with Ctrl+Z. With this on, commit, stash, discarding whole files, checkout, merge, revert and branch changes are also backed up first, which costs time on each of them. Click to turn it off.": "L’indexation et l’abandon de lignes sélectionnées peuvent toujours être annulés avec Ctrl+Z. Lorsque le journal est activé, le commit, la mise en stash, l’abandon de fichiers entiers, le checkout, la fusion, le revert et les modifications de branches sont aussi sauvegardés au préalable, ce qui prend du temps à chaque opération. Cliquez pour le désactiver.",
		},
	}
}

func addSafetyJournalSwitchWords(all catalogSet) {
	for language, additions := range safetyJournalSwitchTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addSafetyJournalSwitchWords) }
