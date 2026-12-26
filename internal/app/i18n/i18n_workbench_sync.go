package i18n

// The words of a fetch or a pull of several Workbench repositories.
func addWorkbenchSyncWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Fetch repositories":          {"获取仓库", "擷取儲存庫", "リポジトリをフェッチ", "Hacer fetch de los repositorios", "Récupérer les dépôts", "저장소 페치"},
		"Pull repositories":           {"拉取仓库", "拉取儲存庫", "リポジトリをプル", "Hacer pull de los repositorios", "Pull des dépôts", "저장소 풀"},
		"Fetch selected repositories": {"获取所选仓库", "擷取所選儲存庫", "選択したリポジトリをフェッチ", "Hacer fetch de los repositorios seleccionados", "Récupérer les dépôts sélectionnés", "선택한 저장소 페치"},
		"Pull selected repositories":  {"拉取所选仓库", "拉取所選儲存庫", "選択したリポジトリをプル", "Hacer pull de los repositorios seleccionados", "Pull des dépôts sélectionnés", "선택한 저장소 풀"},
		"Fetch the checked repositories": {
			"获取勾选的仓库", "擷取勾選的儲存庫", "チェックしたリポジトリをフェッチ", "Hacer fetch de los repositorios marcados", "Récupérer les dépôts cochés", "체크한 저장소를 페치합니다"},
		"Pull the checked repositories, where the branch can move straight forward": {
			"拉取勾选的仓库，仅限分支可以快进的仓库", "拉取勾選的儲存庫，僅限分支可以快轉的儲存庫", "チェックしたリポジトリのうち、ブランチを早送りできるものをプル",
			"Hacer pull de los repositorios marcados cuya rama puede avanzar directamente", "Pull des dépôts cochés dont la branche peut avancer directement", "체크한 저장소 중 브랜치를 빨리 감기할 수 있는 저장소를 풀합니다"},
		"Only a branch that can move straight forward is updated. Nothing is merged or rebased.": {
			"只更新可以快进的分支，不会合并或变基。", "只更新可以快轉的分支，不會合併或重定基底。", "早送りできるブランチだけを更新します。マージやリベースは行いません。",
			"Solo se actualiza una rama que puede avanzar directamente. No se fusiona ni se hace rebase.", "Seule une branche qui peut avancer directement est mise à jour. Aucun merge ni rebase.", "빨리 감기할 수 있는 브랜치만 업데이트합니다. 병합이나 리베이스는 하지 않습니다."},
		"Reads the remotes. Your branches and files stay as they are.": {
			"只读取远程仓库，你的分支和文件保持不变。", "只讀取遠端儲存庫，你的分支和檔案保持不變。", "リモートを読み取ります。ブランチとファイルは変わりません。",
			"Lee los remotos. Tus ramas y archivos no cambian.", "Lit les dépôts distants. Vos branches et vos fichiers ne changent pas.", "원격을 읽습니다. 브랜치와 파일은 그대로 유지됩니다."},
		"Results of the selected repositories": {"所选仓库的结果", "所選儲存庫的結果", "選択したリポジトリの結果", "Resultados de los repositorios seleccionados", "Résultats des dépôts sélectionnés", "선택한 저장소의 결과"},
		"Close results":                        {"关闭结果", "關閉結果", "結果を閉じる", "Cerrar resultados", "Fermer les résultats", "결과 닫기"},
		"Close the results":                    {"关闭结果", "關閉結果", "結果を閉じる", "Cerrar los resultados", "Fermer les résultats", "결과 닫기"},
		"Show results":                         {"查看结果", "檢視結果", "結果を表示", "Mostrar resultados", "Afficher les résultats", "결과 보기"},
		"Stop the remaining repositories":      {"停止其余仓库", "停止其餘儲存庫", "残りのリポジトリを停止", "Detener los repositorios restantes", "Arrêter les dépôts restants", "나머지 저장소 중지"},
		"Retry failed":                         {"重试失败的仓库", "重試失敗的儲存庫", "失敗したものを再試行", "Reintentar los fallidos", "Réessayer les échecs", "실패한 항목 다시 시도"},
		"%d of %d repositories finished":       {"已完成 %d / %d 个仓库", "已完成 %d / %d 個儲存庫", "%d / %d 個のリポジトリが完了", "%d de %d repositorios terminados", "%d dépôts terminés sur %d", "저장소 %d/%d개 완료"},
		"Updated: %d":                          {"更新 %d 个", "更新 %d 個", "更新: %d", "Actualizados: %d", "Mis à jour : %d", "업데이트됨: %d"},
		"Already up to date: %d":               {"已是最新 %d 个", "已是最新 %d 個", "最新: %d", "Ya al día: %d", "Déjà à jour : %d", "이미 최신: %d"},
		"Fetched: %d":                          {"获取 %d 个", "擷取 %d 個", "フェッチ済み: %d", "Con fetch hecho: %d", "Récupérés : %d", "페치됨: %d"},
		"Skipped: %d":                          {"跳过 %d 个", "略過 %d 個", "スキップ: %d", "Omitidos: %d", "Ignorés : %d", "건너뜀: %d"},
		"Failed: %d":                           {"失败 %d 个", "失敗 %d 個", "失敗: %d", "Fallidos: %d", "Échecs : %d", "실패: %d"},
		"Stopped: %d":                          {"已停止 %d 个", "已停止 %d 個", "停止: %d", "Detenidos: %d", "Arrêtés : %d", "중지됨: %d"},
		"Failed: %s":                           {"失败：%s", "失敗：%s", "失敗: %s", "Error: %s", "Échec : %s", "실패: %s"},
		"Not started yet":                      {"尚未开始", "尚未開始", "未開始", "Sin empezar", "Pas encore commencé", "아직 시작 안 됨"},
		"Pulling…":                             {"正在拉取…", "正在拉取…", "プル中…", "Haciendo pull…", "Pull en cours…", "풀 중…"},
		"Stopped":                              {"已停止", "已停止", "停止しました", "Detenido", "Arrêté", "중지됨"},
		"Fetched":                              {"已获取", "已擷取", "フェッチしました", "Fetch hecho", "Récupéré", "페치됨"},
		"Updated, new commits: %d":             {"已更新，新增 %d 个提交", "已更新，新增 %d 個提交", "更新しました。新しいコミット: %d", "Actualizado, commits nuevos: %d", "Mis à jour, nouveaux commits : %d", "업데이트됨, 새 커밋: %d"},
		"Already up to date":                   {"已是最新", "已是最新", "すでに最新です", "Ya está al día", "Déjà à jour", "이미 최신 상태"},
		"Skipped: it has no remote":            {"已跳过：没有远程仓库", "已略過：沒有遠端儲存庫", "スキップ: リモートがありません", "Omitido: no tiene remoto", "Ignoré : aucun dépôt distant", "건너뜀: 원격이 없습니다"},
		"Skipped: the branch has no upstream":  {"已跳过：分支没有上游", "已略過：分支沒有上游", "スキップ: ブランチに上流がありません", "Omitido: la rama no tiene upstream", "Ignoré : la branche n'a pas d'upstream", "건너뜀: 브랜치에 업스트림이 없습니다"},
		"Skipped: the upstream branch no longer exists": {
			"已跳过：上游分支已不存在", "已略過：上游分支已不存在", "スキップ: 上流ブランチはもうありません", "Omitido: la rama upstream ya no existe", "Ignoré : la branche upstream n'existe plus", "건너뜀: 업스트림 브랜치가 더 이상 없습니다"},
		"Skipped: no branch is checked out": {
			"已跳过：没有检出分支", "已略過：沒有簽出分支", "スキップ: ブランチがチェックアウトされていません", "Omitido: no hay ninguna rama activa", "Ignoré : aucune branche n'est extraite", "건너뜀: 체크아웃된 브랜치가 없습니다"},
		"Skipped: it has uncommitted changes": {
			"已跳过：有未提交的更改", "已略過：有未提交的變更", "スキップ: 未コミットの変更があります", "Omitido: tiene cambios sin confirmar", "Ignoré : il contient des modifications non validées", "건너뜀: 커밋하지 않은 변경 사항이 있습니다"},
		"Skipped: the branch and its upstream both have new commits": {
			"已跳过：分支和上游都有新提交", "已略過：分支和上游都有新提交", "スキップ: ブランチと上流の両方に新しいコミットがあります",
			"Omitido: la rama y su upstream tienen commits nuevos", "Ignoré : la branche et son upstream ont chacun de nouveaux commits", "건너뜀: 브랜치와 업스트림 모두에 새 커밋이 있습니다"},
		"Skipped: a bare repository has no files to update": {
			"已跳过：裸仓库没有可更新的文件", "已略過：裸儲存庫沒有可更新的檔案", "スキップ: ベアリポジトリには更新するファイルがありません",
			"Omitido: un repositorio bare no tiene archivos que actualizar", "Ignoré : un dépôt nu n'a pas de fichiers à mettre à jour", "건너뜀: 베어 저장소에는 업데이트할 파일이 없습니다"},
	})
}

func init() { register(addWorkbenchSyncWords) }
