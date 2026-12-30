package i18n

// Every list page carries the same icon-only refresh button; these are its
// per-page labels and tooltips.
func listRefreshTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Refresh changes": "刷新更改", "Read the changes again (F5)": "重新读取更改（F5）", "Refresh stashes": "刷新储藏", "Read the stashes again (F5)": "重新读取储藏（F5）", "Refresh submodules": "刷新子模块", "Read the submodules again (F5)": "重新读取子模块（F5）", "Refresh worktrees": "刷新工作树", "Read the worktrees again (F5)": "重新读取工作树（F5）", "Refresh tags": "刷新标签", "Read the tags again (F5)": "重新读取标签（F5）", "Refresh reflog": "刷新引用日志", "Read the reflog again (F5)": "重新读取引用日志（F5）", "Reload pull and merge requests from the server": "从服务器重新加载拉取请求和合并请求"},
		"zh-Hant": {"Refresh changes": "重新整理變更", "Read the changes again (F5)": "重新讀取變更（F5）", "Refresh stashes": "重新整理儲藏", "Read the stashes again (F5)": "重新讀取儲藏（F5）", "Refresh submodules": "重新整理子模組", "Read the submodules again (F5)": "重新讀取子模組（F5）", "Refresh worktrees": "重新整理工作樹", "Read the worktrees again (F5)": "重新讀取工作樹（F5）", "Refresh tags": "重新整理標籤", "Read the tags again (F5)": "重新讀取標籤（F5）", "Refresh reflog": "重新整理參照日誌", "Read the reflog again (F5)": "重新讀取參照日誌（F5）", "Reload pull and merge requests from the server": "從伺服器重新載入拉取請求與合併請求"},
		"ja":      {"Refresh changes": "変更一覧を更新", "Read the changes again (F5)": "変更を再読み込み (F5)", "Refresh stashes": "スタッシュを更新", "Read the stashes again (F5)": "スタッシュを再読み込み (F5)", "Refresh submodules": "サブモジュールを更新", "Read the submodules again (F5)": "サブモジュールを再読み込み (F5)", "Refresh worktrees": "ワークツリーを更新", "Read the worktrees again (F5)": "ワークツリーを再読み込み (F5)", "Refresh tags": "タグを更新", "Read the tags again (F5)": "タグを再読み込み (F5)", "Refresh reflog": "リフログを更新", "Read the reflog again (F5)": "reflogを再読み込み (F5)", "Reload pull and merge requests from the server": "サーバーからプルリクエストとマージリクエストを再読み込みします"},
		"es":      {"Refresh changes": "Actualizar los cambios", "Read the changes again (F5)": "Volver a leer los cambios (F5)", "Refresh stashes": "Actualizar los stashes", "Read the stashes again (F5)": "Volver a leer los stashes (F5)", "Refresh submodules": "Actualizar los submódulos", "Read the submodules again (F5)": "Volver a leer los submódulos (F5)", "Refresh worktrees": "Actualizar los worktrees", "Read the worktrees again (F5)": "Volver a leer los worktrees (F5)", "Refresh tags": "Actualizar las etiquetas", "Read the tags again (F5)": "Volver a leer las etiquetas (F5)", "Refresh reflog": "Actualizar el reflog", "Read the reflog again (F5)": "Volver a leer el reflog (F5)", "Reload pull and merge requests from the server": "Volver a cargar pull requests y merge requests desde el servidor"},
		"fr":      {"Refresh changes": "Actualiser les modifications", "Read the changes again (F5)": "Relire les modifications (F5)", "Refresh stashes": "Actualiser les stashes", "Read the stashes again (F5)": "Relire les stashes (F5)", "Refresh submodules": "Actualiser les sous-modules", "Read the submodules again (F5)": "Relire les sous-modules (F5)", "Refresh worktrees": "Actualiser les worktrees", "Read the worktrees again (F5)": "Relire les worktrees (F5)", "Refresh tags": "Actualiser les tags", "Read the tags again (F5)": "Relire les tags (F5)", "Refresh reflog": "Actualiser le reflog", "Read the reflog again (F5)": "Relire le reflog (F5)", "Reload pull and merge requests from the server": "Recharger les pull requests et merge requests depuis le serveur"},
	}
}

func addListRefreshWords(all catalogSet) {
	for language, additions := range listRefreshTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addListRefreshWords) }
