package i18n

// Strings of the actions taken over from Lazygit: changing a commit's author,
// adding a co-author, committing without hooks, sorting branches, more ways to
// stash, submodule setup and quick fork remotes.
func lazygitParityTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Change author": "更改作者", "Reset author to me": "将作者重置为我", "Add co-author": "添加共同作者",
			"Write it as Name <email@example.com>": "请写成 姓名 <email@example.com> 的形式",
			"Changed the author of %s":             "已更改 %s 的作者", "Added a co-author to %s": "已为 %s 添加共同作者",
			"Make you the author of %s?": "将 %s 的作者改为你？", "Reset the author of %s": "已重置 %s 的作者",
			"The author becomes the name and email in your Git configuration. Rewriting an older commit gives it and every later commit new hashes.": "作者将变为你的 Git 配置中的姓名和邮箱。改写较早的提交会让它及之后的每个提交都有新的哈希。",
			"Reset Author": "重置作者", "Reset author": "重置作者",
			"Change Author": "更改作者", "Author": "作者",
			"Only the author changes; the files and message stay as they are. An older commit and every later one get new hashes.": "只更改作者；文件和提交说明保持不变。较早的提交及其之后的每个提交都会有新的哈希。",
			"Add Co-author": "添加共同作者", "Co-author": "共同作者",
			"Co-author: %s": "共同作者：%s",
			"Adds a Co-authored-by line to the end of the message. An older commit and every later one get new hashes.": "在提交说明末尾添加一行 Co-authored-by。较早的提交及其之后的每个提交都会有新的哈希。",
			"Close the form": "关闭表单",
		},
		"zh-Hant": {
			"Change author": "變更作者", "Reset author to me": "將作者重設為我", "Add co-author": "新增共同作者",
			"Write it as Name <email@example.com>": "請寫成 姓名 <email@example.com> 的形式",
			"Changed the author of %s":             "已變更 %s 的作者", "Added a co-author to %s": "已為 %s 新增共同作者",
			"Make you the author of %s?": "將 %s 的作者改為你？", "Reset the author of %s": "已重設 %s 的作者",
			"The author becomes the name and email in your Git configuration. Rewriting an older commit gives it and every later commit new hashes.": "作者將變為你的 Git 設定中的姓名與電子郵件。改寫較早的提交會讓它與之後的每個提交都有新的雜湊。",
			"Reset Author": "重設作者", "Reset author": "重設作者",
			"Change Author": "變更作者", "Author": "作者",
			"Only the author changes; the files and message stay as they are. An older commit and every later one get new hashes.": "只變更作者；檔案與提交說明維持不變。較早的提交與其之後的每個提交都會有新的雜湊。",
			"Add Co-author": "新增共同作者", "Co-author": "共同作者",
			"Co-author: %s": "共同作者：%s",
			"Adds a Co-authored-by line to the end of the message. An older commit and every later one get new hashes.": "在提交說明末尾新增一行 Co-authored-by。較早的提交與其之後的每個提交都會有新的雜湊。",
			"Close the form": "關閉表單",
		},
		"ja": {
			"Change author": "作者を変更", "Reset author to me": "作者を自分に戻す", "Add co-author": "共作者を追加",
			"Write it as Name <email@example.com>": "「名前 <email@example.com>」の形式で入力してください",
			"Changed the author of %s":             "%s の作者を変更しました", "Added a co-author to %s": "%s に共作者を追加しました",
			"Make you the author of %s?": "%s の作者を自分にしますか？", "Reset the author of %s": "%s の作者を戻しました",
			"The author becomes the name and email in your Git configuration. Rewriting an older commit gives it and every later commit new hashes.": "作者は Git の設定にある名前とメールアドレスになります。古いコミットを書き換えると、そのコミットと以降のすべてのコミットのハッシュが変わります。",
			"Reset Author": "作者を戻す", "Reset author": "作者を戻す",
			"Change Author": "作者を変更", "Author": "作者",
			"Only the author changes; the files and message stay as they are. An older commit and every later one get new hashes.": "変わるのは作者だけで、ファイルとメッセージはそのままです。古いコミットを変更すると、そのコミットと以降のすべてのコミットのハッシュが変わります。",
			"Add Co-author": "共作者を追加", "Co-author": "共作者",
			"Co-author: %s": "共作者：%s",
			"Adds a Co-authored-by line to the end of the message. An older commit and every later one get new hashes.": "メッセージの末尾に Co-authored-by の行を追加します。古いコミットを変更すると、そのコミットと以降のすべてのコミットのハッシュが変わります。",
			"Close the form": "フォームを閉じる",
		},
		"es": {
			"Change author": "Cambiar autor", "Reset author to me": "Asignarme la autoría", "Add co-author": "Añadir coautor",
			"Write it as Name <email@example.com>": "Escríbelo como Nombre <email@example.com>",
			"Changed the author of %s":             "Autor de %s cambiado", "Added a co-author to %s": "Coautor añadido a %s",
			"Make you the author of %s?": "¿Hacerte autor de %s?", "Reset the author of %s": "Autor de %s restablecido",
			"The author becomes the name and email in your Git configuration. Rewriting an older commit gives it and every later commit new hashes.": "El autor pasa a ser el nombre y el correo de tu configuración de Git. Reescribir un commit anterior da hashes nuevos a ese commit y a todos los posteriores.",
			"Reset Author": "Restablecer autor", "Reset author": "Restablecer autor",
			"Change Author": "Cambiar autor", "Author": "Autor",
			"Only the author changes; the files and message stay as they are. An older commit and every later one get new hashes.": "Solo cambia el autor; los archivos y el mensaje se quedan como están. Un commit anterior y todos los posteriores reciben hashes nuevos.",
			"Add Co-author": "Añadir coautor", "Co-author": "Coautor",
			"Co-author: %s": "Coautor: %s",
			"Adds a Co-authored-by line to the end of the message. An older commit and every later one get new hashes.": "Añade una línea Co-authored-by al final del mensaje. Un commit anterior y todos los posteriores reciben hashes nuevos.",
			"Close the form": "Cerrar el formulario",
		},
		"fr": {
			"Change author": "Changer l’auteur", "Reset author to me": "Me définir comme auteur", "Add co-author": "Ajouter un coauteur",
			"Write it as Name <email@example.com>": "Écrivez-le sous la forme Nom <email@example.com>",
			"Changed the author of %s":             "Auteur de %s modifié", "Added a co-author to %s": "Coauteur ajouté à %s",
			"Make you the author of %s?": "Faire de vous l’auteur de %s ?", "Reset the author of %s": "Auteur de %s réinitialisé",
			"The author becomes the name and email in your Git configuration. Rewriting an older commit gives it and every later commit new hashes.": "L’auteur devient le nom et l’e-mail de votre configuration Git. Réécrire un commit plus ancien donne de nouveaux hashes à ce commit et à tous les suivants.",
			"Reset Author": "Réinitialiser l’auteur", "Reset author": "Réinitialiser l’auteur",
			"Change Author": "Changer l’auteur", "Author": "Auteur",
			"Only the author changes; the files and message stay as they are. An older commit and every later one get new hashes.": "Seul l’auteur change ; les fichiers et le message restent tels quels. Un commit plus ancien et tous les suivants reçoivent de nouveaux hashes.",
			"Add Co-author": "Ajouter un coauteur", "Co-author": "Coauteur",
			"Co-author: %s": "Coauteur : %s",
			"Adds a Co-authored-by line to the end of the message. An older commit and every later one get new hashes.": "Ajoute une ligne Co-authored-by à la fin du message. Un commit plus ancien et tous les suivants reçoivent de nouveaux hashes.",
			"Close the form": "Fermer le formulaire",
		},
	}
}

