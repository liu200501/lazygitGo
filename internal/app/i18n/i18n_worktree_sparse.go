package i18n

// The dialog that changes a worktree's sparse checkout folders.
func worktreeSparseTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Edit sparse checkout folders…": "编辑稀疏检出文件夹…",
			"Sparse Checkout Folders":       "稀疏检出文件夹",
			"Choose which folders this worktree has on disk. Your commits and history are not changed.": "选择此工作树在磁盘上保留哪些文件夹。提交和历史不会改变。",
			"Reading the folders…": "正在读取文件夹…",
			"This worktree has every file. List folders to keep only those.":                                                        "此工作树包含全部文件。列出文件夹则只保留这些。",
			"One folder per line. Remove every line to get all files back. Commit or stash changes in a folder before removing it.": "每行一个文件夹。删除所有行即可恢复全部文件。移除文件夹前请先提交或储藏其中的更改。",
			"Sparse checkout folders":   "稀疏检出文件夹",
			"Updated the folders of %s": "已更新 %s 的文件夹",
		},
		"zh-Hant": {
			"Edit sparse checkout folders…": "編輯稀疏簽出資料夾…",
			"Sparse Checkout Folders":       "稀疏簽出資料夾",
			"Choose which folders this worktree has on disk. Your commits and history are not changed.": "選擇此工作樹在磁碟上保留哪些資料夾。提交和歷史不會改變。",
			"Reading the folders…": "正在讀取資料夾…",
			"This worktree has every file. List folders to keep only those.":                                                        "此工作樹包含全部檔案。列出資料夾則只保留這些。",
			"One folder per line. Remove every line to get all files back. Commit or stash changes in a folder before removing it.": "每行一個資料夾。刪除所有行即可恢復全部檔案。移除資料夾前請先提交或儲藏其中的變更。",
			"Sparse checkout folders":   "稀疏簽出資料夾",
			"Updated the folders of %s": "已更新 %s 的資料夾",
		},
		"ja": {
			"Edit sparse checkout folders…": "スパースチェックアウトのフォルダーを編集…",
			"Sparse Checkout Folders":       "スパースチェックアウトのフォルダー",
			"Choose which folders this worktree has on disk. Your commits and history are not changed.": "このワークツリーでディスクに置くフォルダーを選びます。コミットと履歴は変わりません。",
			"Reading the folders…": "フォルダーを読み込み中…",
			"This worktree has every file. List folders to keep only those.":                                                        "このワークツリーには全ファイルがあります。フォルダーを列挙するとそれだけを残します。",
			"One folder per line. Remove every line to get all files back. Commit or stash changes in a folder before removing it.": "1 行に 1 フォルダー。すべての行を消すと全ファイルが戻ります。フォルダーを外す前に変更をコミットかスタッシュしてください。",
			"Sparse checkout folders":   "スパースチェックアウトのフォルダー",
			"Updated the folders of %s": "%s のフォルダーを更新しました",
		},
		"ko": {
			"Edit sparse checkout folders…": "스파스 체크아웃 폴더 편집…",
			"Sparse Checkout Folders":       "스파스 체크아웃 폴더",
			"Choose which folders this worktree has on disk. Your commits and history are not changed.": "이 워크트리의 디스크에 둘 폴더를 선택합니다. 커밋과 기록은 바뀌지 않습니다.",
			"Reading the folders…": "폴더를 읽는 중…",
			"This worktree has every file. List folders to keep only those.":                                                        "이 워크트리에는 모든 파일이 있습니다. 폴더를 적으면 그것만 남깁니다.",
			"One folder per line. Remove every line to get all files back. Commit or stash changes in a folder before removing it.": "한 줄에 폴더 하나. 모든 줄을 지우면 전체 파일이 돌아옵니다. 폴더를 빼기 전에 변경 사항을 커밋하거나 스태시하세요.",
			"Sparse checkout folders":   "스파스 체크아웃 폴더",
			"Updated the folders of %s": "%s의 폴더를 업데이트했습니다",
		},
		"es": {
			"Edit sparse checkout folders…": "Editar carpetas del sparse checkout…",
			"Sparse Checkout Folders":       "Carpetas del sparse checkout",
			"Choose which folders this worktree has on disk. Your commits and history are not changed.": "Elige qué carpetas tiene este worktree en disco. Los commits y el historial no cambian.",
			"Reading the folders…": "Leyendo las carpetas…",
			"This worktree has every file. List folders to keep only those.":                                                        "Este worktree tiene todos los archivos. Indica carpetas para conservar solo esas.",
			"One folder per line. Remove every line to get all files back. Commit or stash changes in a folder before removing it.": "Una carpeta por línea. Borra todas las líneas para recuperar todos los archivos. Haz commit o stash de los cambios de una carpeta antes de quitarla.",
			"Sparse checkout folders":   "Carpetas del sparse checkout",
			"Updated the folders of %s": "Carpetas de %s actualizadas",
		},
		"fr": {
			"Edit sparse checkout folders…": "Modifier les dossiers du sparse checkout…",
			"Sparse Checkout Folders":       "Dossiers du sparse checkout",
			"Choose which folders this worktree has on disk. Your commits and history are not changed.": "Choisissez les dossiers présents sur le disque pour ce worktree. Les commits et l’historique ne changent pas.",
			"Reading the folders…": "Lecture des dossiers…",
			"This worktree has every file. List folders to keep only those.":                                                        "Ce worktree contient tous les fichiers. Indiquez des dossiers pour ne garder que ceux-là.",
			"One folder per line. Remove every line to get all files back. Commit or stash changes in a folder before removing it.": "Un dossier par ligne. Supprimez toutes les lignes pour retrouver tous les fichiers. Validez ou remisez les changements d’un dossier avant de le retirer.",
			"Sparse checkout folders":   "Dossiers du sparse checkout",
			"Updated the folders of %s": "Dossiers de %s mis à jour",
		},
	}
}

func addWorktreeSparseWords(all catalogSet) {
	for language, additions := range worktreeSparseTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addWorktreeSparseWords) }
