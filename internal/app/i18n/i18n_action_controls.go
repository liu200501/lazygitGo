package i18n

// Conflict/hunk presentation, disabled explanations, and contextual action
// help use the same additive-catalog pattern as the hunk workflow itself.
var ActionControlTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"File details", "文件详情", "檔案詳細資料", "ファイル詳細", "Detalles del archivo", "Détails du fichier"},
	{"Conflict content", "冲突内容", "衝突內容", "競合の内容", "Contenido del conflicto", "Contenu du conflit"},
	{"Conflict toolbar", "冲突工具栏", "衝突工具列", "競合ツールバー", "Barra de herramientas de conflicto", "Barre d’outils de conflit"},
	{"Repository header", "仓库标题栏", "儲存庫標題列", "リポジトリヘッダー", "Encabezado del repositorio", "En-tête du dépôt"},
	{"Conflict and hunk buttons", "冲突和差异块按钮", "衝突與差異區塊按鈕", "競合とハンクのボタン", "Botones para conflictos y bloques", "Boutons de conflit et de bloc"},
	{"Choose compact icons or add visible action labels", "选择紧凑图标，或显示操作标签", "選擇精簡圖示，或顯示操作標籤", "コンパクトなアイコン、または操作ラベル付きを選択", "Elige iconos compactos o añade etiquetas visibles", "Choisissez des icônes compactes ou ajoutez des libellés visibles"},
	{"Icons", "图标", "圖示", "アイコン", "Iconos", "Icônes"},
	{"Icons + labels", "图标 + 标签", "圖示 + 標籤", "アイコン + ラベル", "Iconos + etiquetas", "Icônes + libellés"},
	{"Conflict and hunk button style", "冲突和差异块按钮样式", "衝突與差異區塊按鈕樣式", "競合とハンクのボタンスタイル", "Estilo de los botones para conflictos y bloques", "Style des boutons de conflit et de bloc"},
	{"Show conflict and Changes hunk actions as icons or icons with labels", "将冲突操作和“更改”页的差异块操作显示为图标或图标加标签", "將衝突操作和「變更」頁的差異區塊操作顯示為圖示或圖示加標籤", "競合操作と「変更」ページのハンク操作をアイコン、またはアイコンとラベルで表示", "Muestra las acciones de conflicto y las de bloques de Cambios como iconos o iconos con etiquetas", "Afficher les actions de résolution des conflits et les actions sur les blocs de l’onglet Modifications sous forme d’icônes avec ou sans libellé"},
	{"Wait for the current Git action to finish.", "请等待当前 Git 操作完成。", "請等待目前 Git 操作完成。", "現在の Git 操作が完了するまでお待ちください。", "Espera a que termine la acción actual de Git.", "Attendez la fin de l’action Git en cours."},
	{"Open a repository before changing hunks.", "打开仓库后才能更改差异块。", "開啟儲存庫後才能變更差異區塊。", "ハンクを変更する前にリポジトリを開いてください。", "Abre un repositorio antes de cambiar bloques.", "Ouvrez un dépôt avant de modifier les blocs de diff."},
	{"Switch to Result to change the conflict.", "切换到“结果”以编辑冲突解决方案。", "切換至「結果」以編輯衝突解決方案。", "競合を変更するには「結果」に切り替えてください。", "Cambia a Resultado para editar la resolución del conflicto.", "Passez à Résultat pour modifier le conflit."},
	{"There are no conflict markers left to resolve.", "没有剩余的冲突标记可解决。", "已沒有需要解決的衝突標記。", "解決する競合マーカーは残っていません。", "No quedan marcadores de conflicto que resolver.", "Il ne reste aucun marqueur de conflit à résoudre."},
	{"Result already matches the initial conflict.", "“结果”已与初始冲突一致。", "「結果」已與初始衝突一致。", "「結果」は最初の競合と同じです。", "Resultado ya coincide con el conflicto inicial.", "Le résultat correspond déjà au conflit initial."},
	{"Undo the last conflict resolution without changing the index", "撤销上一次冲突处理，不更改暂存区", "復原上一次衝突處理，不變更暫存區", "インデックスを変更せずに前回の競合解決を元に戻す", "Deshacer la última resolución de conflicto sin cambiar el índice", "Annuler la dernière résolution de conflit sans modifier l’index"},
	{"No conflict markers remain for suggestions.", "没有剩余的冲突标记，无法生成解决建议。", "沒有剩餘的衝突標記，無法產生解決建議。", "提案の対象となる競合マーカーは残っていません。", "No quedan marcadores de conflicto para generar sugerencias.", "Il ne reste aucun marqueur de conflit pour les suggestions."},
	{"Show this action group with labels and unavailable reasons", "显示此操作分组的标签和不可用原因", "顯示此操作分組的標籤與不可用原因", "この操作グループのラベルと利用できない理由を表示", "Mostrar este grupo de acciones con etiquetas y motivos de no disponibilidad", "Afficher ce groupe d’actions avec les libellés et les motifs d’indisponibilité"},
	{"Whole-file conflict actions", "整个文件冲突操作", "整個檔案衝突操作", "ファイル全体の競合操作", "Acciones de conflicto para todo el archivo", "Actions de conflit sur le fichier entier"},
	{"Conflict navigation", "冲突导航", "衝突導覽", "競合ナビゲーション", "Navegación de conflictos", "Navigation entre conflits"},
	{"Conflict apply actions", "应用冲突解决方案的操作", "套用衝突解決方案的操作", "競合適用操作", "Acciones para aplicar resoluciones", "Actions d’application de la résolution"},
	{"Diff hunk actions", "差异块操作", "差異區塊操作", "ハンク操作", "Acciones de bloques de diff", "Actions sur les blocs du diff"},
	{"Select the conflict above", "选择上方的冲突", "選擇上方的衝突", "上の競合を選択", "Seleccionar el conflicto anterior", "Sélectionner le conflit précédent"},
	{"Select the conflict below", "选择下方的冲突", "選擇下方的衝突", "下の競合を選択", "Seleccionar el conflicto siguiente", "Sélectionner le conflit suivant"},
	{"Already at the first conflict.", "已位于第一个冲突。", "已位於第一個衝突。", "最初の競合です。", "Ya estás en el primer conflicto.", "Vous êtes déjà au premier conflit."},
	{"Already at the last conflict.", "已位于最后一个冲突。", "已位於最後一個衝突。", "最後の競合です。", "Ya estás en el último conflicto.", "Vous êtes déjà au dernier conflit."},
	{"Unstage only the current hunk; leave it in the working tree", "仅取消暂存当前差异块；将其保留在工作区中", "僅取消暫存目前差異區塊；將其保留在工作區中", "現在のハンクだけのステージを解除し、作業ツリーには残します", "Quitar solo el bloque actual del área de preparación y conservarlo en el árbol de trabajo", "Retirer uniquement le bloc actuel de l’index en le conservant dans l’arbre de travail"},
	{"Stage only the current hunk, leaving other hunks unstaged", "仅暂存当前差异块，其他差异块保持未暂存", "僅暫存目前差異區塊，其他差異區塊保持未暫存", "現在のハンクだけをステージし、他のハンクは未ステージのままにします", "Preparar solo el bloque actual y dejar los demás sin preparar", "Indexer uniquement le bloc actuel, sans indexer les autres"},
	{"Discard the current hunk after confirmation; keep the index untouched", "确认后丢弃当前差异块，暂存区不受影响", "確認後捨棄目前差異區塊，暫存區不受影響", "確認後に現在のハンクを破棄し、インデックスは変更しません", "Descartar el bloque actual tras confirmarlo y mantener intacto el índice", "Abandonner le bloc actuel après confirmation, sans modifier l’index"},
	{"No diff hunk is available.", "没有可用的差异块。", "沒有可用的差異區塊。", "利用できるハンクがありません。", "No hay ningún bloque de diff disponible.", "Aucun bloc de diff disponible."},
	{"Already at the first diff hunk.", "已位于第一个差异块。", "已位於第一個差異區塊。", "最初のハンクです。", "Ya estás en el primer bloque de diff.", "Vous êtes déjà au premier bloc de diff."},
	{"Already at the last diff hunk.", "已位于最后一个差异块。", "已位於最後一個差異區塊。", "最後のハンクです。", "Ya estás en el último bloque de diff.", "Vous êtes déjà au dernier bloc de diff."},
	{"Undo unsaved Result text, or the last hunk resolution when Result has no unsaved edits", "撤销“结果”中未保存的文本；如果没有未保存的编辑，则撤销上一次的冲突块解决操作", "復原「結果」中未儲存的文字；如果沒有未儲存的編輯，則復原上一次的衝突區塊處理", "「結果」の未保存テキストを元に戻すか、未保存の編集がなければ前回のハンク解決を元に戻す", "Deshacer el texto no guardado de Resultado o la última resolución de bloque si Resultado no tiene ediciones sin guardar", "Annuler les modifications non enregistrées du volet Résultat ou, à défaut, la dernière résolution de bloc"},
	{"Undo resolution restores Result to before the last hunk pick. It does not change the index or Git operation history; Undo can also reverse Restore initial conflict.", "“撤销冲突处理”会将“结果”恢复到上次选择冲突块版本之前，不会更改暂存区或 Git 操作历史。“撤销”也能撤销“恢复初始冲突”操作。", "「復原衝突處理」會將「結果」還原至上次選擇衝突區塊版本之前，不會變更暫存區或 Git 操作歷史。「復原」也能復原「還原初始衝突」操作。", "「解決を元に戻す」は「結果」を前回のハンク選択前に戻します。インデックスや Git 操作履歴は変更されず、「初期の競合状態に戻す」の取り消しにも使えます。", "Deshacer resolución devuelve Resultado al estado anterior a la última elección de bloque. No cambia el índice ni el historial de operaciones de Git; Deshacer también revierte Restaurar conflicto inicial.", "« Annuler la résolution » rétablit le volet Résultat tel qu’il était avant le dernier choix de bloc, sans modifier l’index ni l’historique des opérations Git. Vous pouvez aussi annuler la restauration du conflit initial."},
	{"Restore initial conflict resets Result to the conflict first opened, including markers removed by earlier picks. It does not reset a branch, index, or commit.", "“恢复初始冲突”会将“结果”重置为最初打开的冲突，包括先前选择时移除的标记。它不会重置分支、暂存区或提交。", "「還原初始衝突」會將「結果」重設為最初開啟的衝突，包括先前選擇時移除的標記。它不會重設分支、暫存區或提交。", "「初期の競合状態に戻す」は「結果」を最初に開いた競合へ戻し、以前の選択で削除されたマーカーも復元します。ブランチ、インデックス、コミットはリセットしません。", "Restaurar conflicto inicial restablece Resultado al conflicto abierto originalmente, incluidos los marcadores eliminados por elecciones anteriores. No restablece ramas, índices ni commits.", "Restaurer le conflit initial réinitialise Résultat au conflit ouvert au départ, y compris les marqueurs supprimés par les choix précédents. Cela ne réinitialise ni branche, ni index, ni commit."},
	{"Mark resolved stages the file exactly as it is. Combined conflict diffs cannot use Stage hunk or Discard hunk; resolve the conflict or choose a whole-file action instead.", "“标记为已解决”会按原样暂存文件。合并冲突的组合差异不支持“暂存差异块”和“丢弃差异块”。请解决冲突或对整个文件执行操作。", "「標記為已解決」會按原樣暫存檔案。合併衝突的組合差異不支援「暫存差異區塊」和「捨棄差異區塊」。請解決衝突或對整個檔案執行操作。", "「解決済みにする」はファイルをそのままステージします。競合の結合 diff では「ハンクをステージ」や「ハンクを破棄」は使えません。競合を解決するか、ファイル全体の操作を選んでください。", "Marcar como resuelto prepara el archivo tal como está. Los diffs de conflicto combinados no pueden usar Preparar bloque ni Descartar bloque; resuelve el conflicto o elige una acción para todo el archivo.", "« Marquer comme résolu » indexe le fichier tel quel. Les diffs combinés des conflits ne permettent pas d’indexer ou d’abandonner un bloc. Résolvez le conflit ou choisissez une action sur le fichier entier."},
	{"Conflict Assistant runs only after an explicit request. It previews suggestions on a clone; Accept writes Result only with V2 recovery and never stages, continues, or commits.", "冲突助手仅在你主动请求时运行，并在副本上预览建议。点击“接受”只会写入“结果”并保存 V2 恢复数据，不会暂存更改、继续 Git 操作或创建提交。", "衝突助手只會在你主動要求時執行，並在副本上預覽建議。按下「接受」只會寫入「結果」並儲存 V2 復原資料，不會暫存變更、繼續 Git 操作或建立提交。", "競合アシスタントは明示的に要求した場合にのみ実行され、コピー上で提案をプレビューします。「受理」では「結果」のみを書き込み、V2 復元データを保存します。ステージ、Git 操作の続行、コミットは行いません。", "El asistente de conflictos solo se ejecuta si lo solicitas y muestra las sugerencias en una copia. «Aceptar» solo escribe el resultado y guarda los datos de recuperación V2. No prepara cambios, no reanuda la operación ni crea commits.", "L’assistant de conflit s’exécute uniquement à votre demande et affiche un aperçu des suggestions sur une copie. « Accepter » écrit uniquement le résultat et enregistre les données de récupération V2. Cette action n’indexe aucune modification, ne reprend pas l’opération et ne crée aucun commit."},
	{"Stage hunk applies only the current hunk to the index. Unstage hunk reverses only that index hunk and leaves its content in the working tree.", "“暂存差异块”只将当前差异块加入暂存区。“取消暂存差异块”只将该块从暂存区移除，工作区中的更改会保留。", "「暫存差異區塊」只會將目前的差異區塊加入暫存區。「取消暫存差異區塊」只會將該區塊從暫存區移除，工作區中的變更會保留。", "「ハンクをステージ」は現在のハンクだけをインデックスに適用します。「ハンクのステージを解除」はそのインデックスハンクだけを取り消し、内容は作業ツリーに残します。", "Preparar bloque aplica solo el bloque actual al índice. Quitar el bloque del índice revierte solo ese bloque y conserva su contenido en el árbol de trabajo.", "« Indexer le bloc » ajoute uniquement le bloc actuel à l’index. « Retirer le bloc de l’index » annule uniquement l’indexation de ce bloc et conserve son contenu dans l’arbre de travail."},
	{"Discard hunk asks for confirmation, removes only the current working-tree hunk, leaves the index untouched, and can be undone with Ctrl+Z.", "“丢弃差异块”会先请求确认，再丢弃工作区中当前差异块的更改。暂存区不受影响，可按 Ctrl+Z 撤销。", "「捨棄差異區塊」會先要求確認，再捨棄工作區中目前差異區塊的變更。暫存區不受影響，可按 Ctrl+Z 復原。", "「ハンクを破棄」は確認を求め、現在の作業ツリーのハンクだけを削除し、インデックスは変更しません。Ctrl+Z で元に戻せます。", "Descartar bloque pide confirmación, elimina solo el bloque actual del árbol de trabajo, deja el índice intacto y se puede deshacer con Ctrl+Z.", "« Abandonner le bloc » demande confirmation puis annule les modifications du bloc actuel de l’arbre de travail sans toucher à l’index. Ctrl+Z permet d’annuler cette action."},
}

func addActionControlsWords(all catalogSet) {
	for _, entry := range ActionControlTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addActionControlsWords) }
