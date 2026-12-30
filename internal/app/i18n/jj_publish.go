package i18n

// The jj actions that finish a remote deletion, publish a change without a
// bookmark and make merges, and the mark on a divergent change.
func addJjPublishWords(all catalogSet) {
	for key, values := range map[string][6]string{
		"New merge change": {"新建合并变更", "新增合併變更", "マージの変更を作成", "Nuevo cambio de fusión", "Nouveau changement de fusion", "새 병합 변경"},
		"A new change starts on top of all of them. Conflicts between them are recorded in it.": {
			"在所有所选变更之上新建一个变更，它们之间的冲突会记录在其中。", "在所有所選變更之上新增一個變更，它們之間的衝突會記錄在其中。",
			"選んだすべての変更の上に新しい変更を作ります。互いの競合はその変更に記録されます。",
			"Un cambio nuevo empieza encima de todos ellos. Los conflictos entre ellos quedan registrados en él.",
			"Un nouveau changement commence au-dessus de tous. Les conflits entre eux y sont enregistrés.",
			"선택한 모든 변경 위에 새 변경을 시작합니다. 서로 간의 충돌은 이 변경에 기록됩니다.",
		},
		"Second parent":    {"第二个父变更", "第二個父變更", "2 つ目の親", "Segundo padre", "Second parent", "두 번째 부모"},
		"No second parent": {"无第二个父变更", "無第二個父變更", "2 つ目の親なし", "Sin segundo padre", "Pas de second parent", "두 번째 부모 없음"},
		"Choose one to make the change a merge of both": {
			"选择后，此变更会成为两者的合并", "選擇後，此變更會成為兩者的合併", "選ぶと、この変更は両方のマージになります",
			"Elige uno para que el cambio fusione ambos", "Choisissez-en un pour que le changement fusionne les deux", "선택하면 이 변경이 둘을 합치는 병합이 됩니다",
		},
		"Push this change":          {"推送此变更", "推送此變更", "この変更をプッシュ", "Enviar este cambio", "Pousser ce changement", "이 변경 푸시"},
		"Pushed change %s to %s":    {"已将变更 %s 推送到 %s", "已將變更 %s 推送到 %s", "変更 %s を %s にプッシュしました", "Cambio %s enviado a %s", "Changement %s poussé vers %s", "변경 %s을(를) %s에 푸시했습니다"},
		"Delete on remote":          {"从远程删除", "從遠端刪除", "リモートから削除", "Eliminar en el remoto", "Supprimer sur le dépôt distant", "원격에서 삭제"},
		"Deleted bookmark %s on %s": {"已删除书签 %s（远程 %s）", "已刪除書籤 %s（遠端 %s）", "ブックマーク %s を %s から削除しました", "Marcador %s eliminado en %s", "Signet %s supprimé sur %s", "북마크 %s을(를) %s에서 삭제했습니다"},
		"No other bookmark on this remote holds these commits": {
			"此远程的其他书签都不包含这些提交", "此遠端的其他書籤都不包含這些提交", "このリモートの他のブックマークには、これらのコミットは含まれていません",
			"Ningún otro marcador de este remoto contiene estos commits", "Aucun autre signet de ce dépôt distant ne contient ces commits", "이 원격의 다른 북마크에는 이 커밋이 없습니다",
		},
		"Other bookmarks on this remote still hold every commit": {
			"此远程的其他书签仍包含全部提交", "此遠端的其他書籤仍包含全部提交", "このリモートの他のブックマークにすべてのコミットが残ります",
			"Otros marcadores de este remoto conservan todos los commits", "D’autres signets de ce dépôt distant conservent tous les commits", "이 원격의 다른 북마크에 모든 커밋이 남아 있습니다",
		},
		"Divergent": {"分叉", "分歧", "分岐", "Divergente", "Divergent", "분기됨"},
		"This change has more than one version. Keep one and abandon the others.": {
			"此变更同时存在多个版本。请保留一个，放弃其余版本。", "此變更同時存在多個版本。請保留一個，放棄其餘版本。", "この変更には複数のバージョンがあります。1 つを残し、他は破棄してください。",
			"Este cambio tiene más de una versión. Conserva una y abandona las demás.", "Ce changement a plusieurs versions. Gardez-en une et abandonnez les autres.", "이 변경에는 버전이 여러 개 있습니다. 하나만 남기고 나머지는 버리세요.",
		},
	} {
		for i, lang := range [...]string{"zh-Hans", "zh-Hant", "ja", "es", "fr", "ko"} {
			all[lang][key] = values[i]
		}
	}
}

func init() { register(addJjPublishWords) }
