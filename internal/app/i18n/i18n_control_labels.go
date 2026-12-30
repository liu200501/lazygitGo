package i18n

// Labels and tooltips of small controls. Their text reaches Tr through a helper,
// so a search for tr("…") does not find them. Each row is Simplified Chinese,
// Traditional Chinese, Japanese, Korean, Spanish, French.
func controlLabelTranslations() map[string][6]string {
	return map[string][6]string{
		"The repository tab for this activity is no longer open":                                             {"此活动对应的仓库标签页已关闭", "此活動對應的儲存庫分頁已關閉", "このアクティビティのリポジトリタブは既に閉じられています", "이 활동의 저장소 탭이 더 이상 열려 있지 않습니다", "La pestaña del repositorio de esta actividad ya no está abierta", "L’onglet du dépôt de cette activité n’est plus ouvert"},
		"The repository tab closed before navigation completed.":                                             {"跳转完成前，仓库标签页已关闭。", "前往目標之前，儲存庫分頁已關閉。", "移動が完了する前にリポジトリタブが閉じられました。", "이동이 끝나기 전에 저장소 탭이 닫혔습니다.", "La pestaña del repositorio se cerró antes de completar la navegación.", "L’onglet du dépôt s’est fermé avant la fin de la navigation."},
		"Transfer details unavailable":                                                                       {"传输详情不可用", "無法檢視傳輸詳細資料", "転送の詳細を表示できません", "전송 세부 정보를 볼 수 없음", "Detalles de la transferencia no disponibles", "Détails du transfert indisponibles"},
		"That transfer is no longer available in this session.":                                              {"本次会话中已没有该传输的记录。", "本次工作階段已沒有該傳輸的記錄。", "その転送はこのセッションではもう参照できません。", "이 세션에서는 해당 전송을 더 이상 볼 수 없습니다.", "Esa transferencia ya no está disponible en esta sesión.", "Ce transfert n’est plus disponible dans cette session."},
		"This activity has no supported navigation target.":                                                  {"此活动没有可跳转的位置。", "此活動沒有可前往的位置。", "このアクティビティには移動先がありません。", "이 활동에는 이동할 수 있는 대상이 없습니다.", "Esta actividad no tiene un destino al que ir.", "Cette activité n’a pas de destination prise en charge."},
		"That command was cleared or evicted from the session log. Showing the current Command Log instead.": {"该命令已从会话日志中清除或因日志已满被移除，现显示当前命令日志。", "該命令已從工作階段日誌中清除，或因日誌已滿而移除，現顯示目前的命令日誌。", "そのコマンドはセッションログから消去されたか、上限により削除されました。現在のコマンドログを表示します。", "해당 명령은 세션 로그에서 지워졌거나 밀려났습니다. 대신 현재 명령 로그를 표시합니다.", "Ese comando se borró o se descartó del registro de la sesión. Se muestra el registro de comandos actual.", "Cette commande a été effacée ou évincée du journal de session. Le journal des commandes actuel est affiché à la place."},
		"Close Command Palette":                                                                              {"关闭命令面板", "關閉命令面板", "コマンドパレットを閉じる", "명령 팔레트 닫기", "Cerrar la paleta de comandos", "Fermer la palette de commandes"},
		"Close command form":                                                                                 {"关闭命令表单", "關閉命令表單", "コマンドフォームを閉じる", "명령 양식 닫기", "Cerrar el formulario de comando", "Fermer le formulaire de commande"},
		"Toggle bookmark":                                                                                    {"添加或移除书签", "新增或移除書籤", "ブックマークの切り替え", "북마크 켜기/끄기", "Poner o quitar marcador", "Ajouter ou retirer un signet"},
		"Next bookmark":                                                                                      {"下一个书签", "下一個書籤", "次のブックマーク", "다음 북마크", "Marcador siguiente", "Signet suivant"},
		"Previous bookmark":                                                                                  {"上一个书签", "上一個書籤", "前のブックマーク", "이전 북마크", "Marcador anterior", "Signet précédent"},
		"Test":                                                                                               {"测试", "測試", "テスト", "테스트", "Prueba", "Test"},
		"Close language action":                                                                              {"关闭语言操作窗口", "關閉語言操作視窗", "言語アクションを閉じる", "언어 작업 닫기", "Cerrar la acción de lenguaje", "Fermer l’action de langage"},
		"Close (Esc)":                                                                                        {"关闭 (Esc)", "關閉 (Esc)", "閉じる (Esc)", "닫기 (Esc)", "Cerrar (Esc)", "Fermer (Échap)"},
		"Stop following this folder":                                                                         {"不再关注此文件夹", "不再關注此資料夾", "このフォルダーのフォローをやめる", "이 폴더 팔로우 중지", "Dejar de seguir esta carpeta", "Ne plus suivre ce dossier"},
		"Close repository performance":                                                                       {"关闭仓库性能窗口", "關閉儲存庫效能視窗", "リポジトリのパフォーマンスを閉じる", "저장소 성능 닫기", "Cerrar el rendimiento del repositorio", "Fermer les performances du dépôt"},
		"Close this list":                                                                                    {"关闭此列表", "關閉此清單", "この一覧を閉じる", "이 목록 닫기", "Cerrar esta lista", "Fermer cette liste"},
		"Close backup form":                                                                                  {"关闭备份表单", "關閉備份表單", "バックアップフォームを閉じる", "백업 양식 닫기", "Cerrar el formulario de copia de seguridad", "Fermer le formulaire de sauvegarde"},
		"Show every branch again":                                                                            {"重新显示所有分支", "重新顯示所有分支", "すべてのブランチを再表示", "모든 브랜치 다시 표시", "Volver a mostrar todas las ramas", "Afficher à nouveau toutes les branches"},
		"Leave this date unset":                                                                              {"不设置此日期", "不設定此日期", "この日付を指定しない", "이 날짜를 설정하지 않음", "Dejar esta fecha sin definir", "Laisser cette date non définie"},
		"Clear log":                                                                                          {"清空日志", "清空日誌", "ログを消去", "로그 지우기", "Borrar el registro", "Effacer le journal"},
		"Clear the command log":                                                                              {"清空命令日志", "清空命令日誌", "コマンドログを消去", "명령 로그 지우기", "Borrar el registro de comandos", "Effacer le journal des commandes"},
		"Add hooks from JSON that you paste":                                                                 {"粘贴 JSON 来添加钩子", "貼上 JSON 來加入鉤子", "貼り付けた JSON からフックを追加", "붙여 넣은 JSON에서 훅 추가", "Añade hooks a partir del JSON que pegues", "Ajouter des hooks à partir du JSON que vous collez"},
		"Copy hooks":                                                                                         {"复制钩子", "複製鉤子", "フックをコピー", "훅 복사", "Copiar hooks", "Copier les hooks"},
		"Copy every hook to the clipboard as JSON":                                                           {"将所有钩子以 JSON 格式复制到剪贴板", "將所有鉤子以 JSON 格式複製到剪貼簿", "すべてのフックを JSON としてクリップボードにコピー", "모든 훅을 JSON으로 클립보드에 복사", "Copia todos los hooks al portapapeles como JSON", "Copier tous les hooks en JSON dans le presse-papiers"},
		"Reset hooks":                                                                                        {"重置钩子", "重設鉤子", "フックをリセット", "훅 초기화", "Restablecer hooks", "Réinitialiser les hooks"},
		"Go back to the built-in hooks":                                                                      {"恢复为内置钩子", "恢復為內建鉤子", "組み込みのフックに戻す", "기본 제공 훅으로 되돌리기", "Volver a los hooks integrados", "Revenir aux hooks intégrés"},
		"Delete branch hooks":                                                                                {"删除分支钩子", "刪除分支鉤子", "ブランチ削除フック", "브랜치 삭제 훅", "Hooks de eliminación de ramas", "Hooks de suppression de branche"},
		"Copy token":                                                                                         {"复制令牌", "複製權杖", "トークンをコピー", "토큰 복사", "Copiar token", "Copier le jeton"},
		"Copy the token":                                                                                     {"复制此令牌", "複製此權杖", "トークンをコピーします", "토큰을 복사합니다", "Copia el token", "Copier le jeton d’accès"},
		"Rename this saved work":                                                                             {"重命名此储藏", "重新命名此儲藏", "このスタッシュの名前を変更", "이 스태시 이름 바꾸기", "Cambiar el nombre de este stash", "Renommer ce stash"},
		"Apply this saved work and keep it":                                                                  {"应用此储藏并保留", "套用此儲藏並保留", "このスタッシュを適用して残す", "이 스태시를 적용하고 유지", "Aplicar este stash y conservarlo", "Appliquer ce stash et le conserver"},
		"Apply this saved work and remove it":                                                                {"应用此储藏并移除", "套用此儲藏並移除", "このスタッシュを適用して削除する", "이 스태시를 적용하고 제거", "Aplicar este stash y eliminarlo", "Appliquer ce stash et le supprimer"},
		"Show this tag's target commit in Graph":                                                             {"在提交图中显示此标签指向的提交", "在提交圖中顯示此標籤指向的提交", "このタグが指すコミットをグラフに表示", "이 태그가 가리키는 커밋을 그래프에 표시", "Mostrar en el grafo el commit al que apunta esta etiqueta", "Afficher dans le graphe le commit visé par cette étiquette"},
		"Pull Worktree":                                                                                      {"在工作树中拉取更新", "在工作樹中拉取更新", "ワークツリーでプル", "워크트리 풀", "Hacer pull en el worktree", "Effectuer un pull dans le worktree"},
		"Open commit in its tab":                                                                             {"在仓库标签页中打开提交", "在儲存庫分頁中開啟提交", "コミットをリポジトリのタブで開く", "커밋을 저장소 탭에서 열기", "Abrir el commit en su pestaña", "Ouvrir le commit dans son onglet"},
		"Open this commit in the repository's tab":                                                           {"在该仓库的标签页中打开此提交", "在該儲存庫的分頁中開啟此提交", "このコミットをリポジトリのタブで開く", "이 커밋을 저장소 탭에서 열기", "Abrir este commit en la pestaña del repositorio", "Ouvrir ce commit dans l’onglet du dépôt"},
		"Close diff":                                                                                         {"关闭差异", "關閉差異", "差分を閉じる", "차이점 닫기", "Cerrar el diff", "Fermer le diff"},
		"Close the diff":                                                                                     {"关闭差异视图", "關閉差異檢視", "差分表示を閉じる", "차이점 보기 닫기", "Cerrar la vista de diferencias", "Fermer la vue du diff"},
		"Close nickname form":                                                                                {"关闭昵称表单", "關閉暱稱表單", "ニックネームフォームを閉じる", "별명 양식 닫기", "Cerrar el formulario de apodo", "Fermer le formulaire de surnom"},
		"Close scan":                                                                                         {"关闭扫描窗口", "關閉掃描視窗", "スキャンを閉じる", "스캔 닫기", "Cerrar el análisis", "Fermer l’analyse"},
		"Refresh Workbench":                                                                                  {"刷新工作台", "重新整理工作台", "ワークベンチを更新", "워크벤치 새로 고침", "Actualizar la mesa de trabajo", "Actualiser l’atelier"},
		"Read this worktree's changes again":                                                                 {"重新读取此工作树的更改", "重新讀取此工作樹的變更", "このワークツリーの変更を読み直す", "이 워크트리의 변경 사항 다시 읽기", "Volver a leer los cambios de este worktree", "Relire les modifications de ce worktree"},
		"commit subject":                                                                                     {"提交标题", "提交標題", "コミットの件名", "커밋 제목", "asunto del commit", "objet du commit"},
		"file path":                                                                                          {"文件路径", "檔案路徑", "ファイルパス", "파일 경로", "ruta del archivo", "chemin du fichier"},
	}
}

func addControlLabelsWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range controlLabelTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addControlLabelsWords) }
