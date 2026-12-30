package i18n

// Bitbucket hosting: settings hints and the setup toast.
func bitbucketTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Set up Bitbucket access": "配置 Bitbucket 访问",
			"Add a Bitbucket access token, or the repository's workspace/repository, in Git setup, then retry. The server's answer is in the command log.": "请在 Git 设置中添加 Bitbucket 访问令牌或仓库的 workspace/repository，然后重试。服务器的响应见命令日志。",
			"https://bitbucket.org for Bitbucket Cloud, or your Bitbucket Data Center address":                                                             "Bitbucket Cloud 填 https://bitbucket.org，或填写你的 Bitbucket Data Center 地址",
			"https://bitbucket.example.com": "https://bitbucket.example.com",
			"Optional: enter workspace/repository (Cloud) or PROJECT/repository (Data Center), or leave empty to use each repository's remote": "可选：填写 workspace/repository（Cloud）或 PROJECT/repository（Data Center），留空则使用各仓库的远程地址",
			"workspace/repository": "workspace/repository",
		},
		"zh-Hant": {
			"Set up Bitbucket access": "設定 Bitbucket 存取",
			"Add a Bitbucket access token, or the repository's workspace/repository, in Git setup, then retry. The server's answer is in the command log.": "請在 Git 設定中加入 Bitbucket 存取權杖或儲存庫的 workspace/repository，再重試。伺服器的回應可在命令日誌中查看。",
			"https://bitbucket.org for Bitbucket Cloud, or your Bitbucket Data Center address":                                                             "Bitbucket Cloud 填 https://bitbucket.org，或填寫你的 Bitbucket Data Center 位址",
			"https://bitbucket.example.com": "https://bitbucket.example.com",
			"Optional: enter workspace/repository (Cloud) or PROJECT/repository (Data Center), or leave empty to use each repository's remote": "選填：輸入 workspace/repository（Cloud）或 PROJECT/repository（Data Center），留空則使用各儲存庫的遠端",
			"workspace/repository": "workspace/repository",
		},
		"ja": {
			"Set up Bitbucket access": "Bitbucket へのアクセスを設定",
			"Add a Bitbucket access token, or the repository's workspace/repository, in Git setup, then retry. The server's answer is in the command log.": "Git のセットアップで Bitbucket のアクセストークン、またはリポジトリの workspace/repository を追加してから再試行してください。サーバーの応答はコマンドログにあります。",
			"https://bitbucket.org for Bitbucket Cloud, or your Bitbucket Data Center address":                                                             "Bitbucket Cloud なら https://bitbucket.org、または Bitbucket Data Center のアドレス",
			"https://bitbucket.example.com": "https://bitbucket.example.com",
			"Optional: enter workspace/repository (Cloud) or PROJECT/repository (Data Center), or leave empty to use each repository's remote": "任意：workspace/repository（Cloud）または PROJECT/repository（Data Center）を入力。空欄なら各リポジトリのリモートを使います",
			"workspace/repository": "workspace/repository",
		},
		"es": {
			"Set up Bitbucket access": "Configura el acceso a Bitbucket",
			"Add a Bitbucket access token, or the repository's workspace/repository, in Git setup, then retry. The server's answer is in the command log.": "Añade un token de acceso de Bitbucket, o el workspace/repository del repositorio, en la configuración de Git y vuelve a intentarlo. La respuesta del servidor está en el registro de comandos.",
			"https://bitbucket.org for Bitbucket Cloud, or your Bitbucket Data Center address":                                                             "https://bitbucket.org para Bitbucket Cloud, o la dirección de tu Bitbucket Data Center",
			"https://bitbucket.example.com": "https://bitbucket.example.com",
			"Optional: enter workspace/repository (Cloud) or PROJECT/repository (Data Center), or leave empty to use each repository's remote": "Opcional: escribe workspace/repository (Cloud) o PROJECT/repository (Data Center), o déjalo vacío para usar el remoto de cada repositorio",
			"workspace/repository": "workspace/repository",
		},
		"fr": {
			"Set up Bitbucket access": "Configurer l’accès à Bitbucket",
			"Add a Bitbucket access token, or the repository's workspace/repository, in Git setup, then retry. The server's answer is in the command log.": "Ajoutez un jeton d’accès Bitbucket, ou le workspace/repository du dépôt, dans la configuration de Git, puis réessayez. La réponse du serveur se trouve dans le journal des commandes.",
			"https://bitbucket.org for Bitbucket Cloud, or your Bitbucket Data Center address":                                                             "https://bitbucket.org pour Bitbucket Cloud, ou l’adresse de votre Bitbucket Data Center",
			"https://bitbucket.example.com": "https://bitbucket.example.com",
			"Optional: enter workspace/repository (Cloud) or PROJECT/repository (Data Center), or leave empty to use each repository's remote": "Facultatif : saisissez workspace/repository (Cloud) ou PROJECT/repository (Data Center), ou laissez vide pour utiliser le dépôt distant de chaque dépôt",
			"workspace/repository": "workspace/repository",
		},
	}
}

func addBitbucketWords(all catalogSet) {
	for language, entries := range bitbucketTranslations() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addBitbucketWords) }
