package i18n

// One-click hunk actions share the additive-catalog pattern used by the patch
// workflows. Keeping safety explanations beside their labels also covers the
// dynamically selected disabled-reason strings.
var hunkActionTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Stage hunk", "暂存差异块", "暫存差異區塊", "ハンクをステージ", "Preparar bloque", "Indexer le bloc"},
	{"Unstage hunk", "取消暂存差异块", "取消暫存差異區塊", "ハンクのステージを解除", "Quitar el bloque del área de preparación", "Retirer le bloc de l’index"},
	{"Discard hunk", "丢弃差异块", "捨棄差異區塊", "ハンクを破棄", "Descartar bloque", "Abandonner le bloc"},
	{"Previous hunk", "上一个差异块", "上一個差異區塊", "前のハンク", "Bloque anterior", "Bloc de diff précédent"},
	{"Next hunk", "下一个差异块", "下一個差異區塊", "次のハンク", "Bloque siguiente", "Bloc de diff suivant"},
	{"Hunk %d/%d", "差异块 %d/%d", "差異區塊 %d/%d", "ハンク %d/%d", "Bloque %d/%d", "Bloc %d/%d"},
	{"Stage only the current hunk (s), leaving other hunks unstaged", "仅暂存当前差异块 (s)，其他差异块保持未暂存", "僅暫存目前差異區塊 (s)，其他差異區塊保持未暫存", "現在のハンクだけをステージし、他のハンクは未ステージのままにします (s)", "Preparar solo el bloque actual (s) y dejar los demás sin preparar", "Indexer uniquement le bloc actuel (s), sans indexer les autres"},
	{"Unstage only the current hunk (s); leave it in the working tree", "仅取消暂存当前差异块 (s)，并保留在工作区中", "僅取消暫存目前差異區塊 (s)，並保留在工作區中", "現在のハンクだけをステージ解除し、作業ツリーには残します (s)", "Quitar solo el bloque actual del área de preparación (s) y conservarlo en el árbol de trabajo", "Retirer uniquement le bloc actuel de l’index (s) en le conservant dans l’arbre de travail"},
	{"Discard the current hunk after confirmation (d); keep the index untouched", "确认后丢弃当前差异块 (d)，暂存区不受影响", "確認後捨棄目前差異區塊 (d)，暫存區不受影響", "確認後に現在のハンクを破棄し、インデックスは変更しません (d)", "Descartar el bloque actual tras confirmarlo (d); el índice permanece intacto", "Abandonner le bloc actuel après confirmation (d), sans modifier l’index"},
	{"Go to the previous diff hunk ([)", "转到上一个差异块 ([)", "轉到上一個差異區塊 ([)", "前の差分ハンクへ移動 ([)", "Ir al bloque anterior del diff ([)", "Aller au bloc de diff précédent ([)"},
	{"Go to the next diff hunk (])", "转到下一个差异块 (])", "轉到下一個差異區塊 (])", "次の差分ハンクへ移動 (])", "Ir al bloque siguiente del diff (])", "Aller au bloc de diff suivant (])"},
	{"Hunk action unavailable", "差异块操作不可用", "差異區塊操作不可用", "ハンク操作は利用できません", "Acción de bloque no disponible", "Action sur le bloc indisponible"},
	{"No current hunk", "没有当前差异块", "沒有目前差異區塊", "現在のハンクはありません", "No hay ningún bloque actual", "Aucun bloc de diff actif"},
	{"Nothing to change", "没有可更改的内容", "沒有可變更的內容", "変更するものはありません", "No hay nada que cambiar", "Rien à modifier"},
	{"Discard Hunk", "丢弃差异块", "捨棄差異區塊", "ハンクを破棄", "Descartar bloque", "Abandonner le bloc"},
	{"Discard hunk %d of %d in %s?", "要丢弃第 %d/%d 个差异块（%s）吗？", "要捨棄第 %d/%d 個差異區塊（%s）嗎？", "ハンク %d/%d（%s）を破棄しますか？", "¿Descartar el bloque %d de %d en %s?", "Abandonner le bloc %d sur %d dans %s ?"},
	{"Only this hunk's working-tree changes are removed; the index and staged changes stay untouched. A recovery copy is kept for 7 days in Saved work.", "仅移除此差异块在工作区中的更改，暂存区中的更改保持不变。恢复副本会在“已保存的工作”中保留 7 天。", "僅移除此差異區塊在工作區中的變更，暫存區中的變更保持不變。復原副本會在「已儲存的工作」中保留 7 天。", "このハンクの作業ツリー上の変更だけを削除し、インデックスとステージ済みの変更は保持します。復元コピーは「保存した作業」に 7 日間保存されます。", "Solo se eliminan los cambios de este bloque en el árbol de trabajo; el índice y los cambios preparados permanecen intactos. Se conserva una copia de recuperación durante 7 días en Trabajo guardado.", "Seules les modifications de ce bloc dans l’arbre de travail sont supprimées. L’index et les modifications indexées restent intacts. Une copie de récupération est conservée pendant 7 jours dans « Travail enregistré »."},
	{"Only this hunk's working-tree changes are removed; the index and staged changes stay untouched. A copy of the file is saved, so Ctrl+Z can bring the hunk back.", "仅移除此差异块在工作区中的更改，暂存区中的更改保持不变。会保存该文件的副本，可用 Ctrl+Z 找回此差异块。", "僅移除此差異區塊在工作區中的變更，暫存區中的變更保持不變。會儲存該檔案的副本，可用 Ctrl+Z 找回此差異區塊。", "このハンクの作業ツリー上の変更だけを削除し、インデックスとステージ済みの変更は保持します。ファイルのコピーを保存するため、Ctrl+Z でハンクを戻せます。", "Solo se eliminan los cambios de este bloque en el árbol de trabajo; el índice y los cambios preparados permanecen intactos. Se guarda una copia del archivo, así que Ctrl+Z puede recuperar el bloque.", "Seules les modifications de ce bloc dans l’arbre de travail sont supprimées. L’index et les modifications indexées restent intacts. Une copie du fichier est enregistrée pour permettre de restaurer le bloc avec Ctrl+Z."},
	{"Only these lines' working-tree changes are removed; the index and staged changes stay untouched. A copy of the file is saved, so Ctrl+Z can bring the lines back.", "只会移除这些行在工作区中的更改，暂存区中的更改保持不变。会保存该文件的副本，可用 Ctrl+Z 找回这些行。", "只會移除這些行在工作區中的變更，暫存區中的變更保持不變。會儲存該檔案的副本，可用 Ctrl+Z 找回這些行。", "これらの行の作業ツリー上の変更だけを削除し、インデックスとステージ済みの変更は保持します。ファイルのコピーを保存するため、Ctrl+Z で行を戻せます。", "Solo se quitan los cambios de estas líneas en el árbol de trabajo; el índice y los cambios preparados permanecen intactos. Se guarda una copia del archivo, así que Ctrl+Z puede recuperar las líneas.", "Seules les modifications de ces lignes dans l’arbre de travail sont supprimées ; l’index et les modifications indexées sont préservés. Une copie du fichier est enregistrée : Ctrl+Z peut rétablir les lignes."},
	{"Discarded hunk in %s", "已丢弃 %s 中的差异块", "已捨棄 %s 中的差異區塊", "%s のハンクを破棄しました", "Bloque descartado en %s", "Bloc abandonné dans %s"},
	{"Stage or unstage the current diff hunk", "暂存或取消暂存当前差异块", "暫存或取消暫存目前差異區塊", "現在の diff ハンクをステージまたはステージ解除", "Preparar o quitar de la preparación el bloque actual del diff", "Indexer le bloc de diff actuel ou le retirer de l’index"},
	{"Switch between staged and unstaged diff", "切换已暂存和未暂存的差异", "切換已暫存和未暫存的差異", "ステージ済みと未ステージの差分を切り替え", "Alternar entre el diff preparado y el no preparado", "Basculer entre les différences indexées et non indexées"},
	{"Discard the current working-tree diff hunk after confirmation", "确认后丢弃当前工作区差异块", "確認後捨棄目前工作區差異區塊", "確認後に現在の作業ツリー diff ハンクを破棄", "Descartar el bloque actual del diff del árbol de trabajo tras confirmarlo", "Abandonner le bloc de diff actuel de l’arbre de travail après confirmation"},
	{"Choose a changed file first.", "请先选择一个已更改的文件。", "請先選擇一個已變更的檔案。", "先に変更のあるファイルを選択してください。", "Elige primero un archivo modificado.", "Choisissez d’abord un fichier modifié."},
	{"Combined conflict diffs cannot be staged or discarded by hunk. Resolve the conflict or use a whole-file action.", "冲突的组合差异不能按差异块暂存或丢弃。请解决冲突，或改用针对整个文件的操作。", "衝突的組合差異無法按差異區塊暫存或捨棄。請解決衝突，或改用針對整個檔案的操作。", "競合の結合 diff はハンク単位でステージまたは破棄できません。競合を解決するか、ファイル全体に対する操作を使用してください。", "Los diffs combinados de conflictos no se pueden preparar ni descartar por bloques. Resuelve el conflicto o usa una acción para el archivo completo.", "Les diffs combinés des fichiers en conflit ne peuvent être ni indexés ni abandonnés par bloc. Résolvez le conflit ou utilisez une action sur le fichier entier."},
	{"Wait for this file's diff to load.", "请等待此文件的差异加载完成。", "請等待此檔案的差異載入完成。", "このファイルの diff が読み込まれるまでお待ちください。", "Espera a que cargue el diff de este archivo.", "Attendez le chargement du diff de ce fichier."},
	{"The current diff could not be read. Refresh it before changing a hunk.", "无法读取当前差异。请刷新后再修改差异块。", "無法讀取目前差異。請重新整理後再修改差異區塊。", "現在の diff を読み取れませんでした。ハンクを変更する前に再読み込みしてください。", "No se pudo leer el diff actual. Actualízalo antes de cambiar un bloque.", "Impossible de lire le diff actuel. Actualisez-le avant de modifier un bloc."},
	{"A staged deletion can only be unstaged as a whole file.", "已暂存的删除只能按整个文件取消暂存。", "已暫存的刪除只能按整個檔案取消暫存。", "ステージされた削除はファイル全体でのみステージ解除できます。", "Una eliminación preparada solo se puede quitar del área de preparación para el archivo completo.", "Une suppression indexée ne peut être retirée de l’index que pour le fichier entier."},
	{"The current file has no textual diff hunks.", "当前文件没有文本差异块。", "目前檔案沒有文字差異區塊。", "現在のファイルにはテキスト形式の diff ハンクがありません。", "El archivo actual no tiene bloques de diff de texto.", "Le diff du fichier actuel ne contient aucun bloc de texte."},
	{"Binary changes cannot be divided into hunks. Use the whole-file actions instead.", "二进制更改不能拆分为差异块。请改用针对整个文件的操作。", "二進位變更無法拆分為差異區塊。請改用針對整個檔案的操作。", "バイナリ変更はハンクに分割できません。ファイル全体に対する操作を使用してください。", "Los cambios binarios no se pueden dividir en bloques. Usa las acciones para el archivo completo.", "Les modifications binaires ne peuvent pas être divisées en blocs. Utilisez les actions sur le fichier entier."},
	{"This diff has no content hunks to change.", "此差异中没有可更改的差异块。", "此差異中沒有可變更的差異區塊。", "この diff には変更可能なハンクがありません。", "Este diff no contiene bloques de contenido que se puedan cambiar.", "Ce diff ne contient aucun bloc de contenu à modifier."},
	{"Mode-only changes cannot be divided into hunks. Use the whole-file actions instead.", "仅更改文件模式的内容不能拆分为差异块。请改用针对整个文件的操作。", "僅變更檔案模式的內容無法拆分為差異區塊。請改用針對整個檔案的操作。", "モードのみの変更はハンクに分割できません。ファイル全体に対する操作を使用してください。", "Los cambios que afectan solo al modo no se pueden dividir en bloques. Usa las acciones para el archivo completo.", "Les modifications portant uniquement sur le mode du fichier ne peuvent pas être divisées en blocs. Utilisez les actions sur le fichier entier."},
}

func addHunksWords(all catalogSet) {
	for _, entry := range hunkActionTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addHunksWords) }
