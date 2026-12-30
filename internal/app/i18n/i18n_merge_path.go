package i18n

// Choosing how to merge a branch, and filtering commits by path.
var mergePathTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Merge method", "合并方式", "合併方式", "マージ方式", "Método de fusión", "Méthode de fusion"},
	{"Default", "默认", "預設", "デフォルト", "Predeterminado", "Par défaut"},
	{"Fast-forward only", "仅快进", "僅快轉", "早送りのみ", "Solo avance rápido", "Avance rapide seul"},
	{"Merge commit", "合并提交", "合併提交", "マージコミット", "Commit de fusión", "Commit de fusion"},
	{"Squash", "压缩合并", "壓縮合併", "スカッシュ", "Squash", "Squash"},
	{"Squashed %s into %s; commit the staged changes to finish", "已将 %s 压缩合并到 %s；提交暂存的改动即可完成", "已將 %s 壓縮合併到 %s；提交暫存的變更即可完成", "%s を %s にスカッシュしました。ステージした変更をコミットすると完了します", "Se combinó %[1]s en %[2]s; confirma los cambios preparados para terminar", "%s squashé dans %s ; validez les changements indexés pour terminer"},
	{"Path", "路径", "路徑", "パス", "Ruta", "Chemin"},
	{"Filter by path", "按路径筛选", "依路徑篩選", "パスで絞り込み", "Filtrar por ruta", "Filtrer par chemin"},
	{"File or folder, for example src/app or *.go", "文件或文件夹，例如 src/app 或 *.go", "檔案或資料夾，例如 src/app 或 *.go", "ファイルまたはフォルダー（例: src/app、*.go）", "Archivo o carpeta, por ejemplo src/app o *.go", "Fichier ou dossier, par exemple src/app ou *.go"},
	{"Narrow the History list by message, hash, author, path and branch.", "按提交信息、哈希、作者、路径和分支筛选历史列表。", "依訊息、雜湊、作者、路徑和分支篩選歷史清單。", "メッセージ、ハッシュ、作成者、パス、ブランチで履歴を絞り込みます。", "Filtra el historial por mensaje, hash, autor, ruta y rama.", "Filtrez l’historique par message, hash, auteur, chemin et branche."},
	{"Narrow this branch's commits by message, hash, author and path.", "按提交信息、哈希、作者和路径筛选此分支的提交。", "依訊息、雜湊、作者和路徑篩選此分支的提交。", "メッセージ、ハッシュ、作成者、パスでこのブランチのコミットを絞り込みます。", "Filtra los commits de esta rama por mensaje, hash, autor y ruta.", "Filtrez les commits de cette branche par message, hash, auteur et chemin."},
	{"Narrow the graph by message, hash, author, path and branch.", "按提交信息、哈希、作者、路径和分支筛选提交图。", "依訊息、雜湊、作者、路徑和分支篩選提交圖。", "メッセージ、ハッシュ、作成者、パス、ブランチでグラフを絞り込みます。", "Filtra el grafo por mensaje, hash, autor, ruta y rama.", "Filtrez le graphe par message, hash, auteur, chemin et branche."},
	{"Fast-forward if possible, otherwise a merge commit", "能快进就快进，否则创建合并提交", "能快轉就快轉，否則建立合併提交", "可能なら早送り、できなければマージコミット", "Avance rápido si es posible; si no, commit de fusión", "Avance rapide si possible, sinon commit de fusion"},
	{"No merge commit; refused if the branches have diverged", "不产生合并提交；分支分叉时会拒绝", "不產生合併提交；分支分岔時會拒絕", "マージコミットなし。分岐している場合は拒否", "Sin commit de fusión; se rechaza si las ramas han divergido", "Sans commit de fusion ; refusé si les branches ont divergé"},
	{"Always record a merge commit", "始终创建合并提交", "一律建立合併提交", "常にマージコミットを記録", "Crear siempre un commit de fusión", "Toujours créer un commit de fusion"},
	{"Stage the changes to commit as one; nothing else may be staged", "暂存这些更改，以便合为一个提交。暂存区中不能有其他更改", "暫存這些變更，以便合為一個提交。暫存區中不能有其他變更", "変更をまとめてコミットできるようにステージします。他にステージ済みの変更がないことが条件です", "Preparar los cambios para un único commit. No puede haber otros cambios preparados", "Indexer les modifications pour créer un seul commit. Aucune autre modification ne doit être indexée"},
}

func addMergePathWords(all catalogSet) {
	for _, entry := range mergePathTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addMergePathWords) }
