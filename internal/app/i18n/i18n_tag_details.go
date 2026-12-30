package i18n

// The Tags page's selected-target details, relationship preflight and actions.
// These strings live together so the selected-tag workflow stays maintainable
// without expanding the older monolithic catalogs.
var tagDetailsTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"title", "标题", "標題", "タイトル", "título", "titre"},
	{"Tag details are unavailable for this repository.", "此仓库无法提供标签详情。", "此儲存庫無法提供標籤詳細資料。", "このリポジトリではタグの詳細を表示できません。", "Los detalles de la etiqueta no están disponibles para este repositorio.", "Les détails du tag ne sont pas disponibles pour ce dépôt."},
	{"Could not load tag details", "无法加载标签详情", "無法載入標籤詳細資料", "タグの詳細を読み込めませんでした", "No se pudieron cargar los detalles de la etiqueta", "Impossible de charger les détails du tag"},
	{"Comparison unavailable", "无法比较", "無法比較", "比較できません", "Comparación no disponible", "Comparaison indisponible"},
	{"The current branch does not have a commit yet.", "当前分支还没有提交。", "目前分支尚無提交。", "現在のブランチにはまだコミットがありません。", "La rama actual aún no tiene ningún commit.", "La branche actuelle ne contient encore aucun commit."},
	{"Another repository action is still running.", "另一个仓库操作仍在运行。", "另一個儲存庫操作仍在執行。", "別のリポジトリ操作がまだ実行中です。", "Todavía se está ejecutando otra acción del repositorio.", "Une autre action sur le dépôt est toujours en cours."},
	{"HEAD is detached. Check out a branch first.", "HEAD 处于游离状态。请先检出一个分支。", "HEAD 處於分離狀態。請先簽出一個分支。", "HEAD が分離されています。先にブランチをチェックアウトしてください。", "HEAD está desacoplado. Cambia primero a una rama.", "HEAD est détaché. Basculez d’abord sur une branche."},
	{"Finish or abort the %s operation first.", "请先完成或中止 %s 操作。", "請先完成或中止 %s 操作。", "先に %s 操作を完了または中止してください。", "Termina o cancela primero la operación %s.", "Terminez ou abandonnez d’abord l’opération %s."},
	{"%s already contains this tag.", "%s 已包含此标签。", "%s 已包含此標籤。", "%s にはこのタグがすでに含まれています。", "%s ya contiene esta etiqueta.", "%s contient déjà ce tag."},
	{"The tag and current branch have unrelated histories.", "此标签与当前分支没有共同历史。", "此標籤與目前分支沒有共同歷史。", "タグと現在のブランチには共通の履歴がありません。", "La etiqueta y la rama actual no tienen un historial común.", "Le tag et la branche actuelle n’ont aucun historique commun."},
	{"Resolve the current conflicts before merging a tag.", "合并标签前请先解决当前冲突。", "合併標籤前請先解決目前的衝突。", "タグをマージする前に現在の競合を解決してください。", "Resuelve los conflictos actuales antes de fusionar una etiqueta.", "Résolvez les conflits actuels avant de fusionner un tag."},
	{"Tag cannot be merged", "无法合并标签", "無法合併標籤", "タグをマージできません", "No se puede fusionar la etiqueta", "Impossible de fusionner le tag"},
	{"Working tree: %s. Git will stop before overwriting local files.", "工作区：%s。若会覆盖本地文件，Git 将在执行前停止。", "工作目錄：%s。若會覆寫本機檔案，Git 將在執行前停止。", "ワーキングツリー: %s。ローカルファイルが上書きされる場合、Git は処理を中止します。", "Árbol de trabajo: %s. Git se detendrá antes de sobrescribir archivos locales.", "Arbre de travail : %s. Git s’arrêtera avant d’écraser des fichiers locaux."},
	{"A recovery snapshot is created before the merge.", "合并前会创建恢复快照。", "合併前會建立復原快照。", "マージ前に復旧スナップショットが作成されます。", "Se crea una instantánea de recuperación antes de la fusión.", "Un instantané de récupération est créé avant la fusion."},
	{"The Safety Journal is not set to Full, so this merge will not create a recovery snapshot.", "安全日志未设为“完整”，因此本次合并不会创建恢复快照。", "安全日誌未設為「完整」，因此這次合併不會建立復原快照。", "セーフティジャーナルが「完全」ではないため、このマージでは復旧スナップショットは作成されません。", "El Diario de seguridad no está en Completo, por lo que esta fusión no creará una instantánea de recuperación.", "Le journal de sécurité n’est pas sur Complet ; cette fusion ne créera donc aucun instantané de récupération."},
	{"Merged tag %s into %s", "已将标签 %s 合并到 %s", "已將標籤 %s 合併到 %s", "タグ %s を %s にマージしました", "Se fusionó la etiqueta %s en %s", "Le tag %s a été fusionné dans %s"},
	{"Fast-forwarded %s to tag %s", "已将 %s 快进到标签 %s", "已將 %s 快轉到標籤 %s", "%s をタグ %s まで早送りしました", "Se avanzó %s hasta la etiqueta %s", "Avance rapide de %s jusqu’au tag %s"},
	{"Merge tag %s (%s) into %s?", "将标签 %s（%s）合并到 %s？", "將標籤 %s（%s）合併到 %s？", "タグ %s（%s）を %s にマージしますか？", "¿Fusionar la etiqueta %s (%s) en %s?", "Fusionner le tag %s (%s) dans %s ?"},
	{"%d staged, %d unstaged, %d untracked", "%d 个已暂存、%d 个未暂存、%d 个未跟踪", "%d 個已暫存、%d 個未暫存、%d 個未追蹤", "ステージ済み %d 件、未ステージ %d 件、未追跡 %d 件", "%d preparados, %d sin preparar, %d sin seguimiento", "%d indexés, %d non indexés, %d non suivis"},
	{"%s points at this tag.", "%s 指向此标签。", "%s 指向此標籤。", "%s はこのタグを指しています。", "%s apunta a esta etiqueta.", "%s pointe vers ce tag."},
	{"%s already contains this tag and has %d newer commit%s.", "%s 已包含此标签，并有 %d 个较新的提交%s。", "%s 已包含此標籤，並有 %d 個較新的提交%s。", "%s にはこのタグが含まれており、さらに新しいコミットが %d 件%sあります。", "%s ya contiene esta etiqueta y tiene %d commit%s más recientes.", "%s contient déjà ce tag et possède %d commit%s plus récent(s)."},
	{"%s can fast-forward by %d commit%s to this tag.", "%s 可快进 %d 个提交%s到此标签。", "%s 可快轉 %d 個提交%s到此標籤。", "%s は %d 件のコミット%sを fast-forward してこのタグに進めます。", "%s puede avanzar %d commit%s hasta esta etiqueta mediante fast-forward.", "%s peut avancer de %d commit%s en fast-forward jusqu’à ce tag."},
	{"%s and this tag have diverged: %d commit%s only in the branch, %d only in the tag.", "%s 与此标签已分叉：分支独有 %d 个提交%s，标签独有 %d 个。", "%s 與此標籤已分歧：分支獨有 %d 個提交%s，標籤獨有 %d 個。", "%s とこのタグは分岐しています。ブランチのみに %d 件%s、タグのみに %d 件のコミットがあります。", "%s y esta etiqueta han divergido: %d commit%s solo en la rama y %d solo en la etiqueta.", "%s et ce tag ont divergé : %d commit%s uniquement dans la branche et %d uniquement dans le tag."},
	{"%s and this tag have unrelated histories.", "%s 与此标签没有共同历史。", "%s 與此標籤沒有共同歷史。", "%s とこのタグには共通の履歴がありません。", "%s y esta etiqueta no tienen un historial común.", "%s et ce tag n’ont aucun historique commun."},
	{"Uncommitted working-tree changes will be preserved unless Git reports they would be overwritten.", "未提交的工作区更改会保留；若会被覆盖，Git 将停止操作。", "未提交的工作目錄變更會保留；若會被覆寫，Git 將停止操作。", "未コミットのワーキングツリーの変更は、上書きされると Git が判断しない限り保持されます。", "Los cambios sin confirmar del árbol de trabajo se conservarán salvo que Git indique que se sobrescribirían.", "Les modifications non validées de l’arbre de travail seront conservées, sauf si Git indique qu’elles seraient écrasées."},
	{"Lightweight tag", "轻量标签", "輕量標籤", "軽量タグ", "Etiqueta ligera", "Tag léger"},
	{"Compare with current branch", "与当前分支比较", "與目前分支比較", "現在のブランチと比較", "Comparar con la rama actual", "Comparer à la branche actuelle"},
	{"Merge into current branch", "合并到当前分支", "合併到目前分支", "現在のブランチにマージ", "Fusionar en la rama actual", "Fusionner dans la branche actuelle"},
	{"Create branch from tag", "从标签创建分支", "從標籤建立分支", "タグからブランチを作成", "Crear una rama desde la etiqueta", "Créer une branche depuis le tag"},
	{"Checkout tag", "检出标签", "簽出標籤", "タグをチェックアウト", "Cambiar a la etiqueta", "Basculer sur le tag"},
	{"Show target in Graph", "在提交图中显示目标", "在提交圖中顯示目標", "対象をグラフに表示", "Mostrar el destino en el grafo", "Afficher la cible dans le graphe"},
	{"Compare this tag with the current branch", "将此标签与当前分支比较", "將此標籤與目前分支比較", "このタグを現在のブランチと比較", "Comparar esta etiqueta con la rama actual", "Comparer ce tag à la branche actuelle"},
	{"Merge tag", "合并标签", "合併標籤", "タグをマージ", "Fusionar etiqueta", "Fusionner le tag"},
	{"Merge this tag into the current branch", "将此标签合并到当前分支", "將此標籤合併到目前分支", "このタグを現在のブランチにマージ", "Fusionar esta etiqueta en la rama actual", "Fusionner ce tag dans la branche actuelle"},
	{"Create and check out a branch at this tag", "在此标签处创建并检出分支", "在此標籤處建立並簽出分支", "このタグからブランチを作成してチェックアウト", "Crear una rama a partir de esta etiqueta y cambiar a ella", "Créer une branche à partir de ce tag et basculer dessus"},
	{"Loading tag details", "正在加载标签详情", "正在載入標籤詳細資料", "タグの詳細を読み込み中", "Cargando los detalles de la etiqueta", "Chargement des détails du tag"},
	{"Reading this tag's target and its relationship to HEAD…", "正在读取此标签的目标及其与 HEAD 的关系…", "正在讀取此標籤的目標及其與 HEAD 的關係…", "このタグの対象と HEAD との関係を読み込んでいます…", "Leyendo el destino de esta etiqueta y su relación con HEAD…", "Lecture de la cible de ce tag et de sa relation avec HEAD…"},
	{"Target commit", "目标提交", "目標提交", "対象コミット", "Commit de destino", "Commit cible"},
	{"This tag does not point to a commit.", "此标签未指向提交。", "此標籤未指向提交。", "このタグはコミットを指していません。", "Esta etiqueta no apunta a ningún commit.", "Ce tag ne pointe vers aucun commit."},
	{"Clear every filter and show all branches", "清除所有筛选并显示全部分支", "清除所有篩選並顯示所有分支", "すべてのフィルターを解除して全ブランチを表示", "Borrar todos los filtros y mostrar todas las ramas", "Effacer tous les filtres et afficher toutes les branches"},
}

func addTagDetailsWords(all catalogSet) {
	for _, entry := range tagDetailsTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addTagDetailsWords) }
