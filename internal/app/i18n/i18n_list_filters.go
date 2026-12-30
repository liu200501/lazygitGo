package i18n

// The filter dialogs of the tag, stash, worktree and submodule lists.
var listFilterTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Filter tags", "筛选标签", "篩選標籤", "タグを絞り込む", "Filtrar etiquetas", "Filtrer les tags"},
	{"Narrow the tags by name, annotation and kind.", "按名称、注释和类型筛选标签。", "依名稱、註解與類型篩選標籤。", "名前・注釈・種類でタグを絞り込みます。", "Acota las etiquetas por nombre, anotación y tipo.", "Restreignez les tags par nom, annotation et type."},
	{"Filter tags by name, annotation and kind", "按名称、说明和类型筛选标签", "依名稱、說明與類型篩選標籤", "名前・注釈・種類でタグを絞り込む", "Filtrar etiquetas por nombre, anotación y tipo", "Filtrer les tags par nom, annotation et type"},
	{"Tag name", "标签名称", "標籤名稱", "タグ名", "Nombre de la etiqueta", "Nom du tag"},
	{"Any part of a name", "名称的任意部分", "名稱的任意部分", "名前の一部", "Cualquier parte del nombre", "Toute partie du nom"},
	{"Annotation", "标签说明", "標籤說明", "注釈", "Anotación", "Annotation"},
	{"Words in the tag's message", "标签说明中的文字", "標籤說明中的文字", "タグのメッセージ内の語句", "Palabras del mensaje de la etiqueta", "Mots du message du tag"},
	{"Kind", "类型", "類型", "種類", "Tipo", "Type"},
	{"Annotated", "附注标签", "附註標籤", "注釈付き", "Anotada", "Annoté"},
	{"Lightweight", "轻量标签", "輕量標籤", "軽量", "Ligera", "Léger"},
	{"Filter saved work", "筛选已保存的工作", "篩選已儲存的工作", "保存した作業を絞り込む", "Filtrar el trabajo guardado", "Filtrer le travail sauvegardé"},
	{"Narrow the stashes by message, branch, author and time.", "按说明、分支、作者和时间筛选储藏记录。", "依說明、分支、作者與時間篩選儲藏記錄。", "メッセージ・ブランチ・作者・時間でスタッシュを絞り込みます。", "Acota los stashes por mensaje, rama, autor y fecha.", "Restreignez les stashes par message, branche, auteur et date."},
	{"Filter saved work by message, branch, author and time", "按说明、分支、作者和时间筛选已保存的工作", "依說明、分支、作者與時間篩選已儲存的工作", "メッセージ・ブランチ・作者・時間で保存した作業を絞り込む", "Filtrar el trabajo guardado por mensaje, rama, autor y fecha", "Filtrer le travail sauvegardé par message, branche, auteur et date"},
	{"Message", "说明", "說明", "メッセージ", "Mensaje", "Message"},
	{"Words in the stash's name", "储藏名称中的文字", "儲藏名稱中的文字", "スタッシュ名内の語句", "Palabras del nombre del stash", "Mots du nom du stash"},
	{"Branch it was saved on", "保存时所在的分支", "儲存時所在的分支", "保存時のブランチ", "Rama en la que se guardó", "Branche sur laquelle il a été sauvegardé"},
	{"Name or email", "姓名或邮箱", "姓名或電子郵件", "名前またはメール", "Nombre o correo", "Nom ou e-mail"},
	{"Saved", "保存时间", "儲存時間", "保存日時", "Guardado", "Sauvegardé"},
	{"Filter worktrees", "筛选工作树", "篩選工作樹", "ワークツリーを絞り込む", "Filtrar worktrees", "Filtrer les worktrees"},
	{"Narrow the worktrees by name, branch, state and last commit.", "按名称、分支、状态和最近一次提交筛选工作树。", "依名稱、分支、狀態與最近一次提交篩選工作樹。", "名前・ブランチ・状態・最終コミットでワークツリーを絞り込みます。", "Acota los worktrees por nombre, rama, estado y último commit.", "Restreignez les worktrees par nom, branche, état et dernier commit."},
	{"Filter worktrees by name, branch, state and last commit", "按名称、分支、状态和最后提交筛选工作树", "依名稱、分支、狀態與最後提交篩選工作樹", "名前・ブランチ・状態・最終コミットでワークツリーを絞り込む", "Filtrar worktrees por nombre, rama, estado y último commit", "Filtrer les worktrees par nom, branche, état et dernier commit"},
	{"Name or path", "名称或路径", "名稱或路徑", "名前またはパス", "Nombre o ruta", "Nom ou chemin"},
	{"Any part of a name or path", "名称或路径的任意部分", "名稱或路徑的任意部分", "名前またはパスの一部", "Cualquier parte del nombre o la ruta", "Toute partie du nom ou du chemin"},
	{"Branch or commit", "分支或提交", "分支或提交", "ブランチまたはコミット", "Rama o commit", "Branche ou commit"},
	{"Branch name or hash", "分支名或哈希", "分支名稱或雜湊", "ブランチ名またはハッシュ", "Nombre de rama o hash", "Nom de branche ou hash"},
	{"State", "状态", "狀態", "状態", "Estado", "État"},
	{"Current", "当前", "目前", "現在", "Actual", "Actuel"},
	{"Main", "主工作树", "主工作樹", "メイン", "Principal", "Principal"},
	{"Locked", "已锁定", "已鎖定", "ロック中", "Bloqueado", "Verrouillé"},
	{"Missing", "缺失", "遺失", "見つからない", "Ausente", "Manquant"},
	{"Stale", "已过期", "已過期", "古い", "Obsoleto", "Obsolète"},
	{"Has changes", "有改动", "有變更", "変更あり", "Con cambios", "Avec modifications"},
	{"Ahead", "领先", "領先", "先行", "Adelantado", "En avance"},
	{"Behind", "落后", "落後", "遅れ", "Atrasado", "En retard"},
	{"Last commit", "最后提交", "最後提交", "最終コミット", "Último commit", "Dernier commit"},
	{"Filter submodules", "筛选子模块", "篩選子模組", "サブモジュールを絞り込む", "Filtrar submódulos", "Filtrer les sous-modules"},
	{"Narrow the submodules by name, path, URL and server.", "按名称、路径、URL 和服务器筛选子模块。", "依名稱、路徑、URL 與伺服器篩選子模組。", "名前・パス・URL・サーバーでサブモジュールを絞り込みます。", "Acota los submódulos por nombre, ruta, URL y servidor.", "Restreignez les sous-modules par nom, chemin, URL et serveur."},
	{"Filter submodules by name, path, URL and server", "按名称、路径、URL 和服务器筛选子模块", "依名稱、路徑、URL 與伺服器篩選子模組", "名前・パス・URL・サーバーでサブモジュールを絞り込む", "Filtrar submódulos por nombre, ruta, URL y servidor", "Filtrer les sous-modules par nom, chemin, URL et serveur"},
	{"Any part of the URL", "URL 的任意部分", "URL 的任意部分", "URL の一部", "Cualquier parte de la URL", "Toute partie de l’URL"},
	{"Server", "服务器", "伺服器", "サーバー", "Servidor", "Serveur"},
	{"Local path", "本地路径", "本機路徑", "ローカルパス", "Ruta local", "Chemin local"},
	{"Any", "任意", "任何", "すべて", "Cualquiera", "Tous"},
	{"%d of %d match", "%[2]d 项中有 %[1]d 项匹配", "%[2]d 項中有 %[1]d 項符合", "%[2]d 件中 %[1]d 件が一致", "%[1]d de %[2]d coinciden", "%[1]d sur %[2]d correspondent"},
}

func addListFiltersWords(all catalogSet) {
	for _, entry := range listFilterTranslations {
		for lang, text := range map[string]string{
			"zh-Hans": entry.ZhHans, "zh-Hant": entry.ZhHant, "ja": entry.Japanese,
			"es": entry.Spanish, "fr": entry.French,
		} {
			// Words the catalogs already translate keep their earlier wording.
			if _, exists := all[lang][entry.English]; !exists {
				all[lang][entry.English] = text
			}
		}
	}
}

func init() { register(addListFiltersWords) }
