package i18n

// The words of squash-merged branches.
func addSquashMergedWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Squash merged": {
			"已压缩合并",
			"已壓縮合併",
			"スカッシュマージ済み",
			"Fusionada con squash",
			"Fusionnée par squash",
			"스쿼시 병합됨",
		},
		"%s already has this branch's changes. It can be deleted.": {
			"%s 已包含这个分支的全部修改，可以删除。",
			"%s 已包含這個分支的全部修改，可以刪除。",
			"%s にこのブランチの変更がすべて入っています。削除できます。",
			"%s ya tiene los cambios de esta rama. Se puede eliminar.",
			"%s contient déjà les modifications de cette branche. Elle peut être supprimée.",
			"%s에 이 브랜치의 변경 사항이 이미 있습니다. 삭제해도 됩니다.",
		},
		"Delete squash-merged branches": {
			"删除已压缩合并的分支",
			"刪除已壓縮合併的分支",
			"スカッシュマージ済みブランチを削除",
			"Eliminar ramas fusionadas con squash",
			"Supprimer les branches fusionnées par squash",
			"스쿼시 병합된 브랜치 삭제",
		},
		"Delete the branches whose changes the default branch already has": {
			"删除那些修改已进入默认分支的分支",
			"刪除那些修改已進入預設分支的分支",
			"変更がデフォルトブランチに入っているブランチを削除します",
			"Elimina las ramas cuyos cambios ya están en la rama predeterminada",
			"Supprime les branches dont les modifications sont déjà dans la branche par défaut",
			"변경 사항이 이미 기본 브랜치에 있는 브랜치를 삭제합니다",
		},
		"Delete Squash-Merged Branches": {
			"删除已压缩合并的分支",
			"刪除已壓縮合併的分支",
			"スカッシュマージ済みブランチを削除",
			"Eliminar ramas fusionadas con squash",
			"Supprimer les branches fusionnées par squash",
			"스쿼시 병합된 브랜치 삭제",
		},
		"Delete %d squash-merged branches?": {
			"删除 %d 个已压缩合并的分支？",
			"刪除 %d 個已壓縮合併的分支？",
			"スカッシュマージ済みのブランチ %d 件を削除しますか？",
			"¿Eliminar %d ramas fusionadas con squash?",
			"Supprimer %d branches fusionnées par squash ?",
			"스쿼시 병합된 브랜치 %d개를 삭제할까요?",
		},
		"Their changes are already in %s. Deletions can be undone from the Safety Journal.": {
			"它们的修改都已在 %s 里。删除后可以从安全日志恢复。",
			"它們的修改都已在 %s 裡。刪除後可以從安全日誌復原。",
			"変更はすべて %s に入っています。削除は安全ジャーナルから元に戻せます。",
			"Sus cambios ya están en %s. Las eliminaciones se pueden deshacer desde el diario de seguridad.",
			"Leurs modifications sont déjà dans %s. Les suppressions peuvent être annulées depuis le journal de sécurité.",
			"변경 사항이 이미 %s에 있습니다. 삭제는 안전 저널에서 되돌릴 수 있습니다.",
		},
		"Deleted the squash-merged branches": {
			"已删除压缩合并过的分支",
			"已刪除壓縮合併過的分支",
			"スカッシュマージ済みブランチを削除しました",
			"Se eliminaron las ramas fusionadas con squash",
			"Branches fusionnées par squash supprimées",
			"스쿼시 병합된 브랜치를 삭제했습니다",
		},
	})
}

func init() { register(addSquashMergedWords) }
