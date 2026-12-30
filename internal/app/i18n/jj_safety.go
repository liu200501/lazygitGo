package i18n

func addJjSafetyWords(all catalogSet) {
	for key, values := range map[string][5]string{
		"Fetch the GitHub or GitLab project and publish the source bookmark. A different remote target is required.": {
			"请先从 GitHub 或 GitLab 获取更新并发布源书签。需要选择另一个远程目标。",
			"請先從 GitHub 或 GitLab 擷取更新並發布來源書籤。還需要另一個遠端書籤作為目標。",
			"GitHub または GitLab からフェッチし、ソースのブックマークを公開してください。ターゲットには別のリモートブックマークが必要です。",
			"Obtén los cambios de GitHub o GitLab y publica el marcador de origen. Elige otro marcador remoto como destino.",
			"Récupérez les changements de GitHub ou GitLab et publiez le signet source. Choisissez un autre signet distant comme cible.",
		},
		"Review the published bookmarks in your browser before submitting the request.": {
			"在浏览器中核对已发布的书签，然后提交请求。", "在瀏覽器中核對已發布的書籤，然後提交請求。",
			"リクエストを送信する前に、ブラウザーで公開済みのブックマークを確認してください。",
			"Revisa los marcadores publicados en el navegador antes de enviar la solicitud.",
			"Vérifiez les signets publiés dans votre navigateur avant d’envoyer la demande.",
		},
		"Commits added to this bookmark":                        {"此书签将新增的提交", "此書籤將新增的提交", "このブックマークに追加されるコミット", "Commits añadidos a este marcador", "Commits ajoutés à ce signet"},
		"This bookmark will drop commits marked −":              {"此书签将不再包含标有 − 的提交", "此書籤將不再包含標有 − 的提交", "− の付いたコミットはこのブックマークから外れます", "Este marcador dejará de incluir los commits marcados con −", "Ce signet ne contiendra plus les commits marqués d’un −"},
		"No new commits relative to the known remote bookmarks": {"相对已知远程书签没有新增提交", "相對於已知遠端書籤沒有新增提交", "既知のリモートブックマークと比べて新しいコミットはありません", "No hay commits nuevos respecto a los marcadores remotos conocidos", "Aucun nouveau commit par rapport aux signets distants connus"},
		"Only the first %d commits are shown":                   {"仅显示前 %d 个提交", "僅顯示前 %d 個提交", "先頭の %d 件のみ表示しています", "Solo se muestran los primeros %d commits", "Seuls les %d premiers commits sont affichés"},
		"Choose bookmark target":                                {"选择书签目标", "選擇書籤目標", "ブックマークの移動先を選択", "Elegir destino del marcador", "Choisir la cible du signet"},
		"Resolve jj conflicts before viewing line history.":     {"请先解决 jj 冲突，再查看行历史。", "請先解決 jj 衝突，再查看行歷史。", "行履歴を表示する前に jj の競合を解決してください。", "Resuelve los conflictos de jj antes de ver el historial de líneas.", "Résolvez les conflits jj avant de consulter l’historique des lignes."},
		"Push bookmark":             {"推送书签", "推送書籤", "ブックマークをプッシュ", "Enviar marcador", "Pousser le signet"},
		"Previewing bookmark push…": {"正在预览书签推送…", "正在預覽書籤推送…", "ブックマークのプッシュをプレビュー中…", "Previsualizando el envío del marcador…", "Aperçu de l’envoi du signet…"},
		"Pushed bookmark %s to %s":  {"已将书签 %s 推送到 %s", "已將書籤 %s 推送至 %s", "ブックマーク %s を %s にプッシュしました", "Se envió el marcador %s a %s", "Signet %s envoyé vers %s"},
		"jj warning":                {"jj 警告", "jj 警告", "jj の警告", "Advertencia de jj", "Avertissement de jj"},
		"The working copy changed. Review your draft before applying it.": {"工作副本已更改。请核对草稿后再应用。", "工作副本已變更。請核對草稿後再套用。", "作業コピーが変更されました。適用する前に下書きを確認してください。", "La copia de trabajo ha cambiado. Revisa el borrador antes de aplicarlo.", "La copie de travail a changé. Vérifiez le brouillon avant de l’appliquer."},
		"Use draft for current change":                                    {"将草稿用于当前变更", "將草稿用於目前的變更", "現在の変更に下書きを使う", "Usar el borrador para el cambio actual", "Utiliser le brouillon pour la modification actuelle"},
		"Tracked":                                                         {"已跟踪", "已追蹤", "追跡中", "En seguimiento", "Suivi"},
		"Pending deletion":                                                {"待删除", "待刪除", "削除予定", "Pendiente de eliminación", "Suppression en attente"},
		"The jj operation changed. Refresh and try again.":                {"jj 操作已更改，请刷新后重试。", "jj 操作已變更，請重新整理後再試。", "jj の操作が変更されました。更新して再試行してください。", "La operación de jj ha cambiado. Actualiza y vuelve a intentarlo.", "L’opération jj a changé. Actualisez et réessayez."},
		"New change on top":                                               {"在此之上新建变更", "在此之上建立變更", "この上に変更を作成", "Crear cambio encima", "Créer une modification par-dessus"},
		"Edit this change":                                                {"编辑此变更", "編輯此變更", "この変更を編集", "Editar este cambio", "Modifier ce changement"},
		"Edit description":                                                {"编辑描述", "編輯描述", "説明を編集", "Editar descripción", "Modifier la description"},
		"Insert before":                                                   {"在此之前插入变更", "在此之前插入變更", "前に変更を挿入", "Insertar cambio antes", "Insérer une modification avant"},
		"Insert after":                                                    {"在此之后插入变更", "在此之後插入變更", "後に変更を挿入", "Insertar cambio después", "Insérer une modification après"},
		"Commit only this file":                                           {"仅提交此文件", "僅提交此檔案", "このファイルのみコミット", "Confirmar solo este archivo", "Valider uniquement ce fichier"},
		"Bookmark name":                                                   {"书签名称", "書籤名稱", "ブックマーク名", "Nombre del marcador", "Nom du signet"},
		"Create bookmark":                                                 {"创建书签", "建立書籤", "ブックマークを作成", "Crear marcador", "Créer un signet"},
		"Move bookmark here":                                              {"移动书签到此处", "移動書籤至此處", "ここにブックマークを移動", "Mover marcador aquí", "Déplacer un signet ici"},
		"Advance bookmark to @":                                           {"将书签推进到 @", "將書籤推進至 @", "ブックマークを @ に進める", "Avanzar el marcador a @", "Avancer le signet vers @"},
		"Move bookmark to @":                                              {"移动书签到 @", "移動書籤至 @", "ブックマークを @ に移動", "Mover marcador a @", "Déplacer le signet vers @"},
		"Rename bookmark":                                                 {"重命名书签", "重新命名書籤", "ブックマークの名前を変更", "Renombrar marcador", "Renommer le signet"},
		"Forget bookmark":                                                 {"忘记书签", "忘記書籤", "ブックマークを忘れる", "Olvidar marcador", "Oublier le signet"},
		"Delete bookmark":                                                 {"删除书签", "刪除書籤", "ブックマークを削除", "Eliminar marcador", "Supprimer le signet"},
		"Track bookmark":                                                  {"跟踪书签", "追蹤書籤", "ブックマークを追跡", "Seguir marcador", "Suivre le signet"},
		"Untrack bookmark":                                                {"取消跟踪书签", "取消追蹤書籤", "ブックマークの追跡を停止", "Dejar de seguir el marcador", "Ne plus suivre le signet"},
		"Deleting a tracked bookmark also schedules its remote deletion for a future push.": {"删除已跟踪的书签后，后续推送也可能删除远程书签。", "刪除已追蹤的書籤後，後續推送也可能刪除遠端書籤。", "追跡中のブックマークを削除すると、今後のプッシュでリモートからも削除される予定になります。", "Si eliminas un marcador seguido, se programará su eliminación remota en un envío posterior.", "Supprimer un signet suivi programme aussi sa suppression à distance lors d’un prochain envoi."},
		"Forget the local bookmark without scheduling a remote deletion.":                   {"忘记本地书签，保留远程书签。", "忘記本機書籤，保留遠端書籤。", "リモートでの削除を予約せずにローカルのブックマークを忘れます。", "Olvidar el marcador local sin programar su eliminación remota.", "Oublier le signet local sans programmer sa suppression à distance."},
	} {
		for i, lang := range [...]string{"zh-Hans", "zh-Hant", "ja", "es", "fr"} {
			all[lang][key] = values[i]
		}
	}
}

func init() { register(addJjSafetyWords) }