func addLazygitParityWords(all catalogSet) {
	for language, additions := range lazygitParityTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityWords) }

func lazygitParityHookTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Commit without hooks": "提交（跳过钩子）", "Commit the staged changes without running the pre-commit and commit-msg hooks": "提交已暂存的更改，不运行 pre-commit 和 commit-msg 钩子",
			"This skips the pre-commit and commit-msg hooks, so the checks they run will not run for this commit.": "这会跳过 pre-commit 和 commit-msg 钩子，本次提交将不会运行其中的检查。",
		},
		"zh-Hant": {
			"Commit without hooks": "提交（略過鉤子）", "Commit the staged changes without running the pre-commit and commit-msg hooks": "提交已暫存的變更，不執行 pre-commit 與 commit-msg 鉤子",
			"This skips the pre-commit and commit-msg hooks, so the checks they run will not run for this commit.": "這會略過 pre-commit 與 commit-msg 鉤子，它們所做的檢查不會對這次提交執行。",
		},
		"ja": {
			"Commit without hooks": "フックなしでコミット", "Commit the staged changes without running the pre-commit and commit-msg hooks": "pre-commit と commit-msg フックを実行せずに、ステージ済みの変更をコミットします",
			"This skips the pre-commit and commit-msg hooks, so the checks they run will not run for this commit.": "pre-commit と commit-msg フックを省略するため、それらが行うチェックはこのコミットでは実行されません。",
		},
		"es": {
			"Commit without hooks": "Commit sin hooks", "Commit the staged changes without running the pre-commit and commit-msg hooks": "Hace commit de los cambios preparados sin ejecutar los hooks pre-commit y commit-msg",
			"This skips the pre-commit and commit-msg hooks, so the checks they run will not run for this commit.": "Esto omite los hooks pre-commit y commit-msg, así que las comprobaciones que hacen no se ejecutarán en este commit.",
		},
		"fr": {
			"Commit without hooks": "Commit sans hooks", "Commit the staged changes without running the pre-commit and commit-msg hooks": "Créer un commit avec les modifications indexées sans exécuter les hooks pre-commit et commit-msg",
			"This skips the pre-commit and commit-msg hooks, so the checks they run will not run for this commit.": "Cela ignore les hooks pre-commit et commit-msg : les vérifications qu’ils font ne seront pas exécutées pour ce commit.",
		},
	}
}

