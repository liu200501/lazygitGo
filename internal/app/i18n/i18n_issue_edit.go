package i18n

// Choosing the labels, assignees and milestone of an issue. The columns are
// zh-Hans, zh-Hant, ja, es, fr and ko.
func addIssueEditWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Choose labels":       {"选择标签", "選擇標籤", "ラベルを選択", "Elegir etiquetas", "Choisir les étiquettes", "라벨 선택"},
		"Choose assignees":    {"选择经办人", "選擇受指派者", "担当者を選択", "Elegir asignados", "Choisir les personnes assignées", "담당자 선택"},
		"Choose a milestone":  {"选择里程碑", "選擇里程碑", "マイルストーンを選択", "Elegir un hito", "Choisir un jalon", "마일스톤 선택"},
		"Search labels":       {"搜索标签", "搜尋標籤", "ラベルを検索", "Buscar etiquetas", "Rechercher des étiquettes", "라벨 검색"},
		"Search milestones":   {"搜索里程碑", "搜尋里程碑", "マイルストーンを検索", "Buscar hitos", "Rechercher des jalons", "마일스톤 검색"},
		"No labels found":     {"没有找到标签", "找不到標籤", "ラベルが見つかりません", "No se encontraron etiquetas", "Aucune étiquette trouvée", "찾은 라벨이 없습니다"},
		"No milestones found": {"没有找到里程碑", "找不到里程碑", "マイルストーンが見つかりません", "No se encontraron hitos", "Aucun jalon trouvé", "찾은 마일스톤이 없습니다"},
		"No milestone":        {"无里程碑", "無里程碑", "マイルストーンなし", "Sin hito", "Aucun jalon", "마일스톤 없음"},
		"GitLab's free plan takes one assignee for each issue.": {
			"GitLab 免费版的每个议题只能有一位经办人。", "GitLab 免費版的每個議題只能有一位受指派者。", "GitLab の無料プランでは、課題ごとの担当者は 1 人だけです。",
			"El plan gratuito de GitLab admite un solo asignado por incidencia.", "L'offre gratuite de GitLab n'accepte qu'une personne assignée par ticket.", "GitLab 무료 요금제에서는 이슈마다 담당자를 한 명만 둘 수 있습니다."},
		"Changed the labels":    {"已更改标签", "已變更標籤", "ラベルを変更しました", "Etiquetas cambiadas", "Étiquettes modifiées", "라벨을 변경했습니다"},
		"Changed the assignees": {"已更改经办人", "已變更受指派者", "担当者を変更しました", "Asignados cambiados", "Personnes assignées modifiées", "담당자를 변경했습니다"},
		"Changed the milestone": {"已更改里程碑", "已變更里程碑", "マイルストーンを変更しました", "Hito cambiado", "Jalon modifié", "마일스톤을 변경했습니다"},
		"Created, but not all its labels, assignees or milestone were set": {
			"已创建，但标签、经办人或里程碑未全部设置", "已建立，但標籤、受指派者或里程碑未全部設定", "作成しましたが、ラベル、担当者、マイルストーンの一部を設定できませんでした",
			"Creada, pero no se pudieron definir todas sus etiquetas, asignados o hito", "Créé, mais ses étiquettes, personnes assignées ou jalon n'ont pas tous été définis", "만들었지만 라벨, 담당자 또는 마일스톤을 모두 설정하지는 못했습니다"},
		"Another issue is on screen now, or is being changed. Close this and choose again": {
			"当前显示的是另一个议题，或正在进行更改。请关闭此窗口后重新选择", "目前顯示的是另一個議題，或正在進行變更。請關閉此視窗後重新選擇", "別の課題が表示されているか、変更中です。閉じてからもう一度選択してください",
			"Ahora se muestra otra incidencia, o se está cambiando. Cierra esto y vuelve a elegir", "Un autre ticket est affiché, ou une modification est en cours. Fermez cette fenêtre et choisissez à nouveau", "다른 이슈가 표시 중이거나 변경 중입니다. 이 창을 닫고 다시 선택하세요"},

		// Commands.
		"Choose issue labels":    {"选择议题标签", "選擇議題標籤", "課題のラベルを選択", "Elegir etiquetas de la incidencia", "Choisir les étiquettes du ticket", "이슈 라벨 선택"},
		"Choose issue assignees": {"选择议题经办人", "選擇議題受指派者", "課題の担当者を選択", "Elegir asignados de la incidencia", "Choisir les personnes assignées au ticket", "이슈 담당자 선택"},
		"Choose issue milestone": {"选择议题里程碑", "選擇議題里程碑", "課題のマイルストーンを選択", "Elegir el hito de la incidencia", "Choisir le jalon du ticket", "이슈 마일스톤 선택"},
		"Add labels to the chosen issue, or take them off": {
			"为所选议题添加或移除标签", "為所選議題加入或移除標籤", "選択した課題のラベルを追加または削除", "Añade etiquetas a la incidencia elegida, o quítalas", "Ajouter des étiquettes au ticket choisi, ou les retirer", "선택한 이슈의 라벨을 추가하거나 제거합니다"},
		"Say who works on the chosen issue": {
			"指定谁来处理所选议题", "指定誰來處理所選議題", "選択した課題の担当者を決めます", "Indica quién trabaja en la incidencia elegida", "Indiquer qui travaille sur le ticket choisi", "선택한 이슈를 맡을 사람을 정합니다"},
		"Put the chosen issue in a milestone, or take it out": {
			"把所选议题加入或移出里程碑", "將所選議題加入或移出里程碑", "選択した課題をマイルストーンに追加、または外します", "Pon la incidencia elegida en un hito, o sácala", "Placer le ticket choisi dans un jalon, ou l'en retirer", "선택한 이슈를 마일스톤에 넣거나 뺍니다"},
		"Choose an issue first":         {"请先选择一个议题", "請先選擇一個議題", "先に課題を選択してください", "Elige primero una incidencia", "Choisissez d'abord un ticket", "먼저 이슈를 선택하세요"},
		"Wait for the issue to load":    {"请等待议题加载完成", "請等待議題載入完成", "課題の読み込みをお待ちください", "Espera a que se cargue la incidencia", "Attendez le chargement du ticket", "이슈를 불러올 때까지 기다리세요"},
		"Wait for the change to finish": {"请等待更改完成", "請等待變更完成", "変更が終わるまでお待ちください", "Espera a que termine el cambio", "Attendez la fin de la modification", "변경이 끝날 때까지 기다리세요"},

		// What the server said.
		"Your account or token is not allowed to change the labels, assignees or milestone of an issue. It needs write access to the project's issues, and at least the Triage role on GitHub or Planner on GitLab.": {
			"你的账号或令牌无权更改议题的标签、经办人或里程碑。需要对项目议题的写入权限，并且至少拥有 GitHub 的 Triage 角色或 GitLab 的 Planner 角色。",
			"你的帳號或權杖無權變更議題的標籤、受指派者或里程碑。需要對專案議題的寫入權限，並且至少擁有 GitHub 的 Triage 角色或 GitLab 的 Planner 角色。",
			"アカウントまたはトークンには、課題のラベル、担当者、マイルストーンを変更する権限がありません。プロジェクトの課題への書き込み権限と、GitHub では Triage、GitLab では Planner 以上のロールが必要です。",
			"Tu cuenta o token no puede cambiar las etiquetas, los asignados ni el hito de una incidencia. Necesita acceso de escritura a las incidencias del proyecto y al menos el rol Triage en GitHub o Planner en GitLab.",
			"Votre compte ou jeton n'est pas autorisé à modifier les étiquettes, les personnes assignées ou le jalon d'un ticket. Il lui faut l'accès en écriture aux tickets du projet, et au moins le rôle Triage sur GitHub ou Planner sur GitLab.",
			"계정이나 토큰에 이슈의 라벨, 담당자, 마일스톤을 변경할 권한이 없습니다. 프로젝트 이슈에 대한 쓰기 권한과 함께 GitHub에서는 Triage, GitLab에서는 Planner 이상의 역할이 필요합니다."},
		"The project no longer has a label you chose. Open the list again to see its labels": {
			"项目中已不存在你选择的某个标签。请重新打开列表查看现有标签", "專案中已不存在你選擇的某個標籤。請重新開啟清單查看現有標籤", "選択したラベルの一つがプロジェクトにもうありません。一覧を開き直して確認してください",
			"El proyecto ya no tiene una de las etiquetas elegidas. Vuelve a abrir la lista para ver las que hay", "Le projet n'a plus l'une des étiquettes choisies. Rouvrez la liste pour voir celles qui existent", "선택한 라벨 중 하나가 프로젝트에 더 이상 없습니다. 목록을 다시 열어 확인하세요"},
		"The server did not take every assignee. Its plan may allow only one for each issue": {
			"服务器没有接受所有经办人。其方案可能只允许每个议题有一位", "伺服器沒有接受所有受指派者。其方案可能只允許每個議題有一位", "サーバーは一部の担当者を受け付けませんでした。プランによっては課題ごとに 1 人だけです",
			"El servidor no aceptó a todos los asignados. Puede que su plan solo admita uno por incidencia", "Le serveur n'a pas accepté toutes les personnes assignées. Son offre n'en permet peut-être qu'une par ticket", "서버가 일부 담당자를 받아들이지 않았습니다. 요금제에 따라 이슈마다 한 명만 허용될 수 있습니다"},
		"The server accepted the request but did not make the whole change. Your account may need more access to the project, or its label rules do not allow it": {
			"服务器接受了请求，但没有完成全部更改。你的账号可能需要更高的项目权限，或者标签规则不允许", "伺服器接受了請求，但沒有完成全部變更。你的帳號可能需要更高的專案權限，或者標籤規則不允許", "サーバーは要求を受け付けましたが、変更の一部を行いませんでした。より高いプロジェクト権限が必要か、ラベルの規則で許可されていない可能性があります",
			"El servidor aceptó la petición pero no hizo todo el cambio. Puede que tu cuenta necesite más acceso al proyecto, o que las reglas de etiquetas no lo permitan", "Le serveur a accepté la demande mais n'a pas fait toute la modification. Votre compte a peut-être besoin de plus d'accès au projet, ou les règles d'étiquettes ne le permettent pas", "서버가 요청을 받았지만 변경을 모두 적용하지는 않았습니다. 계정에 프로젝트에 대한 더 높은 권한이 필요하거나 라벨 규칙에서 허용하지 않을 수 있습니다"},
		"Changed the issue": {"已修改议题", "已修改議題", "課題を変更しました", "Incidencia cambiada", "Ticket modifié", "이슈를 변경했습니다"},
		"The text was changed on the server meanwhile. Refresh to see the new one, then try again": {
			"期间服务器上的文字已被改动。请刷新查看新内容，然后再试", "期間伺服器上的文字已被修改。請重新整理查看新內容，然後再試", "その間にサーバー側で文章が変更されました。更新して新しい内容を確認してから、もう一度お試しください",
			"Entretanto el texto cambió en el servidor. Actualiza para ver el nuevo e inténtalo otra vez", "Le texte a été modifié entre-temps sur le serveur. Actualisez pour voir le nouveau, puis réessayez", "그사이 서버에서 글이 변경되었습니다. 새로 고쳐 새 내용을 확인한 후 다시 시도하세요"},
	})
}

func init() { register(addIssueEditWords) }
