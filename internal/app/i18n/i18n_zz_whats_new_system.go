package i18n

// What the news say of what the app does with the system, large files, issues and links.
func addWhatsNewSystemWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"At hand from any program": "随时唤出 lazygitGo",
			"Show or hide lazygitGo with a global shortcut, open it when you log in, and pick up SSH work after the computer slept.": "用全局快捷键显示或隐藏 lazygitGo，还能开机登录后自动打开。电脑休眠醒来后，SSH 工作可以接着做。",
			"Know when it is done": "做完了会告诉你",
			"System notifications tell you when a long action ends, your review is requested or your checks finish. The Dock or taskbar shows progress.": "耗时操作结束、有人请你审查或检查有了结果时，系统会发通知。程序坞或任务栏还会显示进度。",
			"Large files with Git LFS": "用 Git LFS 管理大文件",
			"Track, pull and push large files, prune old versions after a preview, and lock files that cannot be merged.": "跟踪、拉取和推送大文件，预览后清理旧版本，还能锁定无法合并的文件。",
			"Sort issues without leaving the app":                                                      "在应用里整理议题",
			"Change an issue's labels, assignees and milestone beside it, or set them on a new issue.": "在议题旁边直接修改标签、负责人和里程碑，新建时也能设置。",
			"Open repositories from links":                                                             "点链接打开仓库",
			"A lazygitgo:// link opens a repository, branch, commit, pull request or issue here. Copy one from the menu of a commit, branch or pull request.": "lazygitgo:// 链接可以直接打开仓库、分支、提交、拉取请求或议题。在提交、分支或拉取请求的菜单里就能复制。",
			"Take your settings to another computer": "把设置带到另一台电脑",
			"Export themes, shortcuts, hooks and preferences to one file, without passwords or tokens. An import shows what changes and can be undone.": "把主题、快捷键、钩子和偏好导出成一个文件，不含密码和令牌。导入前会列出改动，之后也能撤销。",
		},
		"zh-Hant": {
			"At hand from any program": "隨時叫出 lazygitGo",
			"Show or hide lazygitGo with a global shortcut, open it when you log in, and pick up SSH work after the computer slept.": "用全域快速鍵顯示或隱藏 lazygitGo，還能在登入後自動開啟。電腦從睡眠喚醒後，SSH 工作可以接著做。",
			"Know when it is done": "完成時會通知你",
			"System notifications tell you when a long action ends, your review is requested or your checks finish. The Dock or taskbar shows progress.": "耗時操作結束、有人請你審查或檢查有結果時，系統會發出通知。Dock 或工作列也會顯示進度。",
			"Large files with Git LFS": "用 Git LFS 管理大型檔案",
			"Track, pull and push large files, prune old versions after a preview, and lock files that cannot be merged.": "追蹤、拉取和推送大型檔案，預覽後清理舊版本，還能鎖定無法合併的檔案。",
			"Sort issues without leaving the app":                                                      "在應用程式裡整理議題",
			"Change an issue's labels, assignees and milestone beside it, or set them on a new issue.": "在議題旁邊直接修改標籤、負責人和里程碑，新增時也能設定。",
			"Open repositories from links":                                                             "點連結開啟儲存庫",
			"A lazygitgo:// link opens a repository, branch, commit, pull request or issue here. Copy one from the menu of a commit, branch or pull request.": "lazygitgo:// 連結可以直接開啟儲存庫、分支、提交、拉取請求或議題。在提交、分支或拉取請求的選單裡就能複製。",
			"Take your settings to another computer": "把設定帶到另一台電腦",
			"Export themes, shortcuts, hooks and preferences to one file, without passwords or tokens. An import shows what changes and can be undone.": "把主題、快速鍵、鉤子和偏好匯出成一個檔案，不含密碼和權杖。匯入前會列出變更，之後也能復原。",
		},
		"ja": {
			"At hand from any program": "どのアプリからでもすぐに",
			"Show or hide lazygitGo with a global shortcut, open it when you log in, and pick up SSH work after the computer slept.": "グローバルショートカットで lazygitGo を表示・非表示にでき、ログイン時の自動起動にも対応します。スリープから復帰しても SSH の作業を続けられます。",
			"Know when it is done": "終わったら通知",
			"System notifications tell you when a long action ends, your review is requested or your checks finish. The Dock or taskbar shows progress.": "時間のかかる操作の終了、レビューの依頼、チェックの完了をシステム通知で知らせます。進み具合は Dock やタスクバーに表示されます。",
			"Large files with Git LFS": "Git LFS で大きなファイルを管理",
			"Track, pull and push large files, prune old versions after a preview, and lock files that cannot be merged.": "大きなファイルの追跡、プル、プッシュに加え、プレビューしてからの古い版の整理や、マージできないファイルのロックができます。",
			"Sort issues without leaving the app":                                                      "アプリ内で Issue を整理",
			"Change an issue's labels, assignees and milestone beside it, or set them on a new issue.": "Issue の横でラベル、担当者、マイルストーンを変更でき、新規作成時にも設定できます。",
			"Open repositories from links":                                                             "リンクからリポジトリを開く",
			"A lazygitgo:// link opens a repository, branch, commit, pull request or issue here. Copy one from the menu of a commit, branch or pull request.": "lazygitgo:// リンクで、リポジトリ、ブランチ、コミット、プルリクエスト、Issue を直接開けます。リンクはコミット、ブランチ、プルリクエストのメニューからコピーできます。",
			"Take your settings to another computer": "設定を別のコンピューターへ",
			"Export themes, shortcuts, hooks and preferences to one file, without passwords or tokens. An import shows what changes and can be undone.": "テーマ、ショートカット、フック、設定を、パスワードやトークンを含めずに 1 つのファイルへ書き出します。読み込み時は変更点を確認でき、元に戻すこともできます。",
		},
		"ko": {
			"At hand from any program": "어떤 프로그램에서든 바로",
			"Show or hide lazygitGo with a global shortcut, open it when you log in, and pick up SSH work after the computer slept.": "전역 단축키로 lazygitGo를 보이거나 숨기고, 로그인할 때 자동으로 열 수 있습니다. 컴퓨터가 절전에서 깨어난 뒤에도 SSH 작업을 이어 갑니다.",
			"Know when it is done": "끝나면 알려 줍니다",
			"System notifications tell you when a long action ends, your review is requested or your checks finish. The Dock or taskbar shows progress.": "오래 걸리는 작업이 끝나거나 리뷰 요청이 오거나 검사가 끝나면 시스템 알림을 보냅니다. Dock이나 작업 표시줄에는 진행률이 표시됩니다.",
			"Large files with Git LFS": "Git LFS로 큰 파일 관리",
			"Track, pull and push large files, prune old versions after a preview, and lock files that cannot be merged.": "큰 파일을 추적하고 풀·푸시하며, 미리 본 뒤 오래된 버전을 정리하고, 병합할 수 없는 파일을 잠글 수 있습니다.",
			"Sort issues without leaving the app":                                                      "앱에서 바로 이슈 정리",
			"Change an issue's labels, assignees and milestone beside it, or set them on a new issue.": "이슈 옆에서 라벨, 담당자, 마일스톤을 바꾸고, 새 이슈를 만들 때도 지정할 수 있습니다.",
			"Open repositories from links":                                                             "링크로 저장소 열기",
			"A lazygitgo:// link opens a repository, branch, commit, pull request or issue here. Copy one from the menu of a commit, branch or pull request.": "lazygitgo:// 링크로 저장소, 브랜치, 커밋, 풀 리퀘스트, 이슈를 바로 엽니다. 커밋, 브랜치, 풀 리퀘스트 메뉴에서 링크를 복사할 수 있습니다.",
			"Take your settings to another computer": "설정을 다른 컴퓨터로",
			"Export themes, shortcuts, hooks and preferences to one file, without passwords or tokens. An import shows what changes and can be undone.": "테마, 단축키, 훅, 환경설정을 비밀번호나 토큰 없이 파일 하나로 내보냅니다. 가져올 때 바뀌는 내용을 보여 주며 되돌릴 수도 있습니다.",
		},
		"es": {
			"At hand from any program": "A mano desde cualquier programa",
			"Show or hide lazygitGo with a global shortcut, open it when you log in, and pick up SSH work after the computer slept.": "Muestra u oculta lazygitGo con un atajo global, ábrelo al iniciar sesión y retoma el trabajo por SSH cuando el equipo sale del reposo.",
			"Know when it is done": "Entérate cuando termine",
			"System notifications tell you when a long action ends, your review is requested or your checks finish. The Dock or taskbar shows progress.": "Las notificaciones del sistema avisan cuando termina una acción larga, te piden una revisión o acaban tus comprobaciones. El Dock o la barra de tareas muestra el progreso.",
			"Large files with Git LFS": "Archivos grandes con Git LFS",
			"Track, pull and push large files, prune old versions after a preview, and lock files that cannot be merged.": "Rastrea, descarga y sube archivos grandes, limpia versiones antiguas tras una vista previa y bloquea los que no se pueden fusionar.",
			"Sort issues without leaving the app":                                                      "Organiza las incidencias sin salir de la aplicación",
			"Change an issue's labels, assignees and milestone beside it, or set them on a new issue.": "Cambia las etiquetas, las personas asignadas y el hito junto a la incidencia, o defínelos al crear una.",
			"Open repositories from links":                                                             "Abre repositorios desde enlaces",
			"A lazygitgo:// link opens a repository, branch, commit, pull request or issue here. Copy one from the menu of a commit, branch or pull request.": "Un enlace lazygitgo:// abre aquí un repositorio, una rama, un commit, un pull request o una incidencia. Cópialo desde el menú de un commit, una rama o un pull request.",
			"Take your settings to another computer": "Lleva tus ajustes a otro ordenador",
			"Export themes, shortcuts, hooks and preferences to one file, without passwords or tokens. An import shows what changes and can be undone.": "Exporta temas, atajos, hooks y preferencias a un solo archivo, sin contraseñas ni tokens. Al importar se muestra qué cambia y se puede deshacer.",
		},
		"fr": {
			"At hand from any program": "À portée de main dans tout programme",
			"Show or hide lazygitGo with a global shortcut, open it when you log in, and pick up SSH work after the computer slept.": "Affichez ou masquez lazygitGo avec un raccourci global, ouvrez-le à la connexion et reprenez le travail SSH à la sortie de veille.",
			"Know when it is done": "Soyez prévenu quand c’est fini",
			"System notifications tell you when a long action ends, your review is requested or your checks finish. The Dock or taskbar shows progress.": "Les notifications du système signalent la fin d’une longue action, une demande de relecture ou le résultat de vos vérifications. Le Dock ou la barre des tâches montre la progression.",
			"Large files with Git LFS": "Les gros fichiers avec Git LFS",
			"Track, pull and push large files, prune old versions after a preview, and lock files that cannot be merged.": "Suivez, récupérez et envoyez les gros fichiers, nettoyez les anciennes versions après un aperçu et verrouillez ceux qui ne se fusionnent pas.",
			"Sort issues without leaving the app":                                                      "Triez les tickets sans quitter l’application",
			"Change an issue's labels, assignees and milestone beside it, or set them on a new issue.": "Modifiez les étiquettes, les personnes assignées et le jalon à côté du ticket, ou définissez-les à la création.",
			"Open repositories from links":                                                             "Ouvrez des dépôts depuis un lien",
			"A lazygitgo:// link opens a repository, branch, commit, pull request or issue here. Copy one from the menu of a commit, branch or pull request.": "Un lien lazygitgo:// ouvre ici un dépôt, une branche, un commit, une pull request ou un ticket. Copiez-le depuis le menu d’un commit, d’une branche ou d’une pull request.",
			"Take your settings to another computer": "Emportez vos réglages sur un autre ordinateur",
			"Export themes, shortcuts, hooks and preferences to one file, without passwords or tokens. An import shows what changes and can be undone.": "Exportez thèmes, raccourcis, hooks et préférences dans un seul fichier, sans mot de passe ni jeton. L’import montre ce qui change et peut être annulé.",
		},
	} {
		for english, translated := range words {
			all[language][english] = translated
		}
	}
}

func init() { register(addWhatsNewSystemWords) }
