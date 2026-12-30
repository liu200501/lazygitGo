package i18n

func addEditorReviewWords(all catalogSet) {
	languages := [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"}
	for key, values := range map[string][6]string{
		"code":                                  {"代码", "程式碼", "コード", "코드", "código", "code"},
		"Added and removed lines":               {"新增和删除的行", "新增和刪除的行", "追加行と削除行", "추가 및 삭제된 줄", "Líneas añadidas y eliminadas", "Lignes ajoutées et supprimées"},
		"Added lines":                           {"新增行", "新增行", "追加行", "추가된 줄", "Líneas añadidas", "Lignes ajoutées"},
		"All files":                             {"所有文件", "所有檔案", "すべてのファイル", "모든 파일", "Todos los archivos", "Tous les fichiers"},
		"Checkpoint created":                    {"已创建检查点", "已建立檢查點", "チェックポイントを作成しました", "체크포인트 생성됨", "Punto de control creado", "Point de contrôle créé"},
		"Clipboard":                             {"剪贴板", "剪貼簿", "クリップボード", "클립보드", "Portapapeles", "Presse-papiers"},
		"Compare with":                          {"对比", "比較", "比較対象", "비교 대상", "Comparar con", "Comparer avec"},
		"Copy for AI":                           {"复制给 AI", "複製給 AI", "AI 用にコピー", "AI용 복사", "Copiar para IA", "Copier pour l’IA"},
		"Copy selected files (%d)":              {"复制所选文件（%d）", "複製所選檔案（%d）", "選択したファイルをコピー（%d）", "선택한 파일 복사 (%d)", "Copiar archivos seleccionados (%d)", "Copier les fichiers sélectionnés (%d)"},
		"Current function":                      {"当前函数", "目前函式", "現在の関数", "현재 함수", "Función actual", "Fonction actuelle"},
		"Diff search is read-only":              {"差异搜索仅支持查看", "差異搜尋僅供檢視", "差分検索は読み取り専用です", "변경 검색은 읽기 전용입니다", "La búsqueda en diferencias es de solo lectura", "La recherche dans les différences est en lecture seule"},
		"Entire file":                           {"整个文件", "整個檔案", "ファイル全体", "전체 파일", "Archivo completo", "Fichier entier"},
		"File changed":                          {"文件已更改", "檔案已變更", "ファイルが変更されました", "파일이 변경됨", "Archivo modificado", "Fichier modifié"},
		"File changes":                          {"文件改动", "檔案變更", "ファイルの変更", "파일 변경 사항", "Cambios del archivo", "Modifications du fichier"},
		"Files changed from main to HEAD":       {"main 与 HEAD 间变更的文件", "main 與 HEAD 間變更的檔案", "main と HEAD の間で変更されたファイル", "main과 HEAD 간 변경 파일", "Archivos modificados entre main y HEAD", "Fichiers modifiés entre main et HEAD"},
		"Go to last edit":                       {"跳转到上次编辑位置", "跳至上次編輯位置", "最後の編集位置へ移動", "마지막 편집 위치로 이동", "Ir a la última edición", "Aller à la dernière modification"},
		"Index":                                 {"暂存区", "暫存區", "インデックス", "인덱스", "Índice", "Zone de préparation"},
		"Local history":                         {"本地历史", "本機歷史", "ローカル履歴", "로컬 기록", "Historial local", "Historique local"},
		"Newer":                                 {"较新版本", "較新版本", "新しい版", "최신 버전으로", "Más reciente", "Plus récent"},
		"Next change":                           {"下一处改动", "下一處變更", "次の変更", "다음 변경", "Cambio siguiente", "Modification suivante"},
		"No changes to stage":                   {"没有可暂存的改动", "沒有可暫存的變更", "ステージする変更がありません", "스테이징할 변경 없음", "No hay cambios para preparar", "Aucune modification à préparer"},
		"No local history":                      {"暂无本地历史", "沒有本機歷史", "ローカル履歴なし", "로컬 기록 없음", "Sin historial local", "Aucun historique local"},
		"Older":                                 {"较早版本", "較早版本", "古い版", "이전 버전으로", "Más antiguo", "Plus ancien"},
		"Open files on disk":                    {"已打开文件（磁盘内容）", "已開啟檔案（磁碟內容）", "開いたファイル（ディスク上）", "열린 파일 (디스크)", "Archivos abiertos en disco", "Fichiers ouverts sur disque"},
		"Previous change":                       {"上一处改动", "上一處變更", "前の変更", "이전 변경", "Cambio anterior", "Modification précédente"},
		"Record workspace history this session": {"本次会话记录工作区历史", "本次工作階段記錄工作區歷史", "このセッションでワークスペースの履歴を記録", "이번 세션에 작업 공간 기록 저장", "Registrar el historial del espacio durante esta sesión", "Enregistrer l’historique de l’espace durant cette session"},
		"Removed lines":                         {"删除行", "刪除行", "削除行", "삭제된 줄", "Líneas eliminadas", "Lignes supprimées"},
		"Restore to editor":                     {"恢复到编辑器", "還原到編輯器", "エディターに復元", "편집기로 복원", "Restaurar en el editor", "Restaurer dans l’éditeur"},
		"Revert change":                         {"撤销此处改动", "還原此處變更", "変更を元に戻す", "변경 되돌리기", "Revertir cambio", "Annuler la modification"},
		"Review and stage hunk":                 {"审查并暂存差异块", "審閱並暫存差異區塊", "差分を確認してステージ", "변경 블록 검토 및 스테이징", "Revisar y preparar bloque", "Examiner et préparer le bloc"},
		"Search scope":                          {"搜索范围", "搜尋範圍", "検索範囲", "검색 범위", "Ámbito de búsqueda", "Portée de la recherche"},
		"Selected files":                        {"所选文件", "所選檔案", "選択したファイル", "선택한 파일", "Archivos seleccionados", "Fichiers sélectionnés"},
		"Selection with location":               {"选区及位置", "選取範圍與位置", "選択範囲と位置", "선택 영역 및 위치", "Selección con ubicación", "Sélection avec emplacement"},
		"Show history":                          {"查看历史", "檢視歷史", "履歴を表示", "기록 보기", "Ver historial", "Afficher l’historique"},
		"Stage selected hunk":                   {"暂存选中的差异块", "暫存選取的差異區塊", "選択した差分をステージ", "선택한 블록 스테이징", "Preparar bloque seleccionado", "Préparer le bloc sélectionné"},
		"Staged files":                          {"已暂存文件", "已暫存檔案", "ステージ済みファイル", "스테이징된 파일", "Archivos preparados", "Fichiers préparés"},
		"Stop recording workspace history":      {"停止记录工作区历史", "停止記錄工作區歷史", "ワークスペースの履歴記録を停止", "작업 공간 기록 중지", "Dejar de registrar el historial", "Arrêter l’enregistrement de l’historique"},
		"Unreviewed files":                      {"未审阅文件", "未審閱檔案", "未確認のファイル", "검토하지 않은 파일", "Archivos sin revisar", "Fichiers non examinés"},
		"Unstaged files":                        {"未暂存文件", "未暫存檔案", "未ステージのファイル", "스테이징되지 않은 파일", "Archivos sin preparar", "Fichiers non préparés"},
	} {
		for i, lang := range languages {
			all[lang][key] = values[i]
		}
	}
}

func init() { register(addEditorReviewWords) }
