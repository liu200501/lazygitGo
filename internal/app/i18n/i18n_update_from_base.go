package i18n

// Update from default branch fetches, keeps a backup and rebases the current
// branch onto the remote's default branch.
func updateFromBaseTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"This request has conflicts with its target branch.": "此请求与目标分支存在冲突。",
			"This request is behind its target branch.":          "此请求落后于目标分支。",
			"Update branch": "更新分支",
			"Check the branch out and rebase it onto the target branch": "检出该分支并变基到目标分支",
			"Update %s from %s?": "从 %[2]s 更新 %[1]s？",
			"Updated %s from %s": "已从 %[2]s 更新 %[1]s",
			"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "先检出该分支，再从远程获取更新，为该分支的最新提交创建 backup/ 备份分支，并变基到请求的目标分支。未提交的更改可能阻止检出。完成后请使用“强制推送（with lease）”。",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "先从远程获取更新，为当前分支的最新提交创建 backup/ 备份分支，再变基到请求的目标分支。冲突会在冲突解决器中处理。完成后请使用“强制推送（with lease）”。",
			"Rebase onto latest (with backup)":   "变基到最新提交（先备份）",
			"Update Branch":                      "更新分支",
			"Update %s from the default branch?": "从默认分支更新 %s？",
			"Update":                             "更新",
			"Updated %s from the default branch": "已从默认分支更新 %s",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "先从远程获取更新，为当前分支的最新提交创建 backup/ 备份分支，再变基到远程默认分支。冲突会在冲突解决器中处理。完成后请使用“强制推送（with lease）”。",
		},
		"zh-Hant": {
			"This request has conflicts with its target branch.": "此請求與目標分支存在衝突。",
			"This request is behind its target branch.":          "此請求落後於目標分支。",
			"Update branch": "更新分支",
			"Check the branch out and rebase it onto the target branch": "簽出該分支並將其 rebase 到目標分支",
			"Update %s from %s?": "從 %[2]s 更新 %[1]s？",
			"Updated %s from %s": "已從 %[2]s 更新 %[1]s",
			"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "先簽出該分支，再從遠端擷取更新，為該分支的最新提交建立 backup/ 備份分支，並 rebase 到請求的目標分支。未提交的變更可能導致無法簽出。完成後請使用「強制推送（with lease）」。",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "先從遠端擷取更新，為目前分支的最新提交建立 backup/ 備份分支，再 rebase 到請求的目標分支。衝突會在衝突解決器中處理。完成後請使用「強制推送（with lease）」。",
			"Rebase onto latest (with backup)":   "Rebase 至最新提交（先備份）",
			"Update Branch":                      "更新分支",
			"Update %s from the default branch?": "從預設分支更新 %s？",
			"Update":                             "更新",
			"Updated %s from the default branch": "已從預設分支更新 %s",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "先從遠端擷取更新，為目前分支的最新提交建立 backup/ 備份分支，再 rebase 到遠端預設分支。衝突會在衝突解決器中處理。完成後請使用「強制推送（with lease）」。",
		},
		"ja": {
			"This request has conflicts with its target branch.": "このリクエストはターゲットブランチと競合しています。",
			"This request is behind its target branch.":          "このリクエストはターゲットブランチより遅れています。",
			"Update branch": "ブランチを更新",
			"Check the branch out and rebase it onto the target branch": "ブランチをチェックアウトしてターゲットブランチへリベース",
			"Update %s from %s?": "%[2]s から %[1]s を更新しますか？",
			"Updated %s from %s": "%[2]s から %[1]s を更新しました",
			"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "まずブランチをチェックアウトし、リモートからフェッチしてブランチの先端を backup/ ブランチに保存し、リクエストのターゲットブランチへリベースします。未コミットの変更があるとチェックアウトできない場合があります。完了後は「リース付き強制プッシュ」を使ってください。",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "リモートからフェッチし、現在のブランチの先端を backup/ ブランチに保存してから、リクエストのターゲットブランチへリベースします。競合は競合リゾルバで解決します。完了後は「リース付き強制プッシュ」を使ってください。",
			"Rebase onto latest (with backup)":   "最新のコミットにリベース（バックアップ付き）",
			"Update Branch":                      "ブランチを更新",
			"Update %s from the default branch?": "デフォルトブランチから %s を更新しますか？",
			"Update":                             "更新",
			"Updated %s from the default branch": "デフォルトブランチから %s を更新しました",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "リモートからフェッチし、現在のブランチの先端を backup/ ブランチに保存してから、リモートのデフォルトブランチへリベースします。競合は競合リゾルバで解決します。完了後は「リース付き強制プッシュ」を使ってください。",
		},
		"es": {
			"This request has conflicts with its target branch.": "Esta solicitud tiene conflictos con su rama de destino.",
			"This request is behind its target branch.":          "Esta solicitud está por detrás de su rama de destino.",
			"Update branch": "Actualizar rama",
			"Check the branch out and rebase it onto the target branch": "Cambiar a la rama y hacer rebase sobre la rama de destino",
			"Update %s from %s?": "¿Actualizar %[1]s desde %[2]s?",
			"Updated %s from %s": "Se actualizó %[1]s desde %[2]s",
			"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "Primero cambia a la rama, luego hace fetch del remoto, guarda el último commit de la rama en una rama backup/ y la rebasa sobre la rama de destino de la solicitud. Los cambios sin confirmar pueden bloquear el cambio. Después, usa «Forzar push con lease».",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "Hace fetch del remoto, guarda el último commit de la rama en una rama backup/ y luego rebasa sobre la rama de destino de la solicitud. Los conflictos se muestran en el editor de conflictos. Después, usa «Forzar push con lease».",
			"Rebase onto latest (with backup)":   "Hacer rebase sobre el último commit (con copia de seguridad)",
			"Update Branch":                      "Actualizar rama",
			"Update %s from the default branch?": "¿Actualizar %s desde la rama predeterminada?",
			"Update":                             "Actualizar",
			"Updated %s from the default branch": "Se actualizó %s desde la rama predeterminada",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "Hace fetch del remoto, guarda el último commit de la rama en una rama backup/ y luego rebasa sobre la rama predeterminada del remoto. Los conflictos se muestran en el editor de conflictos. Después, usa «Forzar push con lease».",
		},
		"fr": {
			"This request has conflicts with its target branch.": "Cette demande est en conflit avec sa branche cible.",
			"This request is behind its target branch.":          "Cette demande est en retard sur sa branche cible.",
			"Update branch": "Mettre à jour la branche",
			"Check the branch out and rebase it onto the target branch": "Basculer sur la branche et la rebaser sur la branche cible",
			"Update %s from %s?": "Mettre à jour %[1]s depuis %[2]s ?",
			"Updated %s from %s": "%[1]s mise à jour depuis %[2]s",
			"Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease.": "Bascule d'abord sur la branche, puis récupère les mises à jour distantes, sauvegarde le dernier commit de la branche dans une branche backup/ et la rebase sur la branche cible de la demande. Des modifications non validées peuvent bloquer le changement de branche. Utilisez ensuite « Push forcé avec lease ».",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease.":                                        "Récupère les mises à jour distantes, sauvegarde le dernier commit dans une branche backup/, puis rebase sur la branche cible de la demande. Les conflits s’ouvrent dans l’éditeur de conflits. Utilisez ensuite « Push forcé avec lease ».",
			"Rebase onto latest (with backup)":   "Rebaser sur la dernière version (avec sauvegarde)",
			"Update Branch":                      "Mettre à jour la branche",
			"Update %s from the default branch?": "Mettre à jour %s depuis la branche par défaut ?",
			"Update":                             "Mettre à jour",
			"Updated %s from the default branch": "%s mise à jour depuis la branche par défaut",
			"Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.": "Récupère les mises à jour distantes, sauvegarde le dernier commit dans une branche backup/, puis rebase sur la branche par défaut du distant. Les conflits s’ouvrent dans l’éditeur de conflits. Utilisez ensuite « Push forcé avec lease ».",
		},
	}
}

func addUpdateFromBaseWords(all catalogSet) {
	for language, additions := range updateFromBaseTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addUpdateFromBaseWords) }
