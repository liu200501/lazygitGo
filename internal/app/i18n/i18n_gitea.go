package i18n

// Gitea and Forgejo hosting: settings hints and the setup toast.
func giteaTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Set up Gitea access": "配置 Gitea 访问",
			"Add a Gitea access token, or the repository's owner/repository, in Git setup, then retry. The server's answer is in the command log.": "请在 Git 设置中添加 Gitea 访问令牌或仓库的 owner/repository，然后重试。服务器的响应见命令日志。",
			"Choose the GitHub, GitLab, Bitbucket or Gitea server type":                                                                            "选择 GitHub、GitLab、Bitbucket 或 Gitea 服务器类型",
			"Your Gitea or Forgejo address, such as https://codeberg.org":                                                                          "你的 Gitea 或 Forgejo 地址，例如 https://codeberg.org",
			"https://gitea.example.com": "https://gitea.example.com",
			"Optional: enter owner/repository, or leave empty to use each repository's remote": "可选：填写 owner/repository，留空则使用各仓库的远程地址",
			"owner/repository": "owner/repository",
			"Gitea and Forgejo have no CLI login, so add an access token: read:repository and read:user to browse, write:repository and write:issue to comment and merge": "Gitea 和 Forgejo 没有 CLI 登录，请添加访问令牌：浏览需要 read:repository 和 read:user，评论和合并需要 write:repository 和 write:issue",
		},
		"zh-Hant": {
			"Set up Gitea access": "設定 Gitea 存取",
			"Add a Gitea access token, or the repository's owner/repository, in Git setup, then retry. The server's answer is in the command log.": "請在 Git 設定中加入 Gitea 存取權杖或儲存庫的 owner/repository，再重試。伺服器的回應可在命令日誌中查看。",
			"Choose the GitHub, GitLab, Bitbucket or Gitea server type":                                                                            "選擇 GitHub、GitLab、Bitbucket 或 Gitea 伺服器類型",
			"Your Gitea or Forgejo address, such as https://codeberg.org":                                                                          "你的 Gitea 或 Forgejo 位址，例如 https://codeberg.org",
			"https://gitea.example.com": "https://gitea.example.com",
			"Optional: enter owner/repository, or leave empty to use each repository's remote": "選填：輸入 owner/repository，留空則使用各儲存庫的遠端",
			"owner/repository": "owner/repository",
			"Gitea and Forgejo have no CLI login, so add an access token: read:repository and read:user to browse, write:repository and write:issue to comment and merge": "Gitea 與 Forgejo 沒有 CLI 登入，請加入存取權杖：瀏覽需要 read:repository 與 read:user，留言和合併需要 write:repository 與 write:issue",
		},
		"ja": {
			"Set up Gitea access": "Gitea へのアクセスを設定",
			"Add a Gitea access token, or the repository's owner/repository, in Git setup, then retry. The server's answer is in the command log.": "Git のセットアップで Gitea のアクセストークン、またはリポジトリの owner/repository を追加してから再試行してください。サーバーの応答はコマンドログにあります。",
			"Choose the GitHub, GitLab, Bitbucket or Gitea server type":                                                                            "GitHub、GitLab、Bitbucket、Gitea のサーバー種別を選択",
			"Your Gitea or Forgejo address, such as https://codeberg.org":                                                                          "Gitea または Forgejo のアドレス（例：https://codeberg.org）",
			"https://gitea.example.com": "https://gitea.example.com",
			"Optional: enter owner/repository, or leave empty to use each repository's remote": "任意：owner/repository を入力。空欄なら各リポジトリのリモートを使います",
			"owner/repository": "owner/repository",
			"Gitea and Forgejo have no CLI login, so add an access token: read:repository and read:user to browse, write:repository and write:issue to comment and merge": "Gitea と Forgejo には CLI ログインがないため、アクセストークンを追加してください。閲覧には read:repository と read:user、コメントとマージには write:repository と write:issue が必要です",
		},
		"es": {
			"Set up Gitea access": "Configura el acceso a Gitea",
			"Add a Gitea access token, or the repository's owner/repository, in Git setup, then retry. The server's answer is in the command log.": "Añade un token de acceso de Gitea, o el owner/repository del repositorio, en la configuración de Git y vuelve a intentarlo. La respuesta del servidor está en el registro de comandos.",
			"Choose the GitHub, GitLab, Bitbucket or Gitea server type":                                                                            "Elige el tipo de servidor: GitHub, GitLab, Bitbucket o Gitea",
			"Your Gitea or Forgejo address, such as https://codeberg.org":                                                                          "La dirección de tu Gitea o Forgejo, por ejemplo https://codeberg.org",
			"https://gitea.example.com": "https://gitea.example.com",
			"Optional: enter owner/repository, or leave empty to use each repository's remote": "Opcional: escribe owner/repository, o déjalo vacío para usar el remoto de cada repositorio",
			"owner/repository": "owner/repository",
			"Gitea and Forgejo have no CLI login, so add an access token: read:repository and read:user to browse, write:repository and write:issue to comment and merge": "Gitea y Forgejo no tienen inicio de sesión por CLI: añade un token de acceso con read:repository y read:user para explorar, y write:repository y write:issue para comentar y fusionar",
		},
		"fr": {
			"Set up Gitea access": "Configurer l’accès à Gitea",
			"Add a Gitea access token, or the repository's owner/repository, in Git setup, then retry. The server's answer is in the command log.": "Ajoutez un jeton d’accès Gitea, ou le owner/repository du dépôt, dans la configuration de Git, puis réessayez. La réponse du serveur se trouve dans le journal des commandes.",
			"Choose the GitHub, GitLab, Bitbucket or Gitea server type":                                                                            "Choisissez le type de serveur : GitHub, GitLab, Bitbucket ou Gitea",
			"Your Gitea or Forgejo address, such as https://codeberg.org":                                                                          "L’adresse de votre Gitea ou Forgejo, par exemple https://codeberg.org",
			"https://gitea.example.com": "https://gitea.example.com",
			"Optional: enter owner/repository, or leave empty to use each repository's remote": "Facultatif : saisissez owner/repository, ou laissez vide pour utiliser le dépôt distant de chaque dépôt",
			"owner/repository": "owner/repository",
			"Gitea and Forgejo have no CLI login, so add an access token: read:repository and read:user to browse, write:repository and write:issue to comment and merge": "Gitea et Forgejo n’ont pas de connexion par CLI : ajoutez un jeton avec read:repository et read:user pour consulter, write:repository et write:issue pour commenter et fusionner",
		},
	}
}

func addGiteaWords(all catalogSet) {
	for language, entries := range giteaTranslations() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addGiteaWords) }
