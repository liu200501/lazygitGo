package i18n

// What reviewers said, and palette commands for requests, checks, issues, opening a repository and the
// terminal. Each row is Simplified Chinese, Traditional Chinese, Japanese,
// Korean, Spanish, French.
func paletteRequestTranslations() map[string][6]string {
	return map[string][6]string{
		"Changes requested":                                 {"要求修改", "要求修改", "変更を要求", "변경 요청됨", "Cambios solicitados", "Modifications demandées"},
		"Merge pull request":                                {"合并拉取请求", "合併拉取請求", "プルリクエストをマージ", "풀 리퀘스트 병합", "Fusionar pull request", "Fusionner la pull request"},
		"Approve pull request":                              {"批准拉取请求", "核准拉取請求", "プルリクエストを承認", "풀 리퀘스트 승인", "Aprobar pull request", "Approuver la pull request"},
		"Mark pull request as ready":                        {"将拉取请求标记为就绪", "將拉取請求標記為就緒", "プルリクエストをレビュー可能にする", "풀 리퀘스트를 검토 준비 완료로 표시", "Marcar pull request como lista", "Marquer la pull request comme prête"},
		"Convert pull request to draft":                     {"将拉取请求转为草稿", "將拉取請求轉為草稿", "プルリクエストを下書きに変更", "풀 리퀘스트를 초안으로 전환", "Convertir pull request en borrador", "Convertir la pull request en brouillon"},
		"Close pull request":                                {"关闭拉取请求", "關閉拉取請求", "プルリクエストをクローズ", "풀 리퀘스트 닫기", "Cerrar pull request", "Fermer la pull request"},
		"Reopen pull request":                               {"重新打开拉取请求", "重新開啟拉取請求", "プルリクエストを再オープン", "풀 리퀘스트 다시 열기", "Reabrir pull request", "Rouvrir la pull request"},
		"View CI log":                                       {"查看 CI 日志", "檢視 CI 日誌", "CI ログを表示", "CI 로그 보기", "Ver registro de CI", "Voir le journal CI"},
		"Merge the chosen request, after choosing how":      {"选择合并方式后，合并选中的请求", "選擇合併方式後，合併選取的請求", "方法を選んでから、選択中のリクエストをマージします", "방식을 고른 뒤 선택한 요청을 병합합니다", "Fusiona la solicitud elegida tras escoger el método", "Fusionne la demande choisie après le choix de la méthode"},
		"Approve the chosen request, after a confirmation":  {"确认后批准选中的请求", "確認後核准選取的請求", "確認のうえ、選択中のリクエストを承認します", "확인 후 선택한 요청을 승인합니다", "Aprueba la solicitud elegida tras confirmarlo", "Approuve la demande choisie après confirmation"},
		"Take the chosen request out of draft":              {"让选中的请求不再是草稿", "讓選取的請求不再是草稿", "選択中のリクエストの下書き状態を解除します", "선택한 요청의 초안 상태를 해제합니다", "Quita el estado de borrador de la solicitud elegida", "Retire l’état de brouillon de la demande choisie"},
		"Keep the chosen request from being merged for now": {"暂时不让选中的请求被合并", "暫時不讓選取的請求被合併", "選択中のリクエストを当面マージできないようにします", "선택한 요청이 당분간 병합되지 않게 합니다", "Evita por ahora que se fusione la solicitud elegida", "Empêche pour l’instant la fusion de la demande choisie"},
		"Close the chosen request without merging it":       {"关闭选中的请求，不合并", "關閉選取的請求，不合併", "選択中のリクエストをマージせずにクローズします", "선택한 요청을 병합하지 않고 닫습니다", "Cierra la solicitud elegida sin fusionarla", "Ferme la demande choisie sans la fusionner"},
		"Open the chosen request again":                     {"重新打开选中的请求", "重新開啟選取的請求", "選択中のリクエストを再オープンします", "선택한 요청을 다시 엽니다", "Vuelve a abrir la solicitud elegida", "Rouvre la demande choisie"},
		"Show the log of the chosen request's first failed check, or of its first one": {"显示选中请求里第一个失败检查的日志；没有失败时显示第一个检查的日志", "顯示選取請求中第一個失敗檢查的日誌；沒有失敗時顯示第一個檢查的日誌", "選択中のリクエストで最初に失敗したチェックのログを表示します。失敗がなければ最初のチェックのログです", "선택한 요청에서 처음 실패한 검사의 로그를 표시합니다. 실패가 없으면 첫 번째 검사의 로그입니다", "Muestra el registro de la primera comprobación fallida de la solicitud elegida o, si no hay, de la primera", "Affiche le journal de la première vérification échouée de la demande choisie, ou à défaut de la première"},
		"Your approval is posted to the server.":                                       {"你的批准会提交到服务器。", "你的核准會送出到伺服器。", "承認はサーバーに送信されます。", "승인이 서버에 게시됩니다.", "Tu aprobación se publica en el servidor.", "Votre approbation est publiée sur le serveur."},
		"Open the Pull Request page first":                                             {"请先打开拉取请求页面", "請先開啟拉取請求頁面", "先にプルリクエストページを開いてください", "먼저 풀 리퀘스트 페이지를 여세요", "Abre primero la página de pull requests", "Ouvrez d’abord la page des pull requests"},
		"Open the Issues page first":                                                   {"请先打开议题页面", "請先開啟議題頁面", "先に課題ページを開いてください", "먼저 이슈 페이지를 여세요", "Abre primero la página de incidencias", "Ouvrez d’abord la page des tickets"},
		"Open Issues":                                                                  {"打开议题", "開啟議題", "課題を開く", "이슈 열기", "Abrir incidencias", "Ouvrir les tickets"},
		"Choose a request first":                                                       {"请先选择一个请求", "請先選擇一個請求", "先にリクエストを選択してください", "먼저 요청을 선택하세요", "Elige primero una solicitud", "Choisissez d’abord une demande"},
		"Wait for the request to load":                                                 {"请等待请求加载完成", "請等待請求載入完成", "リクエストの読み込みが終わるまでお待ちください", "요청을 불러올 때까지 기다리세요", "Espera a que se cargue la solicitud", "Attendez le chargement de la demande"},
		"Wait for the issues to load":                                                  {"请等待议题加载完成", "請等待議題載入完成", "課題の読み込みが終わるまでお待ちください", "이슈를 불러올 때까지 기다리세요", "Espera a que se carguen las incidencias", "Attendez le chargement des tickets"},
		"Issues cannot be written here":                                                {"无法在这里新建或修改议题", "無法在這裡新增或修改議題", "ここでは課題を書き込めません", "여기에서는 이슈를 작성할 수 없습니다", "Aquí no se pueden escribir incidencias", "Les tickets ne peuvent pas être modifiés ici"},
		"This is not available for the chosen request":                                 {"选中的请求不能执行此操作", "選取的請求無法執行此操作", "選択中のリクエストではこの操作を使えません", "선택한 요청에는 사용할 수 없습니다", "No está disponible para la solicitud elegida", "Indisponible pour la demande choisie"},
		"No check of the chosen request can be re-run":                                 {"选中的请求没有可以重跑的检查", "選取的請求沒有可以重新執行的檢查", "選択中のリクエストに再実行できるチェックはありません", "선택한 요청에 다시 실행할 수 있는 검사가 없습니다", "Ninguna comprobación de la solicitud elegida se puede repetir", "Aucune vérification de la demande choisie ne peut être relancée"},
		"No check of the chosen request has a log to read":                             {"选中的请求没有可查看日志的检查", "選取的請求沒有可檢視日誌的檢查", "選択中のリクエストにログを読めるチェックはありません", "선택한 요청에 로그를 볼 수 있는 검사가 없습니다", "Ninguna comprobación de la solicitud elegida tiene un registro legible", "Aucune vérification de la demande choisie n’a de journal lisible"},
		"Only a Gerrit project takes changes this way":                                 {"只有 Gerrit 项目支持这种推送", "只有 Gerrit 專案支援這種推送", "この方法で変更を送れるのは Gerrit プロジェクトだけです", "Gerrit 프로젝트에서만 이 방식으로 변경을 보낼 수 있습니다", "Solo un proyecto de Gerrit recibe cambios así", "Seul un projet Gerrit accepte les modifications ainsi"},
		"Use Push for review in a Gerrit project":                                      {"Gerrit 项目请使用“推送以供评审”", "Gerrit 專案請使用「推送以供審查」", "Gerrit プロジェクトでは「レビュー用にプッシュ」を使ってください", "Gerrit 프로젝트에서는 ‘리뷰용으로 푸시’를 사용하세요", "En un proyecto de Gerrit, usa «Enviar a revisión»", "Dans un projet Gerrit, utilisez « Pousser pour revue »"},
		"Open a repository over SSH or in a container":                                 {"打开 SSH 或容器里的仓库", "開啟 SSH 或容器中的儲存庫", "SSH またはコンテナー内のリポジトリを開く", "SSH 또는 컨테이너의 저장소 열기", "Abrir un repositorio por SSH o en un contenedor", "Ouvrir un dépôt via SSH ou dans un conteneur"},
		"Choose a repository or folder on this computer":                               {"选择这台电脑上的仓库或文件夹", "選擇這台電腦上的儲存庫或資料夾", "このコンピューターのリポジトリまたはフォルダーを選びます", "이 컴퓨터의 저장소나 폴더를 선택합니다", "Elige un repositorio o una carpeta de este equipo", "Choisissez un dépôt ou un dossier de cet ordinateur"},
		"Maximize or restore the terminal":                                             {"最大化或还原终端", "最大化或還原終端機", "ターミナルを最大化または元に戻す", "터미널 최대화 또는 복원", "Maximizar o restaurar el terminal", "Agrandir ou restaurer le terminal"},
		"Give the terminal panel the whole page, or its old size back":                 {"让终端面板占满页面，或恢复原来的大小", "讓終端機面板占滿頁面，或恢復原來的大小", "ターミナルパネルをページ全体に広げるか、元の大きさに戻します", "터미널 패널을 페이지 전체로 넓히거나 원래 크기로 되돌립니다", "Da al panel del terminal toda la página o le devuelve su tamaño", "Donne toute la page au panneau du terminal, ou lui rend sa taille"},
		"End every shell of this repository":                                           {"结束此仓库的所有 shell", "結束此儲存庫的所有 shell", "このリポジトリのシェルをすべて終了します", "이 저장소의 모든 셸을 종료합니다", "Termina todos los shells de este repositorio", "Termine tous les shells de ce dépôt"},
		"Open the terminal panel first":                                                {"请先打开终端面板", "請先開啟終端機面板", "先にターミナルパネルを開いてください", "먼저 터미널 패널을 여세요", "Abre primero el panel del terminal", "Ouvrez d’abord le panneau du terminal"},
	}
}

func addPaletteRequestsWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range paletteRequestTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addPaletteRequestsWords) }
