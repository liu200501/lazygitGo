package i18n

// What the agents in terminals do, and the Terminal page of the settings. Each
// row is Simplified Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func terminalAgentTranslations() map[string][6]string {
	return map[string][6]string{
		"Fade the splits you are not in":                                     {"淡化未使用的分屏", "淡化未使用的分割", "使用していない分割を薄く表示", "사용하지 않는 분할을 흐리게 표시", "Atenuar las divisiones que no usas", "Estomper les volets inactifs"},
		"In a tab with splits, the terminals without the keyboard are paler": {"标签页分屏时，没有键盘焦点的终端颜色会变淡", "分頁有分割時，沒有鍵盤焦點的終端機會變淡", "分割したタブで、キーボード入力を受けていないターミナルを薄く表示します", "분할된 탭에서 키보드 입력을 받지 않는 터미널을 흐리게 표시합니다", "En una pestaña dividida, los terminales sin el foco del teclado se ven más tenues", "Dans un onglet divisé, les terminaux sans le clavier sont plus pâles"},
		"Go to a terminal tab by its number":                                 {"按编号转到终端标签页", "依編號前往終端機分頁", "番号でターミナルタブへ移動", "번호로 터미널 탭으로 이동", "Ir a una pestaña de terminal por su número", "Aller à un onglet de terminal par son numéro"},
		"Go to a workspace by its number":                                    {"按编号转到工作区", "依編號前往工作區", "番号でワークスペースへ移動", "번호로 작업 공간으로 이동", "Ir a un espacio de trabajo por su número", "Aller à un espace de travail par son numéro"},
		"Sub-agent":                                                          {"子 Agent", "子 Agent", "サブエージェント", "하위 에이전트", "Subagente", "Sous-agent"},
		"Started by %s":                                                      {"由 %s 启动", "由 %s 啟動", "%s が起動", "%s에서 시작함", "Iniciado por %s", "Lancé par %s"},
		"Show the sub-agents of %s":                                          {"显示 %s 的子 Agent", "顯示 %s 的子 Agent", "%s のサブエージェントを表示", "%s의 하위 에이전트 표시", "Mostrar los subagentes de %s", "Afficher les sous-agents de %s"},
		"Hide the sub-agents of %s":                                          {"隐藏 %s 的子 Agent", "隱藏 %s 的子 Agent", "%s のサブエージェントを隠す", "%s의 하위 에이전트 숨기기", "Ocultar los subagentes de %s", "Masquer les sous-agents de %s"},
		"Go to its terminal":                                                 {"转到它的终端", "前往它的終端機", "このターミナルへ移動", "해당 터미널로 이동", "Ir a su terminal", "Aller à son terminal"},
		"Close the preview of the terminal":                                  {"关闭终端预览", "關閉終端機預覽", "ターミナルのプレビューを閉じる", "터미널 미리 보기 닫기", "Cerrar la vista previa del terminal", "Fermer l’aperçu du terminal"},
		"Needs you":                                                          {"需要你处理", "需要你處理", "対応が必要", "확인 필요", "Te necesita", "Attend votre réponse"},
		"Idle":                                                               {"空闲", "閒置", "待機中", "대기 중", "Inactivo", "Inactif"},
		"%s needs you":                                                       {"%s 需要你处理", "%s 需要你處理", "%s が対応を待っています", "%s에서 확인이 필요합니다", "%s te necesita", "%s attend votre réponse"},
		"%s is done":                                                         {"%s 已完成", "%s 已完成", "%s が完了しました", "%s 작업이 완료되었습니다", "%s ha terminado", "%s a terminé"},
		"Go to a terminal or agent":                                          {"转到终端或 Agent", "前往終端機或 Agent", "ターミナルまたはエージェントへ移動", "터미널 또는 에이전트로 이동", "Ir a un terminal o agente", "Aller à un terminal ou un agent"},
		"Search the terminals of every repository, and the agents in them": {"搜索所有仓库的终端及其中的 Agent", "搜尋所有儲存庫的終端機及其中的 Agent", "すべてのリポジトリのターミナルとエージェントを検索", "모든 저장소의 터미널과 그 안의 에이전트 검색", "Buscar los terminales de todos los repositorios y sus agentes", "Rechercher les terminaux de tous les dépôts et leurs agents"},
		"Go to a terminal of any repository, or to the agent in it.":       {"转到任一仓库的终端，或其中的 Agent。", "前往任一儲存庫的終端機，或其中的 Agent。", "任意のリポジトリのターミナル、またはその中のエージェントへ移動します。", "모든 저장소의 터미널 또는 그 안의 에이전트로 이동합니다.", "Ve a un terminal de cualquier repositorio o al agente que contiene.", "Aller à un terminal de n’importe quel dépôt, ou à l’agent qui s’y trouve."},
		"No terminals are open.":                     {"没有打开的终端。", "沒有開啟的終端機。", "開いているターミナルはありません。", "열린 터미널이 없습니다.", "No hay terminales abiertos.", "Aucun terminal n’est ouvert."},
		"Move to the terminal split on the left":     {"转到左侧的终端分屏", "前往左側的終端機分割", "左の分割ターミナルへ移動", "왼쪽 터미널 분할로 이동", "Ir a la división de terminal de la izquierda", "Aller au terminal divisé à gauche"},
		"Move to the terminal split on the right":    {"转到右侧的终端分屏", "前往右側的終端機分割", "右の分割ターミナルへ移動", "오른쪽 터미널 분할로 이동", "Ir a la división de terminal de la derecha", "Aller au terminal divisé à droite"},
		"Move to the terminal split above":           {"转到上方的终端分屏", "前往上方的終端機分割", "上の分割ターミナルへ移動", "위쪽 터미널 분할로 이동", "Ir a la división de terminal de arriba", "Aller au terminal divisé au-dessus"},
		"Move to the terminal split below":           {"转到下方的终端分屏", "前往下方的終端機分割", "下の分割ターミナルへ移動", "아래쪽 터미널 분할로 이동", "Ir a la división de terminal de abajo", "Aller au terminal divisé en dessous"},
		"Move the split's divider left":              {"将分屏分隔线左移", "將分割線左移", "分割線を左へ動かす", "분할선을 왼쪽으로 이동", "Mover el divisor a la izquierda", "Déplacer le séparateur vers la gauche"},
		"Move the split's divider right":             {"将分屏分隔线右移", "將分割線右移", "分割線を右へ動かす", "분할선을 오른쪽으로 이동", "Mover el divisor a la derecha", "Déplacer le séparateur vers la droite"},
		"Move the split's divider up":                {"将分屏分隔线上移", "將分割線上移", "分割線を上へ動かす", "분할선을 위로 이동", "Mover el divisor hacia arriba", "Déplacer le séparateur vers le haut"},
		"Move the split's divider down":              {"将分屏分隔线下移", "將分割線下移", "分割線を下へ動かす", "분할선을 아래로 이동", "Mover el divisor hacia abajo", "Déplacer le séparateur vers le bas"},
		"Swap the terminal with the split before it": {"与前一个终端分屏交换位置", "與前一個終端機分割交換位置", "前の分割ターミナルと入れ替える", "이전 터미널 분할과 자리 바꾸기", "Intercambiar con la división de terminal anterior", "Échanger avec le terminal divisé précédent"},
		"Swap the terminal with the split after it":  {"与后一个终端分屏交换位置", "與後一個終端機分割交換位置", "次の分割ターミナルと入れ替える", "다음 터미널 분할과 자리 바꾸기", "Intercambiar con la división de terminal siguiente", "Échanger avec le terminal divisé suivant"},
		"Tab %d":                          {"标签页 %d", "分頁 %d", "タブ %d", "탭 %d", "Pestaña %d", "Onglet %d"},
		"Split %d":                        {"分屏 %d", "分割 %d", "分割 %d", "분할 %d", "División %d", "Volet %d"},
		"Go to the next terminal tab":     {"转到下一个终端标签页", "前往下一個終端機分頁", "次のターミナルタブへ移動", "다음 터미널 탭으로 이동", "Ir a la pestaña de terminal siguiente", "Aller à l’onglet de terminal suivant"},
		"Go to the previous terminal tab": {"转到上一个终端标签页", "前往上一個終端機分頁", "前のターミナルタブへ移動", "이전 터미널 탭으로 이동", "Ir a la pestaña de terminal anterior", "Aller à l’onglet de terminal précédent"},
		"Change the places of two splits of the tab":              {"交换标签页中两个分屏的位置", "交換分頁中兩個分割的位置", "タブ内の 2 つの分割の位置を入れ替えます", "탭에 있는 두 분할의 자리를 바꿉니다", "Cambia de sitio dos divisiones de la pestaña", "Échange la place de deux terminaux divisés de l’onglet"},
		"Split the terminal first":                                {"请先拆分终端", "請先分割終端機", "先にターミナルを分割してください", "먼저 터미널을 분할하세요", "Primero divide el terminal", "Divisez d’abord le terminal"},
		"Copy and paste":                                          {"复制与粘贴", "複製與貼上", "コピーと貼り付け", "복사 및 붙여넣기", "Copiar y pegar", "Copier et coller"},
		"What the mouse does in a terminal":                       {"鼠标在终端中的行为", "滑鼠在終端機中的行為", "ターミナルでのマウスの動作", "터미널에서 마우스가 하는 일", "Qué hace el ratón en un terminal", "Ce que fait la souris dans un terminal"},
		"Copy on select":                                          {"选中即复制", "選取即複製", "選択時にコピー", "선택하면 복사", "Copiar al seleccionar", "Copier à la sélection"},
		"Selecting text in a terminal copies it to the clipboard": {"在终端中选中文本后自动复制到剪贴板", "在終端機中選取文字後自動複製到剪貼簿", "ターミナルでテキストを選択するとクリップボードにコピーします", "터미널에서 텍스트를 선택하면 클립보드에 복사합니다", "Al seleccionar texto en un terminal se copia al portapapeles", "Le texte sélectionné dans un terminal est copié dans le presse-papiers"},
		"Copy or paste with a right click":                        {"右键复制或粘贴", "按右鍵複製或貼上", "右クリックでコピーまたは貼り付け", "오른쪽 클릭으로 복사 또는 붙여넣기", "Copiar o pegar con el botón derecho", "Copier ou coller avec un clic droit"},
		"A right click copies the selection, or pastes when nothing is selected, instead of opening the menu": {"右键单击会复制选中的内容；没有选中内容时则粘贴，不再打开菜单", "按右鍵會複製選取的內容；沒有選取內容時則貼上，不再開啟選單", "右クリックでメニューを開く代わりに、選択範囲をコピーし、選択がなければ貼り付けます", "오른쪽 클릭 시 메뉴를 여는 대신 선택 영역을 복사하고, 선택한 내용이 없으면 붙여넣습니다", "El botón derecho copia la selección, o pega si no hay nada seleccionado, en lugar de abrir el menú", "Un clic droit copie la sélection, ou colle si rien n’est sélectionné, au lieu d’ouvrir le menu"},
		"Keep and restore": {"保留与恢复", "保留與還原", "保持と復元", "유지 및 복원", "Conservar y restaurar", "Conserver et restaurer"},
		"What happens to terminals when a repository or lazygitGo closes": {"关闭仓库或 lazygitGo 时如何处理终端", "關閉儲存庫或 lazygitGo 時如何處理終端機", "リポジトリや lazygitGo を閉じたときのターミナルの扱い", "저장소나 lazygitGo를 닫을 때 터미널 처리 방식", "Qué ocurre con los terminales al cerrar un repositorio o lazygitGo", "Ce que deviennent les terminaux quand un dépôt ou lazygitGo se ferme"},
		"Restore terminals that have ended":                               {"恢复已结束的终端", "還原已結束的終端機", "終了したターミナルを復元", "종료된 터미널 복원", "Restaurar los terminales que han terminado", "Restaurer les terminaux terminés"},
		"When you open a repository again, also after the computer restarted, its terminal tabs, splits, names and folders come back with new shells. What ran in them does not.": {"再次打开仓库时（包括电脑重启之后），终端的标签页、分屏、名称和所在文件夹会以新的 shell 恢复，但其中原来运行的程序不会恢复。", "再次開啟儲存庫時（包括電腦重新啟動之後），終端機的分頁、分割、名稱和所在資料夾會以新的 shell 還原，但其中原本執行的程式不會還原。", "リポジトリを開き直すと（コンピューターの再起動後も）、ターミナルのタブ、分割、名前、フォルダーが新しいシェルで戻ります。実行していたものは戻りません。", "저장소를 다시 열면(컴퓨터를 재시작한 뒤에도) 터미널 탭, 분할, 이름, 폴더가 새 셸로 돌아옵니다. 실행 중이던 프로그램은 돌아오지 않습니다.", "Al volver a abrir un repositorio, también tras reiniciar el equipo, sus pestañas de terminal, divisiones, nombres y carpetas vuelven con shells nuevos. Lo que se ejecutaba en ellos no vuelve.", "Quand vous rouvrez un dépôt, même après un redémarrage de l’ordinateur, ses onglets de terminal, divisions, noms et dossiers reviennent avec de nouveaux shells. Ce qui s’y exécutait ne revient pas."},
		"Start coding agents again": {"重新启动编程 Agent", "重新啟動程式設計 Agent", "コーディングエージェントを再び起動", "코딩 에이전트 다시 시작", "Volver a iniciar los agentes de código", "Relancer les agents de code"},
		"An agent that ran in a restored terminal is started again. Claude Code, Codex, OpenCode, Pi and Grok go on with the same conversation, and others once you install the hook below.": {"恢复的终端中如果运行过 Agent，会重新启动它。Claude Code、Codex、OpenCode、Pi 和 Grok 会继续原来的对话，其他 Agent 在下方安装钩子后也可以。", "還原的終端機中如果執行過 Agent，會重新啟動它。Claude Code、Codex、OpenCode、Pi 和 Grok 會繼續原本的對話，其他 Agent 在下方安裝鉤子後也可以。", "復元したターミナルで動いていたエージェントを再び起動します。Claude Code、Codex、OpenCode、Pi、Grok は同じ会話を続け、ほかのエージェントも下のフックをインストールすると続けられます。", "복원된 터미널에서 실행 중이던 에이전트를 다시 시작합니다. Claude Code, Codex, OpenCode, Pi, Grok은 같은 대화를 이어 가며, 다른 에이전트도 아래 훅을 설치하면 이어 갑니다.", "Se vuelve a iniciar el agente que se ejecutaba en un terminal restaurado. Claude Code, Codex, OpenCode, Pi y Grok retoman la misma conversación, y los demás cuando instalas el hook de abajo.", "L’agent qui s’exécutait dans un terminal restauré est relancé. Claude Code, Codex, OpenCode, Pi et Grok reprennent la même conversation, et les autres une fois le hook ci-dessous installé."},
		"Terminal notifications": {"终端通知", "終端機通知", "ターミナルの通知", "터미널 알림", "Notificaciones de los terminales", "Notifications des terminaux"},
		"Told in the system's notifications while you are not looking at the terminal. A click goes to it.": {"当你没有在看该终端时，通过系统通知提醒。点击通知即可转到该终端。", "當你沒有在看該終端機時，透過系統通知提醒。點擊通知即可前往該終端機。", "そのターミナルを見ていないときにシステム通知でお知らせします。クリックするとそこへ移動します。", "터미널을 보고 있지 않을 때 시스템 알림으로 알려 줍니다. 클릭하면 해당 터미널로 이동합니다.", "Avisos del sistema cuando no estás mirando el terminal. Un clic te lleva a él.", "Notifications du système quand vous ne regardez pas le terminal. Un clic vous y mène."},
		"System notifications are off. Turn them on in Behavior.":                                           {"系统通知已关闭，可在“行为”页中开启。", "系統通知已關閉，可在「行為」頁中開啟。", "システム通知はオフです。「動作」でオンにできます。", "시스템 알림이 꺼져 있습니다. ‘동작’에서 켜세요.", "Las notificaciones del sistema están desactivadas. Actívalas en Comportamiento.", "Les notifications du système sont désactivées. Activez-les dans Comportement."},
		"When an agent needs you":                          {"Agent 需要你处理时", "Agent 需要你處理時", "エージェントが対応を待っているとき", "에이전트가 확인을 기다릴 때", "Cuando un agente te necesita", "Quand un agent attend votre réponse"},
		"A coding agent asks a question or for permission": {"编程 Agent 提出问题或请求权限", "程式設計 Agent 提出問題或要求權限", "コーディングエージェントが質問または許可を求めています", "코딩 에이전트가 질문하거나 권한을 요청합니다", "Un agente de programación hace una pregunta o pide permiso", "Un agent de programmation pose une question ou demande une autorisation"},
		"When an agent is done":                            {"Agent 完成时", "Agent 完成時", "エージェントが完了したとき", "에이전트가 작업을 마쳤을 때", "Cuando un agente termina", "Quand un agent a terminé"},
		"A coding agent has finished its work":             {"编程 Agent 已完成工作", "程式設計 Agent 已完成工作", "コーディングエージェントが作業を終えました", "코딩 에이전트가 작업을 마쳤습니다", "Un agente de programación ha terminado su trabajo", "Un agent de programmation a fini son travail"},
		"When a long command finishes":                     {"耗时命令结束时", "耗時命令結束時", "時間のかかるコマンドが終わったとき", "오래 걸린 명령이 끝났을 때", "Cuando termina un comando largo", "Quand une longue commande se termine"},
		"A command in a local terminal that took over 10 seconds has ended while you were in another app": {"你在使用其他应用时，本地终端中运行超过 10 秒的命令已结束", "你在使用其他應用程式時，本機終端機中執行超過 10 秒的命令已結束", "別のアプリを使っている間に、ローカルターミナルで 10 秒を超えたコマンドが終わりました", "다른 앱을 사용하는 동안 로컬 터미널에서 10초 넘게 걸린 명령이 끝났습니다", "Un comando de más de 10 segundos en un terminal local terminó mientras estabas en otra aplicación", "Une commande de plus de 10 secondes dans un terminal local s’est terminée pendant que vous étiez dans une autre application"},
		"When a program in a terminal asks to":            {"终端中的程序请求通知时", "終端機中的程式要求通知時", "ターミナル内のプログラムが通知を求めたとき", "터미널의 프로그램이 알림을 요청할 때", "Cuando lo pide un programa de un terminal", "Quand un programme d’un terminal le demande"},
		"Notifications that programs send, also over SSH": {"程序自行发送的通知，也包括通过 SSH 发送的", "程式自行傳送的通知，也包括透過 SSH 傳送的", "プログラムが送る通知（SSH 経由も含む）", "프로그램이 보내는 알림(SSH를 통한 알림 포함)", "Notificaciones que envían los programas, también por SSH", "Notifications envoyées par les programmes, y compris via SSH"},
	}
}

func addTerminalAgentWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for _, rows := range [...]map[string][6]string{terminalAgentTranslations(), terminalKeepingTranslations()} {
			for english, translated := range rows {
				all[language][english] = translated[i]
			}
		}
	}
}

func init() { register(addTerminalAgentWords) }
