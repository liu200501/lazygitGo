package i18n

// Conflict Assistant keeps its source, lifecycle and safety
// vocabulary here. Keep dynamic status/source labels here as well as the statically
// audited controls so a language switch never leaves a mixed-language modal.
var assistTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Conflict Assistant", "冲突助手", "衝突助手", "競合アシスタント", "Asistente de conflictos", "Assistant de conflit"},
	{"AssistCommand (optional)", "AssistCommand（可选）", "AssistCommand（可選）", "AssistCommand（任意）", "AssistCommand (opcional)", "AssistCommand (facultatif)"},
	{"advisor {requestFile} {responseFile} {artifactDir}", "advisor {requestFile} {responseFile} {artifactDir}", "advisor {requestFile} {responseFile} {artifactDir}", "advisor {requestFile} {responseFile} {artifactDir}", "advisor {requestFile} {responseFile} {artifactDir}", "advisor {requestFile} {responseFile} {artifactDir}"},
	{"Conflict Assistant runs this JSON-file helper only after an explicit request. It receives only isolated request, response, and artifact paths; it never returns a Git patch.", "冲突助手仅在收到明确请求后运行这个基于 JSON 文件的辅助程序。它只接收隔离的请求、响应和产物路径，绝不会返回 Git 补丁。", "衝突助手僅在收到明確請求後執行這個以 JSON 檔案為基礎的輔助程式。它只接收隔離的請求、回應與產物路徑，絕不會回傳 Git 修補程式。", "競合アシスタントは、明示的に要求された場合にのみ、この JSON ファイルベースのヘルパーを実行します。受け取るのは分離されたリクエスト、レスポンス、生成物のパスのみで、Git パッチを返すことはありません。", "El asistente de conflictos ejecuta este auxiliar basado en archivos JSON solo tras una solicitud explícita. Solo recibe rutas aisladas para la solicitud, la respuesta y los artefactos; nunca devuelve un parche de Git.", "L’assistant de conflit n’exécute cet utilitaire de fichiers JSON qu’après une demande explicite. Il reçoit uniquement des chemins isolés pour la demande, la réponse et les artefacts ; il ne renvoie jamais de patch Git."},
	{"Cancel and discard this suggestion preview", "取消并丢弃此建议预览", "取消並捨棄此建議預覽", "この提案プレビューをキャンセルして破棄", "Cancelar y descartar esta vista previa de sugerencias", "Annuler et abandonner cet aperçu des suggestions"},
	{"Suggestion preview", "建议预览", "建議預覽", "提案プレビュー", "Vista previa de sugerencias", "Aperçu des suggestions"},
	{"Suggestion source:", "建议来源：", "建議來源：", "提案ソース：", "Origen de la sugerencia:", "Source de la suggestion :"},
	{"Preview region substitutions on a clone. Accept writes Result only and saves V2 recovery.", "在副本中预览各区域的替换效果。接受后只更新“结果”，并保存 V2 恢复数据。", "在複本中預覽各區域的替換。接受操作僅寫入結果，並儲存 V2 復原資料。", "クローン上で領域ごとの置換をプレビューします。受理すると結果のみが書き込まれ、V2 リカバリが保存されます。", "Previsualiza las sustituciones por región en un clon. Aceptar escribe solo el resultado y guarda la recuperación V2.", "Prévisualise les substitutions par région sur un clone. Accepter n’écrit que le résultat et enregistre la récupération V2."},
	{"Conflicted path:", "冲突路径：", "衝突路徑：", "競合パス：", "Ruta en conflicto:", "Chemin en conflit :"},
	{"Requesting suggestions…", "正在请求建议…", "正在請求建議…", "提案をリクエストしています…", "Solicitando sugerencias…", "Demande de suggestions…"},
	{"The source Result and Git state are read-only while the helper runs.", "辅助程序运行期间，源结果和 Git 状态保持只读。", "輔助程式執行期間，來源結果與 Git 狀態保持唯讀。", "ヘルパーの実行中、元の結果と Git の状態は読み取り専用です。", "El resultado de origen y el estado de Git permanecen en solo lectura mientras se ejecuta el auxiliar.", "Le résultat source et l’état Git restent en lecture seule pendant l’exécution de l’utilitaire."},
	{"Suggestions unavailable", "建议不可用", "建議不可用", "提案を利用できません", "Sugerencias no disponibles", "Suggestions indisponibles"},
	{"No suggestions yet", "暂无建议", "尚無建議", "提案はまだありません", "Aún no hay sugerencias", "Aucune suggestion pour le moment"},
	{"Choose Get region suggestions explicitly. Opening this dialog never runs external AI or changes your files.", "请显式选择“获取区域建议”。打开此对话框绝不会运行外部 AI 或修改文件。", "請明確選擇「取得區域建議」。開啟此對話框絕不會執行外部 AI 或修改檔案。", "「領域の提案を取得」を明示的に選択してください。このダイアログを開くだけでは外部 AI を実行せず、ファイルも変更しません。", "Elige explícitamente «Obtener sugerencias por región». Abrir este diálogo nunca ejecuta IA externa ni modifica tus archivos.", "Choisissez explicitement « Obtenir des suggestions par région ». L’ouverture de cette boîte de dialogue n’exécute jamais d’IA externe et ne modifie pas vos fichiers."},
	{"Region suggestions and reasons", "区域建议及理由", "區域建議及理由", "領域の提案と理由", "Sugerencias y motivos por región", "Suggestions et motifs par région"},
	{"Region %d · original lines %d–%d", "区域 %d · 原始第 %d–%d 行", "區域 %d · 原始第 %d–%d 行", "領域 %d · 元の %d–%d 行", "Región %d · líneas originales %d–%d", "Région %d · lignes d’origine %d–%d"},
	{"Excluded; Accept is disabled for this incomplete Result", "已排除；结果不完整，接受操作已禁用", "已排除；結果不完整，接受操作已停用", "除外済み。結果が不完全なため受理ボタンは無効です", "Excluida; Aceptar está desactivado porque el resultado está incompleto", "Exclue ; Accepter est désactivé, car le résultat est incomplet"},
	{"Reason:", "理由：", "理由：", "理由：", "Motivo:", "Motif :"},
	{"No suggestion reason was supplied.", "未提供建议理由。", "未提供建議理由。", "提案の理由は提供されませんでした。", "No se proporcionó un motivo para la sugerencia.", "Aucun motif n’a été fourni pour la suggestion."},
	{"Substitution:", "替换内容：", "替換內容：", "置換内容：", "Sustitución:", "Substitution :"},
	{"Result before/after preview", "结果前后预览", "結果前後預覽", "結果の前後比較", "Vista previa del resultado antes y después", "Aperçu du résultat avant/après"},
	{"Computed in memory from a cloned conflict state. No working-tree write, undo edit, stage, continue, commit, or hook has run.", "完全根据克隆的冲突状态在内存中计算；未写入工作区、修改撤销记录、暂存、继续、提交或运行钩子。", "完全根據複製的衝突狀態在記憶體中計算；未寫入工作區、修改復原記錄、暫存、繼續、提交或執行掛鉤。", "クローンした競合状態からメモリ内で計算します。作業ツリーへの書き込み、アンドゥ情報の変更、ステージ、続行、コミット、フックの実行は行われていません。", "Calculado en memoria a partir de un estado de conflicto clonado. No se ha escrito en el árbol de trabajo, editado el historial de deshacer, preparado cambios, continuado la operación, confirmado ni ejecutado hooks.", "Calculé en mémoire à partir d’un état de conflit cloné. Aucune écriture dans l’arbre de travail, modification de l’historique d’annulation, indexation, continuation, création de commit ou exécution de hook n’a eu lieu."},
	{"Accept requires a suggestion for every original region; explicit exclusions are preserved only for review.", "接受前，每个原始区域都必须有建议；显式排除仅供审查，不会纳入结果。", "接受前，每個原始區域都必須有建議；明確排除僅供審查，不會納入結果。", "受理するには、元のすべての領域に提案が必要です。明示的に除外した領域は確認用に保持されるだけで、受理されません。", "Para aceptar, cada región original debe tener una sugerencia; las exclusiones explícitas se conservan solo para revisión y no se aceptan.", "Pour accepter, chaque région d’origine doit avoir une suggestion ; les exclusions explicites sont conservées uniquement pour la revue et ne sont pas acceptées."},
	{"Cancel request", "取消请求", "取消請求", "リクエストをキャンセル", "Cancelar solicitud", "Annuler la demande"},
	{"Retire this generation; a late response cannot be accepted", "使本次请求失效；迟到的响应将无法被接受", "使本次請求失效；延遲回應將無法被接受", "この世代のリクエストを無効化します。遅れて届いた応答は受理できません", "Invalida esta generación de solicitudes; una respuesta tardía no podrá aceptarse", "Invalide cette génération de demandes ; une réponse tardive ne pourra pas être acceptée"},
	{"Request region suggestions from the configured JSON-file helper", "向已配置的 JSON 文件辅助程序请求区域建议", "向已設定的 JSON 檔案輔助程式請求區域建議", "設定済みの JSON ファイルヘルパーに領域の提案をリクエスト", "Solicitar sugerencias por región al auxiliar de archivos JSON configurado", "Demander des suggestions par région à l’utilitaire de fichiers JSON configuré"},
	{"Add an AssistCommand above; no external helper runs without one", "请在上方添加 AssistCommand；未配置时不会运行外部辅助程序", "請在上方新增 AssistCommand；未設定時不會執行外部輔助程式", "上の AssistCommand を追加してください。未設定の場合、外部ヘルパーは実行されません", "Añade un AssistCommand arriba; sin él no se ejecuta ningún auxiliar externo", "Ajoutez un AssistCommand ci-dessus ; sans lui aucun utilitaire externe ne s’exécute"},
	{"Get region suggestions", "获取区域建议", "取得區域建議", "領域の提案を取得", "Obtener sugerencias por región", "Obtenir des suggestions par région"},
	{"Validate path, raw bytes, index stages, and operation fingerprint; then write Result only", "验证路径、原始字节、索引阶段和操作指纹，然后仅写入结果", "驗證路徑、原始位元組、索引階段與操作指紋，然後僅寫入結果", "パス、生バイト、インデックスステージ、操作フィンガープリントを検証し、結果のみを書き込みます", "Valida la ruta, los bytes sin procesar, las etapas del índice y la huella de la operación; después escribe solo el resultado", "Vérifier le chemin, les octets bruts, les étapes de l’index et l’empreinte de l’opération, puis écrire uniquement le résultat"},
	{"Accept is unavailable while any region is explicitly excluded", "存在显式排除的区域时，无法接受", "存在明確排除的區域時，無法接受", "明示的に除外された領域がある間は受理できません", "No se puede aceptar mientras alguna región esté excluida explícitamente", "Impossible d’accepter tant qu’une région est explicitement exclue"},
	{"Accept Result only", "仅接受结果", "僅接受結果", "結果のみを受理", "Aceptar solo el resultado", "Accepter uniquement le résultat"},
	{"Preview region suggestions on a clone; Accept writes Result only", "在副本中预览各区域的建议，接受后只更新“结果”", "在複本中預覽區域建議；接受操作僅寫入結果", "クローンで領域の提案をプレビューします。受理すると結果のみが書き込まれます", "Previsualiza sugerencias por región en un clon; Aceptar escribe solo el resultado", "Prévisualise les suggestions par région sur un clone ; Accepter n’écrit que le résultat"},

	// Dynamic source and lifecycle labels.
	{"Not configured", "未配置", "未設定", "未設定", "No configurado", "Non configuré"},
	{"External Agent Profile helper", "外部智能体配置辅助程序", "外部 AI 代理設定輔助程式", "外部エージェントプロファイルのヘルパー", "Auxiliar externo del perfil de agente", "Utilitaire externe du profil d’agent"},
	{"Injected preview advisor", "注入的建议预览器", "注入的建議預覽器", "注入されたプレビューアドバイザー", "Asesor de vista previa inyectado", "Conseiller d’aperçu injecté"},
	{"No suggestions requested", "尚未请求建议", "尚未請求建議", "提案はまだリクエストされていません", "No se han solicitado sugerencias", "Aucune suggestion demandée"},
	{"Source unavailable", "来源不可用", "來源不可用", "ソースを利用できません", "Origen no disponible", "Source indisponible"},
	{"Requesting validated region suggestions", "正在请求并验证区域建议", "正在請求並驗證區域建議", "領域の提案をリクエストして検証しています", "Solicitando y validando sugerencias por región", "Demande et validation des suggestions par région"},
	{"Advice rejected", "建议已拒绝", "建議已拒絕", "提案を拒否しました", "Sugerencia rechazada", "Suggestion rejetée"},
	{"Source changed", "来源已更改", "來源已變更", "ソースが変更されました", "El origen cambió", "La source a changé"},
	{"Validated suggestions ready; no file or Git state changed", "建议已验证，可供预览；文件和 Git 状态均未更改", "建議已驗證，可供預覽；檔案和 Git 狀態均未變更", "検証済みの提案を表示できます。ファイルと Git の状態は変更されていません", "Sugerencias validadas disponibles; no se modificó ningún archivo ni el estado de Git", "Suggestions validées disponibles ; aucun fichier ni état Git n’a été modifié"},
	{"Accept refused", "无法接受结果", "無法接受結果", "受理を拒否しました", "Aceptación rechazada", "Acceptation refusée"},
	{"Accept unavailable", "无法接受", "無法接受", "受理できません", "Aceptación no disponible", "Acceptation indisponible"},
	{"Request canceled; nothing was written", "请求已取消；未写入任何内容", "請求已取消；未寫入任何內容", "リクエストをキャンセルしました。何も書き込まれていません", "Solicitud cancelada; no se escribió nada", "Demande annulée ; rien n’a été écrit"},

	// Result-only and index-only completion messages.
	{"Accepted Conflict Assistant Result", "已接受冲突助手的结果", "已接受衝突助手的結果", "競合アシスタントの結果を受理しました", "Resultado del asistente de conflictos aceptado", "Résultat de l’assistant de conflit accepté"},
	{"Conflict Result saved", "冲突结果已保存", "衝突結果已儲存", "競合の結果を保存しました", "Resultado del conflicto guardado", "Résultat du conflit enregistré"},
	{"Only Result changed; index and operation were preserved. V2 recovery: %s", "仅更改了结果；索引和操作保持不变。V2 恢复数据：%s", "僅變更了結果；索引與操作保持不變。V2 復原資料：%s", "結果のみを変更しました。インデックスと操作は保持されています。V2 リカバリ: %s", "Solo cambió el resultado; se conservaron el índice y la operación. Recuperación V2: %s", "Seul le résultat a changé ; l’index et l’opération ont été conservés. Récupération V2 : %s"},
}

func init() {
	for _, entry := range assistTranslations {
		Translations["zh-Hans"][entry.English] = entry.ZhHans
		Translations["zh-Hant"][entry.English] = entry.ZhHant
		Translations["ja"][entry.English] = entry.Japanese
		Translations["es"][entry.English] = entry.Spanish
		Translations["fr"][entry.English] = entry.French
	}
}
