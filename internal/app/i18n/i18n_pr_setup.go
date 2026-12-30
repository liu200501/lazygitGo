package i18n

// Pull-request setup and no-request feedback added after the feature catalogs.
// Keep these user-facing strings in every language as with the other surfaces.
func pullRequestFeedbackTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Set up %s for pull requests": "为 %s 配置拉取/合并请求功能",
			"Install %s or sign in with '%s auth login', then retry. The CLI output is in the command log.": "请安装 %s 或使用 '%s auth login' 登录，然后重试。CLI 输出见命令日志。",
			"No pull request for this branch": "此分支没有拉取/合并请求",
		},
		"zh-Hant": {
			"Set up %s for pull requests": "為 %s 設定拉取/合併請求功能",
			"Install %s or sign in with '%s auth login', then retry. The CLI output is in the command log.": "請安裝 %s 或使用 '%s auth login' 登入，再重試。CLI 輸出可在命令日誌中查看。",
			"No pull request for this branch": "此分支沒有拉取/合併請求",
		},
		"ja": {
			"Set up %s for pull requests": "%s でプルリクエスト/マージリクエストを使うためのセットアップ",
			"Install %s or sign in with '%s auth login', then retry. The CLI output is in the command log.": "%s をインストールするか、「%s auth login」でログインしてから、再試行してください。CLI の出力はコマンドログにあります。",
			"No pull request for this branch": "このブランチにはプルリクエスト/マージリクエストがありません",
		},
		"es": {
			"Set up %s for pull requests": "Configura %s para usar pull requests o merge requests",
			"Install %s or sign in with '%s auth login', then retry. The CLI output is in the command log.": "Instala %s o inicia sesión con '%s auth login' y vuelve a intentarlo. La salida de la CLI está en el registro de comandos.",
			"No pull request for this branch": "No hay pull requests ni merge requests para esta rama",
		},
		"fr": {
			"Set up %s for pull requests": "Configurez %s pour utiliser les pull requests ou merge requests",
			"Install %s or sign in with '%s auth login', then retry. The CLI output is in the command log.": "Installez %s ou connectez-vous avec '%s auth login', puis réessayez. La sortie de la CLI se trouve dans le journal des commandes.",
			"No pull request for this branch": "Aucune pull request ou merge request n’est associée à cette branche",
		},
	}
}

func addPrSetupWords(all catalogSet) {
	for language, entries := range pullRequestFeedbackTranslations() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addPrSetupWords) }