func addLazygitParityWords2(all catalogSet) {
	for language, additions := range lazygitParityHookTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityWords2) }

func lazygitParitySortTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Sort branches": "排序分支", "Choose the order the branches are listed in": "选择分支的排列顺序",
			"Default order": "默认顺序", "The order Git lists the branches in": "Git 列出分支的顺序",
			"Name (A–Z)": "名称（A–Z）", "Sort the branches by name": "按名称排序分支",
			"Last commit (newest first)": "最近提交（最新在前）", "Sort the branches by when their tip was committed": "按各分支最新提交的时间排序",
		},
		"zh-Hant": {
			"Sort branches": "排序分支", "Choose the order the branches are listed in": "選擇分支的排列順序",
			"Default order": "預設順序", "The order Git lists the branches in": "Git 列出分支的順序",
			"Name (A–Z)": "名稱（A–Z）", "Sort the branches by name": "依名稱排序分支",
			"Last commit (newest first)": "最近提交（最新在前）", "Sort the branches by when their tip was committed": "依各分支最新提交的時間排序",
		},
		"ja": {
			"Sort branches": "ブランチを並べ替え", "Choose the order the branches are listed in": "ブランチの並び順を選びます",
			"Default order": "既定の順序", "The order Git lists the branches in": "Git がブランチを列挙する順序",
			"Name (A–Z)": "名前（A–Z）", "Sort the branches by name": "ブランチを名前で並べ替えます",
			"Last commit (newest first)": "最終コミット（新しい順）", "Sort the branches by when their tip was committed": "先頭コミットの日時でブランチを並べ替えます",
		},
		"es": {
			"Sort branches": "Ordenar ramas", "Choose the order the branches are listed in": "Elige el orden en que se listan las ramas",
			"Default order": "Orden predeterminado", "The order Git lists the branches in": "El orden en que Git lista las ramas",
			"Name (A–Z)": "Nombre (A–Z)", "Sort the branches by name": "Ordena las ramas por nombre",
			"Last commit (newest first)": "Último commit (más reciente primero)", "Sort the branches by when their tip was committed": "Ordena las ramas por la fecha de su último commit",
		},
		"fr": {
			"Sort branches": "Trier les branches", "Choose the order the branches are listed in": "Choisissez l’ordre d’affichage des branches",
			"Default order": "Ordre par défaut", "The order Git lists the branches in": "L’ordre dans lequel Git liste les branches",
			"Name (A–Z)": "Nom (A–Z)", "Sort the branches by name": "Trie les branches par nom",
			"Last commit (newest first)": "Dernier commit (plus récent d’abord)", "Sort the branches by when their tip was committed": "Trie les branches selon la date de leur dernier commit",
		},
	}
}

