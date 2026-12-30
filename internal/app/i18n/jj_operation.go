package i18n

// The jj operation log: the kinds of operation and what one changed.
func addJjOperationWords(all catalogSet) {
	for key, values := range map[string][6]string{
		"New change":                            {"新建变更", "新建變更", "新しい変更", "Cambio nuevo", "Nouveau changement", "새 변경"},
		"Rewrite":                               {"改写", "改寫", "書き換え", "Reescritura", "Réécriture", "다시 쓰기"},
		"Abandon":                               {"放弃", "放棄", "破棄", "Abandono", "Abandon", "버리기"},
		"Start of the operation log":            {"操作日志的起点", "操作記錄的起點", "操作ログの始まり", "Inicio del registro de operaciones", "Début du journal des opérations", "작업 로그의 시작"},
		"Edits in the working copy":             {"工作副本中的修改", "工作副本中的修改", "作業コピーの編集", "Ediciones en la copia de trabajo", "Modifications dans la copie de travail", "작업 사본의 편집"},
		"Check out %s":                          {"检出 %s", "簽出 %s", "%s をチェックアウト", "Cambiar a %s", "Basculer sur %s", "%s 체크아웃"},
		"Updated":                               {"已更新", "已更新", "更新", "Actualizado", "Mis à jour", "업데이트됨"},
		"Added":                                 {"新增", "新增", "追加", "Añadido", "Ajouté", "추가됨"},
		"No longer tracked":                     {"不再跟踪", "不再追蹤", "追跡を終了", "Ya no se sigue", "N'est plus suivi", "추적 중단"},
		"Now tracked":                           {"已开始跟踪", "已開始追蹤", "追跡を開始", "Ahora se sigue", "Désormais suivi", "추적 시작"},
		"No commits, bookmarks or tags changed": {"没有提交、书签或标签发生变化", "沒有提交、書籤或標籤發生變化", "コミット、ブックマーク、タグの変更はありません", "No cambió ningún commit, marcador ni etiqueta", "Aucun commit, signet ou étiquette n'a changé", "변경된 커밋, 북마크, 태그가 없습니다"},
		"What the operation changed":            {"此操作更改的内容", "此操作變更的內容", "操作で変わったもの", "Lo que cambió la operación", "Ce que l'opération a changé", "작업이 변경한 내용"},
		"Took %s":                               {"耗时 %s", "耗時 %s", "所要時間 %s", "Tardó %s", "Durée : %s", "소요 시간 %s"},
		"Workspace %s":                          {"工作区 %s", "工作區 %s", "ワークスペース %s", "Espacio de trabajo %s", "Espace de travail %s", "작업 공간 %s"},
		"jj left out %s added commits":          {"jj 省略了 %s 个新增提交", "jj 省略了 %s 個新增提交", "jj は追加されたコミット %s 件を省略", "jj omitió %s commits añadidos", "jj a omis %s commits ajoutés", "jj가 추가된 커밋 %s개를 생략함"},
		"jj left out %s hidden commits":         {"jj 省略了 %s 个隐藏提交", "jj 省略了 %s 個隱藏提交", "jj は非表示のコミット %s 件を省略", "jj omitió %s commits ocultados", "jj a omis %s commits masqués", "jj가 숨긴 커밋 %s개를 생략함"},
		"jj lists the newest commits and counts the rest": {"jj 只列出最新的提交，其余只计数", "jj 只列出最新的提交，其餘只計數", "jj は新しいコミットだけを一覧にし、残りは数だけ示します", "jj enumera los commits más nuevos y cuenta el resto", "jj liste les commits les plus récents et compte les autres", "jj는 최신 커밋만 나열하고 나머지는 개수만 셉니다"},
		"The same on this remote":                         {"此远程上也一样", "此遠端上也一樣", "このリモートでも同じ", "Igual en este remoto", "Idem sur ce dépôt distant", "이 원격에서도 동일"},
		"Nothing to redo":                                 {"没有可重做的操作", "沒有可重做的操作", "やり直す操作はありません", "Nada que rehacer", "Rien à rétablir", "다시 실행할 작업 없음"},
		"The repository is at this operation":             {"仓库当前处于此操作", "儲存庫目前處於此操作", "リポジトリはこの操作の時点です", "El repositorio está en esta operación", "Le dépôt en est à cette opération", "저장소가 이 작업 시점에 있습니다"},
	} {
		for i, lang := range [...]string{"zh-Hans", "zh-Hant", "ja", "es", "fr", "ko"} {
			all[lang][key] = values[i]
		}
	}
}

func init() { register(addJjOperationWords) }
