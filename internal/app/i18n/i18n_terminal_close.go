package i18n

// The questions asked before terminals are closed, and what is said of a shell
// that stopped on its own. Each row is Simplified
// Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func terminalCloseTranslations() map[string][6]string {
	return map[string][6]string{
		"The connection to the SSH host was lost.":             {"与 SSH 主机的连接已断开。", "與 SSH 主機的連線已中斷。", "SSH ホストとの接続が切断されました。", "SSH 호스트와의 연결이 끊어졌습니다.", "Se perdió la conexión con el host SSH.", "La connexion avec l’hôte SSH a été perdue."},
		"The shell exited with code %d.":                       {"shell 已退出，退出码为 %d。", "shell 已結束，結束代碼為 %d。", "シェルが終了コード %d で終了しました。", "셸이 종료 코드 %d(으)로 종료되었습니다.", "El shell terminó con el código %d.", "Le shell s’est terminé avec le code %d."},
		"Reconnect":                                            {"重新连接", "重新連線", "再接続", "다시 연결", "Reconectar", "Se reconnecter"},
		"%d idle terminals will be closed.":                    {"将关闭 %d 个空闲终端。", "將關閉 %d 個閒置的終端機。", "待機中のターミナル %d 個を閉じます。", "유휴 터미널 %d개를 닫습니다.", "Se cerrarán %d terminales inactivos.", "%d terminaux inactifs seront fermés."},
		"No command is running in them.":                       {"这些终端里没有命令在运行。", "這些終端機裡沒有命令在執行。", "実行中のコマンドはありません。", "실행 중인 명령이 없습니다.", "No hay ningún comando en ejecución en ellos.", "Aucune commande n’y est en cours."},
		"1 terminal is running a command.":                     {"1 个终端正在运行命令。", "1 個終端機正在執行命令。", "1 個のターミナルでコマンドを実行中です。", "터미널 1개에서 명령을 실행 중입니다.", "1 terminal está ejecutando un comando.", "1 terminal exécute une commande."},
		"%d terminals are running commands.":                   {"%d 个终端正在运行命令。", "%d 個終端機正在執行命令。", "%d 個のターミナルでコマンドを実行中です。", "터미널 %d개에서 명령을 실행 중입니다.", "%d terminales están ejecutando comandos.", "%d terminaux exécutent des commandes."},
		"1 SSH terminal may still be running a command.":       {"1 个 SSH 终端可能仍在运行命令。", "1 個 SSH 終端機可能仍在執行命令。", "1 個の SSH ターミナルでコマンドがまだ実行中の可能性があります。", "SSH 터미널 1개에서 명령이 아직 실행 중일 수 있습니다.", "1 terminal SSH puede estar ejecutando un comando.", "1 terminal SSH exécute peut-être encore une commande."},
		"%d SSH terminals may still be running commands.":      {"%d 个 SSH 终端可能仍在运行命令。", "%d 個 SSH 終端機可能仍在執行命令。", "%d 個の SSH ターミナルでコマンドがまだ実行中の可能性があります。", "SSH 터미널 %d개에서 명령이 아직 실행 중일 수 있습니다.", "%d terminales SSH pueden estar ejecutando comandos.", "%d terminaux SSH exécutent peut-être encore des commandes."},
		"A command may still be running in this SSH terminal.": {"此 SSH 终端中可能仍有命令在运行。", "此 SSH 終端機中可能仍有命令在執行。", "この SSH ターミナルではコマンドがまだ実行中の可能性があります。", "이 SSH 터미널에서 명령이 아직 실행 중일 수 있습니다.", "Puede que aún haya un comando en ejecución en este terminal SSH.", "Une commande est peut-être encore en cours dans ce terminal SSH."},
		"lazygitGo cannot see what runs on the remote host. Closing the terminal ends its session there.":                                                    {"lazygitGo 看不到远程主机上正在运行什么。关闭终端会结束它在远程主机上的会话。", "lazygitGo 看不到遠端主機上正在執行什麼。關閉終端機會結束它在遠端主機上的工作階段。", "lazygitGo からはリモートホストで実行中のものを確認できません。ターミナルを閉じると、そのホスト上のセッションが終了します。", "lazygitGo는 원격 호스트에서 무엇이 실행 중인지 알 수 없습니다. 터미널을 닫으면 원격 호스트의 세션이 종료됩니다.", "lazygitGo no puede ver qué se ejecuta en el host remoto. Al cerrar el terminal, termina su sesión allí.", "lazygitGo ne peut pas voir ce qui s’exécute sur l’hôte distant. Fermer le terminal y met fin à sa session."},
		"Keep terminals running in the background":                                                                                                           {"让终端在后台继续运行", "讓終端機在背景繼續執行", "ターミナルをバックグラウンドで実行し続ける", "터미널을 백그라운드에서 계속 실행", "Mantener los terminales en segundo plano", "Garder les terminaux actifs en arrière-plan"},
		"New local terminals go on when you close their repository's tab, and when lazygitGo quits or updates. Open the repository again to return to them.": {"关闭仓库标签页、退出或更新 lazygitGo 时，新建的本地终端会继续运行。再次打开该仓库即可回到这些终端。", "關閉儲存庫分頁、結束或更新 lazygitGo 時，新建的本機終端機會繼續執行。再次開啟該儲存庫即可回到這些終端機。", "リポジトリのタブを閉じても、lazygitGo を終了または更新しても、新しいローカルターミナルは動き続けます。リポジトリを開き直すと戻れます。", "저장소 탭을 닫거나 lazygitGo를 종료 또는 업데이트해도 새 로컬 터미널은 계속 실행됩니다. 저장소를 다시 열면 돌아갈 수 있습니다.", "Los nuevos terminales locales siguen activos al cerrar la pestaña de su repositorio y al salir de lazygitGo o actualizarlo. Vuelve a abrir el repositorio para recuperarlos.", "Les nouveaux terminaux locaux restent actifs quand vous fermez l’onglet de leur dépôt et quand lazygitGo se ferme ou se met à jour. Rouvrez le dépôt pour les retrouver."},
		"End all background terminals":                        {"结束所有后台终端", "結束所有背景終端機", "すべてのバックグラウンドターミナルを終了", "모든 백그라운드 터미널 종료", "Terminar todos los terminales en segundo plano", "Arrêter tous les terminaux en arrière-plan"},
		"Background terminals to end: %d":                     {"将结束的后台终端：%d", "將結束的背景終端機：%d", "終了するバックグラウンドターミナル：%d", "종료할 백그라운드 터미널: %d", "Terminales en segundo plano que se terminarán: %d", "Terminaux en arrière-plan à arrêter : %d"},
		"End all":                                             {"全部结束", "全部結束", "すべて終了", "모두 종료", "Terminar todos", "Tout arrêter"},
		"No terminal is running in the background":            {"没有终端在后台运行", "沒有終端機在背景執行", "バックグラウンドで実行中のターミナルはありません", "백그라운드에서 실행 중인 터미널이 없습니다", "No hay ningún terminal en segundo plano", "Aucun terminal n’est actif en arrière-plan"},
		"The connection to the background terminal was lost.": {"与后台终端的连接已断开。", "與背景終端機的連線已中斷。", "バックグラウンドターミナルとの接続が切断されました。", "백그라운드 터미널과의 연결이 끊어졌습니다.", "Se perdió la conexión con el terminal en segundo plano.", "La connexion avec le terminal en arrière-plan a été perdue."},
		"This terminal will not stay in the background":       {"此终端无法在后台保留", "此終端機無法在背景保留", "このターミナルはバックグラウンドに残りません", "이 터미널은 백그라운드에 유지되지 않습니다", "Este terminal no seguirá en segundo plano", "Ce terminal ne restera pas en arrière-plan"},
		"Terminals": {"终端", "終端機", "ターミナル", "터미널", "Terminales", "Terminaux"},
		"Terminals — the terminals of every repository":    {"终端 — 所有仓库的终端", "終端機 — 所有儲存庫的終端機", "ターミナル — すべてのリポジトリのターミナル", "터미널 — 모든 저장소의 터미널", "Terminales: los terminales de todos los repositorios", "Terminaux — les terminaux de tous les dépôts"},
		"See and manage the terminals of every repository": {"查看和管理所有仓库的终端", "檢視和管理所有儲存庫的終端機", "すべてのリポジトリのターミナルを表示・管理", "모든 저장소의 터미널 보기 및 관리", "Ver y gestionar los terminales de todos los repositorios", "Voir et gérer les terminaux de tous les dépôts"},
		"Open Terminals":                         {"打开终端页", "開啟終端機頁面", "ターミナルページを開く", "터미널 페이지 열기", "Abrir Terminales", "Ouvrir Terminaux"},
		"Terminals by repository":                {"按仓库列出的终端", "依儲存庫列出的終端機", "リポジトリ別のターミナル", "저장소별 터미널", "Terminales por repositorio", "Terminaux par dépôt"},
		"Show terminals of":                      {"显示终端：", "顯示終端機：", "ターミナルを表示:", "터미널 표시:", "Mostrar los terminales de", "Afficher les terminaux de"},
		"Open repository":                        {"打开仓库", "開啟儲存庫", "リポジトリを開く", "저장소 열기", "Abrir repositorio", "Ouvrir le dépôt"},
		"Go to repository":                       {"转到仓库", "前往儲存庫", "リポジトリへ移動", "저장소로 이동", "Ir al repositorio", "Aller au dépôt"},
		"General":                                {"通用", "一般", "全般", "일반", "General", "Général"},
		"Workspaces":                             {"工作区", "工作區", "ワークスペース", "작업 공간", "Espacios de trabajo", "Espaces de travail"},
		"New workspace":                          {"新建工作区", "新增工作區", "新しいワークスペース", "새 작업 공간", "Nuevo espacio de trabajo", "Nouvel espace de travail"},
		"New workspace in the folder on show":    {"在当前显示的文件夹中新建工作区", "在目前顯示的資料夾中新增工作區", "表示中のフォルダーに新しいワークスペースを作成", "표시 중인 폴더에 새 작업 공간 만들기", "Nuevo espacio de trabajo en la carpeta que se muestra", "Nouvel espace de travail dans le dossier affiché"},
		"Rename workspace":                       {"重命名工作区", "重新命名工作區", "ワークスペースの名前を変更", "작업 공간 이름 바꾸기", "Renombrar espacio de trabajo", "Renommer l’espace de travail"},
		"Close workspace":                        {"关闭工作区", "關閉工作區", "ワークスペースを閉じる", "작업 공간 닫기", "Cerrar espacio de trabajo", "Fermer l’espace de travail"},
		"Terminal settings":                      {"终端设置", "終端機設定", "ターミナルの設定", "터미널 설정", "Ajustes del terminal", "Réglages du terminal"},
		"Workspace name":                         {"工作区名称", "工作區名稱", "ワークスペース名", "작업 공간 이름", "Nombre del espacio de trabajo", "Nom de l’espace de travail"},
		"Give this workspace a name of its own.": {"给这个工作区起一个名字。", "為這個工作區取一個名稱。", "このワークスペースに名前を付けます。", "이 작업 공간에 이름을 지정합니다.", "Ponle un nombre propio a este espacio de trabajo.", "Donnez un nom à cet espace de travail."},
		"This only changes the name on this page; the terminals and their folders are unchanged.": {"这只改变本页中的名称，终端和所在文件夹不变。", "這只會變更本頁中的名稱，終端機和所在資料夾不變。", "このページでの名前だけが変わります。ターミナルとフォルダーは変わりません。", "이 페이지의 이름만 바뀌며 터미널과 폴더는 그대로입니다.", "Solo cambia el nombre en esta página; los terminales y sus carpetas no cambian.", "Seul le nom sur cette page change ; les terminaux et leurs dossiers restent inchangés."},
		"without a repository": {"不属于任何仓库", "不屬於任何儲存庫", "リポジトリなし", "저장소 없음", "sin repositorio", "sans dépôt"},
		"Agents":               {"Agent", "Agent", "エージェント", "에이전트", "Agentes", "Agents"},
		"Go to agent":          {"转到 Agent：", "前往 Agent：", "エージェントへ移動:", "에이전트로 이동:", "Ir al agente", "Aller à l’agent"},
		"Coding agents that run in these terminals show up here.": {"在这些终端中运行的编程 Agent 会显示在这里。", "在這些終端機中執行的程式設計 Agent 會顯示在這裡。", "これらのターミナルで動いているコーディングエージェントがここに表示されます。", "이 터미널에서 실행 중인 코딩 에이전트가 여기에 표시됩니다.", "Aquí aparecen los agentes de programación que se ejecutan en estos terminales.", "Les agents de programmation actifs dans ces terminaux s’affichent ici."},
		"Expand the list":            {"展开列表", "展開清單", "一覧を展開", "목록 펼치기", "Expandir la lista", "Développer la liste"},
		"Move terminal":              {"移动终端", "移動終端機", "ターミナルを移動", "터미널 이동", "Mover terminal", "Déplacer le terminal"},
		"Drag to move this terminal": {"拖动可移动此终端", "拖曳可移動此終端機", "ドラッグしてこのターミナルを移動", "끌어서 이 터미널 이동", "Arrastra para mover este terminal", "Faites glisser pour déplacer ce terminal"},
		"Move to a new tab":          {"移到新标签页", "移到新分頁", "新しいタブへ移動", "새 탭으로 이동", "Mover a una pestaña nueva", "Déplacer vers un nouvel onglet"},
		"Other coding agents":        {"其他编程 Agent", "其他程式設計 Agent", "その他のコーディングエージェント", "기타 코딩 에이전트", "Otros agentes de programación", "Autres agents de programmation"},
		"Programs to list as agents besides those lazygitGo knows, by name, with commas between them": {"除 lazygitGo 已认识的之外，还要当作 Agent 的程序名，用逗号分隔", "除 lazygitGo 已認識的之外，還要視為 Agent 的程式名稱，以逗號分隔", "lazygitGo が知っているもの以外にエージェントとして扱うプログラム名（コンマ区切り）", "lazygitGo가 아는 것 외에 에이전트로 표시할 프로그램 이름(쉼표로 구분)", "Programas que se muestran como agentes además de los que lazygitGo conoce, por nombre y separados por comas", "Programmes à afficher comme agents en plus de ceux que lazygitGo connaît, par nom, séparés par des virgules"},
		"Group by state":        {"按状态分组", "依狀態分組", "状態別に表示", "상태별로 묶기", "Agrupar por estado", "Grouper par état"},
		"Group by workspace":    {"按工作区分组", "依工作區分組", "ワークスペース別に表示", "작업 공간별로 묶기", "Agrupar por espacio de trabajo", "Grouper par espace de travail"},
		"Terminal transparency": {"终端透明度", "終端機透明度", "ターミナルの透明度", "터미널 투명도", "Transparencia del terminal", "Transparence du terminal"},
		"How much of the background image or effect shows through the terminals. Choose one in Appearance. The Terminals page then shows the Home image by itself; open repositories do only with that turned on there.": {"背景图片或特效透过终端显示的程度。请先在“外观”中选择背景。之后“终端”页面会自动显示主页图片；已打开的仓库只有在那里开启后才显示。", "背景圖片或特效透過終端機顯示的程度。請先在「外觀」中選擇背景。之後「終端機」頁面會自動顯示首頁圖片；已開啟的儲存庫只有在那裡開啟後才顯示。", "背景画像やエフェクトがターミナルに透けて見える度合い。外観で選択してください。ターミナルのページにはホームの画像が自動で表示されます。開いているリポジトリでは、そこで有効にした場合だけ表示されます。", "배경 이미지나 효과가 터미널에 비치는 정도입니다. 모양에서 선택하세요. 터미널 페이지에는 홈 이미지가 자동으로 표시되며, 열린 저장소에는 그곳에서 켠 경우에만 표시됩니다.", "Cuánto se ve la imagen o el efecto de fondo a través de los terminales. Elígelos en Apariencia. La página Terminales muestra entonces la imagen de Inicio por sí sola; los repositorios abiertos, solo si se activa allí.", "Visibilité de l’image ou de l’effet d’arrière-plan à travers les terminaux. Choisissez-les dans Apparence. La page Terminaux affiche alors d’elle-même l’image d’accueil ; les dépôts ouverts, seulement si l’option y est activée."},
		"Sounds": {"声音", "聲音", "サウンド", "소리", "Sonidos", "Sons"},
		"Heard also when system notifications are off": {"即使系统通知已关闭也会播放", "即使系統通知已關閉也會播放", "システム通知がオフでも再生されます", "시스템 알림이 꺼져 있어도 재생됩니다", "Se oyen aunque las notificaciones del sistema estén desactivadas", "Émis même si les notifications système sont désactivées"},
		"Play sounds": {"播放声音", "播放聲音", "サウンドを再生", "소리 재생", "Reproducir sonidos", "Émettre des sons"},
		"When an agent needs you or finishes while you are not looking at its terminal": {"当你没有在看某个 Agent 的终端，而它需要你或已完成时", "當您沒有在看某個 Agent 的終端機，而它需要您或已完成時", "ターミナルを見ていない間にエージェントが対応を求めたとき、または完了したとき", "터미널을 보고 있지 않을 때 에이전트가 응답을 필요로 하거나 작업을 마치면", "Cuando un agente te necesita o termina mientras no miras su terminal", "Quand un agent a besoin de vous ou termine alors que vous ne regardez pas son terminal"},
		"An agent needs you": {"Agent 需要你", "Agent 需要您", "エージェントが対応を求めています", "에이전트가 응답을 기다림", "Un agente te necesita", "Un agent a besoin de vous"},
		"An agent finished":  {"Agent 已完成", "Agent 已完成", "エージェントが完了しました", "에이전트가 작업을 마침", "Un agente ha terminado", "Un agent a terminé"},
		"Play":               {"试听", "試聽", "再生", "재생", "Reproducir", "Écouter"},
		"Program names":      {"程序名", "程式名稱", "プログラム名", "프로그램 이름", "Nombres de programas", "Noms de programmes"},
		"Says so in the app when something was copied, in a terminal or anywhere else": {"在终端或其他地方复制成功后，在应用内提示", "在終端機或其他地方複製成功後，在應用程式內提示", "ターミナルやその他の場所でコピーしたときに、アプリ内で知らせます", "터미널이나 다른 곳에서 복사하면 앱 안에서 알려 줍니다", "Avisa en la aplicación cuando se copia algo, en un terminal o en cualquier otro lugar", "Signale dans l’application qu’un élément a été copié, dans un terminal ou ailleurs"},
		"%d characters":                   {"%d 个字符", "%d 個字元", "%d 文字", "%d자", "%d caracteres", "%d caractères"},
		"Notify when something is copied": {"复制成功时通知", "複製成功時通知", "コピーしたときに通知する", "복사하면 알림", "Avisar cuando se copia algo", "Signaler les copies"},
		"Close tab. Your terminals keep running in the background, also after you quit lazygitGo.": {"关闭标签页。终端会继续在后台运行，退出 lazygitGo 后也不会停止。", "關閉分頁。終端機會繼續在背景執行，結束 lazygitGo 後也不會停止。", "タブを閉じます。ターミナルは、lazygitGo を終了した後もバックグラウンドで動き続けます。", "탭을 닫습니다. 터미널은 lazygitGo를 종료한 뒤에도 백그라운드에서 계속 실행됩니다.", "Cerrar pestaña. Los terminales siguen en segundo plano, también después de salir de lazygitGo.", "Fermer l’onglet. Les terminaux continuent en arrière-plan, même après avoir quitté lazygitGo."},
		"Close tab. Your terminals keep running in the background until you quit lazygitGo.":       {"关闭标签页。终端会继续在后台运行，直到你退出 lazygitGo。", "關閉分頁。終端機會繼續在背景執行，直到您結束 lazygitGo。", "タブを閉じます。ターミナルは、lazygitGo を終了するまでバックグラウンドで動き続けます。", "탭을 닫습니다. 터미널은 lazygitGo를 종료할 때까지 백그라운드에서 계속 실행됩니다.", "Cerrar pestaña. Los terminales siguen en segundo plano hasta que salgas de lazygitGo.", "Fermer l’onglet. Les terminaux continuent en arrière-plan jusqu’à ce que vous quittiez lazygitGo."},
		"Could not paste the image": {"无法粘贴图片", "無法貼上圖片", "画像を貼り付けられませんでした", "이미지를 붙여넣을 수 없습니다", "No se pudo pegar la imagen", "Impossible de coller l’image"},
		"More terminal actions":     {"更多终端操作", "更多終端機操作", "その他のターミナル操作", "추가 터미널 작업", "Más acciones del terminal", "Autres actions du terminal"},
		"Terminals in use":          {"终端仍在使用", "終端機仍在使用", "使用中のターミナル", "사용 중인 터미널", "Terminales en uso", "Terminaux en cours d’utilisation"},
		"Closing stops what they run, and unsaved work in them is lost. Repositories: %s": {"关闭会中断其中正在运行的命令，未保存的内容会丢失。所在仓库：%s", "關閉會中斷其中正在執行的命令，未儲存的內容會遺失。所在儲存庫：%s", "閉じると実行中のコマンドは停止し、保存していない作業は失われます。リポジトリ：%s", "닫으면 실행 중인 명령이 중지되고 저장하지 않은 작업이 사라집니다. 저장소: %s", "Al cerrar se detiene lo que ejecutan y se pierde el trabajo sin guardar. Repositorios: %s", "La fermeture arrête ce qu’ils exécutent et le travail non enregistré est perdu. Dépôts : %s"},
	}
}

func addTerminalCloseWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range terminalCloseTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addTerminalCloseWords) }