func addLazygitParityWords3(all catalogSet) {
	for language, additions := range lazygitParitySortTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityWords3) }

func lazygitParityStashTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Stash unstaged changes": "储藏未暂存的更改", "Stash the unstaged changes of tracked files, leaving the staged ones in the index": "仅储藏已跟踪文件中未暂存的更改，已暂存的更改仍保留在暂存区",
			"Stash and keep staged changes": "储藏并保留已暂存的更改", "Stash the changes but leave the staged ones in the index and the working tree": "储藏更改，同时在暂存区和工作区保留已暂存的更改",
			"Stashed unstaged changes": "已储藏未暂存的更改", "Stashed, keeping staged changes": "已储藏，并保留已暂存的更改",
			"Only the unstaged changes are saved and removed. The staged changes stay in the index.":                "只保存并移除未暂存的更改，已暂存的更改保留在暂存区中。",
			"The changes are saved to a stash, but the staged changes also stay in the index and the working tree.": "所有更改都会储藏，已暂存的更改还会保留在暂存区和工作区中。",
			"Nothing is staged, so every change is unstaged: stash all changes instead":                             "暂存区为空，请改为储藏全部更改",
			"No unstaged changes to stash": "没有可储藏的未暂存更改", "No staged changes to keep": "没有可保留的已暂存更改",
		},
		"zh-Hant": {
			"Stash unstaged changes": "儲藏未暫存的變更", "Stash the unstaged changes of tracked files, leaving the staged ones in the index": "僅儲藏已追蹤檔案中未暫存的變更，已暫存的變更仍保留在暫存區",
			"Stash and keep staged changes": "儲藏並保留已暫存的變更", "Stash the changes but leave the staged ones in the index and the working tree": "儲藏變更，同時在暫存區和工作區保留已暫存的變更",
			"Stashed unstaged changes": "已儲藏未暫存的變更", "Stashed, keeping staged changes": "已儲藏，並保留已暫存的變更",
			"Only the unstaged changes are saved and removed. The staged changes stay in the index.":                "只儲存並移除未暫存的變更，已暫存的變更保留在暫存區中。",
			"The changes are saved to a stash, but the staged changes also stay in the index and the working tree.": "所有變更都會儲藏，已暫存的變更也會保留在暫存區和工作區中。",
			"Nothing is staged, so every change is unstaged: stash all changes instead":                             "暫存區為空，請改為儲藏全部變更",
			"No unstaged changes to stash": "沒有可儲藏的未暫存變更", "No staged changes to keep": "沒有可保留的已暫存變更",
		},
		"ja": {
			"Stash unstaged changes": "未ステージの変更をスタッシュ", "Stash the unstaged changes of tracked files, leaving the staged ones in the index": "追跡ファイルの未ステージの変更のみをスタッシュし、ステージ済みの変更はインデックスに残します",
			"Stash and keep staged changes": "ステージ済みの変更を残してスタッシュ", "Stash the changes but leave the staged ones in the index and the working tree": "変更をスタッシュし、ステージ済みの変更はインデックスと作業ツリーに残します",
			"Stashed unstaged changes": "未ステージの変更をスタッシュしました", "Stashed, keeping staged changes": "ステージ済みの変更を残してスタッシュしました",
			"Only the unstaged changes are saved and removed. The staged changes stay in the index.":                "未ステージの変更だけが保存・削除され、ステージ済みの変更はインデックスに残ります。",
			"The changes are saved to a stash, but the staged changes also stay in the index and the working tree.": "変更をスタッシュに保存し、ステージ済みの変更はインデックスと作業ツリーにも残します。",
			"Nothing is staged, so every change is unstaged: stash all changes instead":                             "ステージ済みの変更はありません。代わりにすべての変更をスタッシュしてください",
			"No unstaged changes to stash": "スタッシュできる未ステージの変更がありません", "No staged changes to keep": "残せるステージ済みの変更がありません",
		},
		"es": {
			"Stash unstaged changes": "Guardar en stash los cambios sin preparar", "Stash the unstaged changes of tracked files, leaving the staged ones in the index": "Guarda en stash solo los cambios sin preparar de los archivos con seguimiento y deja los preparados en el índice",
			"Stash and keep staged changes": "Stash conservando los cambios preparados", "Stash the changes but leave the staged ones in the index and the working tree": "Guarda los cambios en stash pero deja los preparados en el índice y en el árbol de trabajo",
			"Stashed unstaged changes": "Cambios sin preparar guardados en stash", "Stashed, keeping staged changes": "Guardado en stash, conservando los cambios preparados",
			"Only the unstaged changes are saved and removed. The staged changes stay in the index.":                "Solo se guardan y se quitan los cambios sin preparar. Los preparados siguen en el índice.",
			"The changes are saved to a stash, but the staged changes also stay in the index and the working tree.": "Los cambios se guardan en un stash, pero los preparados también siguen en el índice y en el árbol de trabajo.",
			"Nothing is staged, so every change is unstaged: stash all changes instead":                             "No hay cambios preparados. Guarda todos los cambios en un stash.",
			"No unstaged changes to stash": "No hay cambios sin preparar que guardar en un stash", "No staged changes to keep": "No hay cambios preparados que conservar",
		},
		"fr": {
			"Stash unstaged changes": "Mettre de côté les changements non indexés", "Stash the unstaged changes of tracked files, leaving the staged ones in the index": "Met de côté uniquement les changements non indexés des fichiers suivis et laisse les changements indexés dans l’index",
			"Stash and keep staged changes": "Créer un stash en conservant les modifications indexées", "Stash the changes but leave the staged ones in the index and the working tree": "Met les changements de côté mais laisse les changements indexés dans l’index et l’arbre de travail",
			"Stashed unstaged changes": "Changements non indexés mis de côté", "Stashed, keeping staged changes": "Mis de côté, changements indexés conservés",
			"Only the unstaged changes are saved and removed. The staged changes stay in the index.":                "Seuls les changements non indexés sont enregistrés puis retirés. Les changements indexés restent dans l’index.",
			"The changes are saved to a stash, but the staged changes also stay in the index and the working tree.": "Les changements sont enregistrés dans un stash, mais les changements indexés restent aussi dans l’index et l’arbre de travail.",
			"Nothing is staged, so every change is unstaged: stash all changes instead":                             "Aucune modification n’est indexée. Placez plutôt toutes les modifications dans un stash.",
			"No unstaged changes to stash": "Aucune modification non indexée à placer dans un stash", "No staged changes to keep": "Aucun changement indexé à conserver",
		},
	}
}

func addLazygitParityWords4(all catalogSet) {
	for language, additions := range lazygitParityStashTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityWords4) }
