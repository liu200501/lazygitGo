package i18n

// The version a language server is downloaded in.
func languageServerVersionTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Latest":                          "最新",
			"Latest (%s)":                     "最新（%s）",
			"Recommended (%s)":                "推荐（%s）",
			"%s version":                      "%s 版本",
			"Install this version":            "安装此版本",
			"Looking for versions…":           "正在查找版本…",
			"Installed: %s":                   "已安装：%s",
			"Could not list the versions: %s": "无法列出版本：%s",
			"From version 3 on, the Vue server leaves types to a TypeScript server beside it, which lazygitGo does not run: hovers and errors in scripts are missing then.": "从 3 版起，Vue 服务器把类型交给旁边的 TypeScript 服务器处理，而 lazygitGo 不运行它：这时脚本里没有悬停信息和报错。",
		},
		"zh-Hant": {
			"Latest":                          "最新",
			"Latest (%s)":                     "最新（%s）",
			"Recommended (%s)":                "建議（%s）",
			"%s version":                      "%s 版本",
			"Install this version":            "安裝此版本",
			"Looking for versions…":           "正在尋找版本…",
			"Installed: %s":                   "已安裝：%s",
			"Could not list the versions: %s": "無法列出版本：%s",
			"From version 3 on, the Vue server leaves types to a TypeScript server beside it, which lazygitGo does not run: hovers and errors in scripts are missing then.": "從 3 版起，Vue 伺服器把型別交給旁邊的 TypeScript 伺服器處理，而 lazygitGo 不執行它：這時指令碼裡沒有懸停資訊和錯誤。",
		},
		"ja": {
			"Latest":                          "最新",
			"Latest (%s)":                     "最新（%s）",
			"Recommended (%s)":                "推奨（%s）",
			"%s version":                      "%s のバージョン",
			"Install this version":            "このバージョンをインストール",
			"Looking for versions…":           "バージョンを確認中…",
			"Installed: %s":                   "インストール済み: %s",
			"Could not list the versions: %s": "バージョンを一覧できませんでした: %s",
			"From version 3 on, the Vue server leaves types to a TypeScript server beside it, which lazygitGo does not run: hovers and errors in scripts are missing then.": "バージョン 3 以降の Vue サーバーは、型の処理を並行する TypeScript サーバーに任せますが、lazygitGo はそれを実行しません。その場合、スクリプト内のホバーとエラーは表示されません。",
		},
		"ko": {
			"Latest":                          "최신",
			"Latest (%s)":                     "최신(%s)",
			"Recommended (%s)":                "권장(%s)",
			"%s version":                      "%s 버전",
			"Install this version":            "이 버전 설치",
			"Looking for versions…":           "버전을 찾는 중…",
			"Installed: %s":                   "설치됨: %s",
			"Could not list the versions: %s": "버전 목록을 가져올 수 없습니다: %s",
			"From version 3 on, the Vue server leaves types to a TypeScript server beside it, which lazygitGo does not run: hovers and errors in scripts are missing then.": "버전 3부터 Vue 서버는 타입 처리를 옆의 TypeScript 서버에 맡기지만 lazygitGo는 이를 실행하지 않습니다. 그러면 스크립트의 호버와 오류가 표시되지 않습니다.",
		},
		"es": {
			"Latest":                          "La más reciente",
			"Latest (%s)":                     "La más reciente (%s)",
			"Recommended (%s)":                "Recomendada (%s)",
			"%s version":                      "Versión de %s",
			"Install this version":            "Instalar esta versión",
			"Looking for versions…":           "Buscando versiones…",
			"Installed: %s":                   "Instalada: %s",
			"Could not list the versions: %s": "No se pudieron listar las versiones: %s",
			"From version 3 on, the Vue server leaves types to a TypeScript server beside it, which lazygitGo does not run: hovers and errors in scripts are missing then.": "Desde la versión 3, el servidor de Vue deja los tipos a un servidor de TypeScript aparte, que lazygitGo no ejecuta: entonces faltan la información emergente y los errores de los scripts.",
		},
		"fr": {
			"Latest":                          "Dernière",
			"Latest (%s)":                     "Dernière (%s)",
			"Recommended (%s)":                "Recommandée (%s)",
			"%s version":                      "Version de %s",
			"Install this version":            "Installer cette version",
			"Looking for versions…":           "Recherche des versions…",
			"Installed: %s":                   "Installée : %s",
			"Could not list the versions: %s": "Impossible de lister les versions : %s",
			"From version 3 on, the Vue server leaves types to a TypeScript server beside it, which lazygitGo does not run: hovers and errors in scripts are missing then.": "À partir de la version 3, le serveur Vue laisse les types à un serveur TypeScript séparé, que lazygitGo n’exécute pas : les infobulles et les erreurs des scripts manquent alors.",
		},
	}
}

func init() {
	register(func(all catalogSet) {
		for language, additions := range languageServerVersionTranslations() {
			registerTranslations(all, language, additions)
		}
	})
}
