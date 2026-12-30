package i18n

func addRepositoryLinkWords(all catalogSet) {
	const key = "Project page on GitHub"
	all["zh-Hans"][key] = "GitHub 上的项目页面"
	all["zh-Hant"][key] = "GitHub 上的專案頁面"
	all["ja"][key] = "GitHub のプロジェクトページ"
	all["es"][key] = "Página del proyecto en GitHub"
	all["fr"][key] = "Page du projet sur GitHub"
}

func init() { register(addRepositoryLinkWords) }
