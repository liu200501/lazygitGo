package i18n

// Command palette entries for features that began as buttons on a page.
var paletteRecentTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Clear command log", "清空命令日志", "清空命令日誌", "コマンドログを消去", "Borrar el registro de comandos", "Vider le journal des commandes"},
	{"Remove every recorded command and its output", "删除所有已记录的命令及其输出", "刪除所有已記錄的命令及其輸出", "記録されたすべてのコマンドとその出力を削除", "Elimina todos los comandos registrados y su salida", "Supprime chaque commande enregistrée et sa sortie"},
	{"Create a backup branch", "创建备份分支", "建立備份分支", "バックアップブランチを作成", "Crear una rama de respaldo", "Créer une branche de sauvegarde"},
	{"Keep a copy of the chosen branch before rewriting it", "在改写所选分支之前保留一份副本", "在改寫所選分支之前保留一份副本", "書き換える前に選択したブランチのコピーを残す", "Guarda una copia de la rama elegida antes de reescribirla", "Garde une copie de la branche choisie avant de la réécrire"},
	{"Delete stale branches", "删除上游已不存在的分支", "刪除上游已不存在的分支", "上流ブランチがなくなったブランチを削除", "Eliminar ramas cuyo upstream ya no existe", "Supprimer les branches dont la branche amont a disparu"},
	{"Delete local branches whose upstream is gone", "删除上游已不存在的本地分支", "刪除上游已不存在的本機分支", "上流ブランチがなくなったローカルブランチを削除", "Elimina las ramas locales cuyo upstream ya no existe", "Supprime les branches locales dont l’amont a disparu"},
	{"Export the chosen commit as a mailbox patch", "将所选提交导出为 mbox 格式补丁", "將所選提交匯出為 mbox 格式的修補檔", "選択したコミットをメールボックスパッチとして書き出す", "Exportar el commit seleccionado como parche de correo", "Exporter le commit choisi en patch mbox"},
	{"Write the commit as a git format-patch file", "把提交写成 git format-patch 文件", "把提交寫成 git format-patch 檔案", "コミットを git format-patch ファイルとして書き出す", "Exportar el commit a un archivo con git format-patch", "Écrit le commit dans un fichier git format-patch"},
	{"Filter the reflog", "筛选引用日志", "篩選參照日誌", "reflog を絞り込む", "Filtrar el reflog", "Filtrer le reflog"},
	{"Narrow the reflog by action, message, author and date", "按操作、说明、作者和日期筛选引用日志", "依操作、訊息、作者與日期篩選參照日誌", "操作、メッセージ、作成者、日付で reflog を絞り込む", "Acota el reflog por acción, mensaje, autor y fecha", "Réduit le reflog par action, message, auteur et date"},
	{"Search the terminal scrollback", "搜索终端历史输出", "搜尋終端機捲動內容", "ターミナルのスクロールバックを検索", "Buscar en el historial del terminal", "Rechercher dans l’historique du terminal"},
	{"Find text in the active terminal", "在当前终端中查找文本", "在目前終端機中尋找文字", "アクティブなターミナル内のテキストを検索", "Busca texto en el terminal activo", "Cherche du texte dans le terminal actif"},
	{"Go to symbol in the open file", "跳转到已打开文件中的符号", "跳至已開啟檔案中的符號", "開いているファイルのシンボルへ移動", "Ir a un símbolo del archivo abierto", "Aller à un symbole du fichier ouvert"},
	{"List the functions, types and other symbols of the open file", "列出已打开文件中的函数、类型和其他符号", "列出已開啟檔案中的函式、型別與其他符號", "開いているファイルの関数、型、その他のシンボルを一覧表示", "Lista las funciones, tipos y otros símbolos del archivo abierto", "Liste les fonctions, types et autres symboles du fichier ouvert"},
	{"Look for a newer lazygitGo release", "查找更新的 lazygitGo 版本", "尋找更新的 lazygitGo 版本", "新しい lazygitGo のリリースを確認", "Busca una versión más reciente de lazygitGo", "Cherche une version plus récente de lazygitGo"},
	{"Move unpushed commits to a new branch", "把未推送的提交移到新分支", "把未推送的提交移到新分支", "未プッシュのコミットを新しいブランチへ移動", "Mover los commits aún no enviados a una rama nueva", "Déplacer les commits non poussés vers une nouvelle branche"},
	{"Put the commits the upstream lacks on a new branch and reset this one", "把上游没有的提交放到新分支，并重置当前分支", "把上游沒有的提交放到新分支，並重設目前分支", "アップストリームに無いコミットを新しいブランチに移し、このブランチをリセットする", "Mover a una rama nueva los commits que no están en la rama upstream y restablecer la rama actual", "Déplacer les commits absents de la branche amont vers une nouvelle branche et réinitialiser la branche actuelle"},
	{"New terminal", "新建终端", "新增終端機", "新しいターミナル", "Nuevo terminal", "Nouveau terminal"},
	{"Open another shell in the terminal panel", "在终端面板中再打开一个 shell", "在終端機面板中再開啟一個 shell", "ターミナルパネルでもう一つシェルを開く", "Abre otro shell en el panel del terminal", "Ouvre un autre shell dans le panneau du terminal"},
	{"Open notification history", "打开通知历史", "開啟通知歷史", "通知履歴を開く", "Abrir el historial de notificaciones", "Ouvrir l’historique des notifications"},
	{"Show the notifications lazygitGo has raised, in the Command Log", "在命令日志中显示 lazygitGo 发出过的通知", "在命令日誌中顯示 lazygitGo 發出過的通知", "lazygitGo が出した通知をコマンドログに表示", "Muestra en el registro de comandos las notificaciones que lazygitGo ha mostrado", "Affiche dans le journal des commandes les notifications émises par lazygitGo"},
	{"Open the diff full screen", "全屏打开差异", "全螢幕開啟差異", "差分を全画面で開く", "Abrir el diff a pantalla completa", "Ouvrir le diff en plein écran"},
	{"Read the shown diff over the whole window", "在整个窗口中阅读当前差异", "在整個視窗中閱讀目前差異", "表示中の差分をウィンドウ全体で読む", "Lee el diff mostrado en toda la ventana", "Lit le diff affiché sur toute la fenêtre"},
	{"Open the diff in Zen mode", "以专注模式打开差异", "以專注模式開啟差異", "差分を Zen モードで開く", "Abrir el diff en modo Zen", "Ouvrir le diff en mode Zen"},
	{"Read the shown diff with nothing else on screen", "阅读当前差异，屏幕上不显示其他内容", "閱讀目前差異，螢幕上不顯示其他內容", "他に何も表示せず、表示中の差分を読む", "Lee el diff mostrado sin nada más en pantalla", "Lit le diff affiché sans rien d’autre à l’écran"},
	{"Open the rebase plan", "打开变基计划", "開啟 rebase 計畫", "リベース計画を開く", "Abrir el plan de rebase", "Ouvrir le plan de rebase"},
	{"Review the rebase that is paused or being prepared", "查看已暂停或正在准备的变基", "檢視已暫停或正在準備的 rebase", "一時停止中または準備中のリベースを確認", "Revisa el rebase en pausa o en preparación", "Examine le rebase en pause ou en préparation"},
	{"Force push with lease", "强制推送（with lease）", "強制推送（with lease）", "リース付き強制プッシュ", "Forzar push con lease", "Push forcé avec lease"},
	{"Replace the remote branch with the current one, unless someone else pushed to it", "用当前分支替换远程分支，除非别人已推送过", "用目前分支取代遠端分支，除非別人已推送過", "他の人がプッシュしていない限り、リモートブランチを現在のブランチで置き換える", "Reemplaza la rama remota por la actual, salvo que otra persona haya enviado cambios", "Remplace la branche distante par la courante, sauf si quelqu’un d’autre a poussé"},
	{"Discard unstaged changes", "丢弃未暂存的更改", "捨棄未暫存的變更", "未ステージの変更を破棄", "Descartar los cambios sin preparar", "Abandonner les modifications non indexées"},
	{"Restore every tracked file to what the index holds; staged changes and untracked files stay", "把每个已跟踪文件恢复为暂存区中的内容；已暂存的更改和未跟踪文件保持不变", "把每個已追蹤檔案還原為暫存區中的內容；已暫存的變更與未追蹤檔案保持不變", "追跡中のファイルをすべてインデックスの内容に戻す。ステージ済みの変更と未追跡ファイルはそのまま", "Restaura cada archivo rastreado a lo que contiene el índice; los cambios preparados y los archivos sin seguimiento se conservan", "Remet chaque fichier suivi dans l’état de l’index ; les modifications indexées et les fichiers non suivis restent"},
	{"Search in files", "跨文件搜索", "跨檔案搜尋", "複数のファイルを検索", "Buscar en archivos", "Rechercher dans les fichiers"},
	{"Search the contents of the workspace in the Editor", "在编辑器中搜索工作区内容", "在編輯器中搜尋工作區內容", "エディターでワークスペースの内容を検索", "Busca en el contenido del espacio de trabajo desde el editor", "Cherche dans le contenu de l’espace de travail depuis l’éditeur"},
}

func addPaletteRecentWords(all catalogSet) {
	for _, entry := range paletteRecentTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addPaletteRecentWords) }
