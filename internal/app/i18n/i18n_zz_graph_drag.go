package i18n

// The words of dragging branches in the Graph.
func addGraphDragWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Drag it onto another branch to merge or rebase": {
			"拖到另一个分支上可以合并或变基",
			"拖到另一個分支上可以合併或變基",
			"別のブランチへドラッグするとマージまたはリベースできます",
			"Arrástrala a otra rama para fusionar o hacer rebase",
			"Glissez-la sur une autre branche pour fusionner ou rebaser",
			"다른 브랜치로 끌어 병합하거나 리베이스하세요",
		},
		"Drop a branch on another branch": {
			"请把一个分支拖到另一个分支上",
			"請把一個分支拖到另一個分支上",
			"ブランチを別のブランチにドロップしてください",
			"Suelta una rama sobre otra",
			"Déposez une branche sur une autre",
			"브랜치를 다른 브랜치 위에 놓으세요",
		},
		"Both rows need a branch label to merge or rebase.": {
			"两行都要带有分支标签，才能合并或变基。",
			"兩列都要帶有分支標籤，才能合併或變基。",
			"マージやリベースには、両方の行にブランチのラベルが必要です。",
			"Las dos filas necesitan la etiqueta de una rama para fusionar o hacer rebase.",
			"Les deux lignes doivent porter une étiquette de branche pour fusionner ou rebaser.",
			"병합하거나 리베이스하려면 두 행 모두 브랜치 라벨이 있어야 합니다.",
		},
		"One of the two has to be a local branch": {
			"其中一个必须是本地分支",
			"其中一個必須是本機分支",
			"どちらかはローカルブランチである必要があります",
			"Una de las dos debe ser una rama local",
			"L’une des deux doit être une branche locale",
			"둘 중 하나는 로컬 브랜치여야 합니다",
		},
		"Drop the remote branch on a local one, or check it out first.": {
			"请把远程分支拖到本地分支上，或先检出它。",
			"請把遠端分支拖到本機分支上，或先簽出它。",
			"リモートブランチをローカルブランチにドロップするか、先にチェックアウトしてください。",
			"Suelta la rama remota sobre una local o cámbiate a ella primero.",
			"Déposez la branche distante sur une branche locale, ou extrayez-la d’abord.",
			"원격 브랜치를 로컬 브랜치 위에 놓거나 먼저 체크아웃하세요.",
		},
		"This checks out %s first, and you stay on it.": {
			"会先切换到 %s，完成后停留在该分支。",
			"會先切換到 %s，完成後停留在該分支。",
			"先に %s をチェックアウトし、そのままそのブランチに留まります。",
			"Primero se cambia a %s y te quedas en ella.",
			"%s est d’abord extraite, et vous y restez.",
			"먼저 %s을(를) 체크아웃하고 그 브랜치에 머뭅니다.",
		},
		"Uncommitted changes are in the way of switching branches. Commit or stash them first.": {
			"未提交的修改妨碍切换分支，请先提交或贮藏。",
			"未提交的修改妨礙切換分支，請先提交或貯藏。",
			"未コミットの変更があるためブランチを切り替えられません。先にコミットかスタッシュしてください。",
			"Hay cambios sin confirmar que impiden cambiar de rama. Confírmalos o guárdalos en un stash primero.",
			"Des modifications non validées empêchent de changer de branche. Validez-les ou remisez-les d’abord.",
			"커밋하지 않은 변경 사항 때문에 브랜치를 전환할 수 없습니다. 먼저 커밋하거나 스태시하세요.",
		},
		"%s is checked out in another worktree": {
			"%s 已在另一个工作树中检出",
			"%s 已在另一個工作樹中簽出",
			"%s は別のワークツリーでチェックアウトされています",
			"%s está activa en otro worktree",
			"%s est extraite dans un autre worktree",
			"%s은(는) 다른 워크트리에 체크아웃되어 있습니다",
		},
		"Open it there to change it: %s": {
			"请到那里修改它：%s",
			"請到那裡修改它：%s",
			"変更するにはそちらで開いてください: %s",
			"Ábrela allí para cambiarla: %s",
			"Ouvrez-la là-bas pour la modifier : %s",
			"변경하려면 그곳에서 여세요: %s",
		},
		"Rebase instead": {
			"改为变基",
			"改為變基",
			"代わりにリベース",
			"Hacer rebase en su lugar",
			"Rebaser à la place",
			"대신 리베이스",
		},
		"Commit or abort the merge or other operation in progress, then try again.": {
			"请先提交或中止正在进行的合并等操作，再试一次。",
			"請先提交或中止進行中的合併等操作，再試一次。",
			"進行中のマージなどの操作をコミットまたは中止してから、もう一度お試しください。",
			"Confirma o cancela la fusión u otra operación en curso y vuelve a intentarlo.",
			"Validez ou abandonnez la fusion ou l’opération en cours, puis réessayez.",
			"진행 중인 병합 등의 작업을 커밋하거나 중단한 뒤 다시 시도하세요.",
		},
	})
}

func init() { register(addGraphDragWords) }
