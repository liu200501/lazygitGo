package i18n

// Editing a file in its diff, and copying a reference to lines.
var editReferenceTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"This file has been deleted", "此文件已被删除", "此檔案已被刪除", "このファイルは削除されています", "Este archivo se ha eliminado", "Ce fichier a été supprimé"},
	{"This file is staged", "此文件已暂存", "此檔案已暫存", "このファイルはステージ済みです", "Este archivo está preparado", "Ce fichier est indexé"},
	{"Unstage it, then edit.", "请先取消暂存，再编辑。", "請先取消暫存，再編輯。", "ステージを解除してから編集してください。", "Quítalo del área de preparación y luego edítalo.", "Désindexez-le, puis modifiez-le."},
	{"These changes are staged", "这些改动已暂存", "這些變更已暫存", "これらの変更はステージ済みです", "Estos cambios están preparados", "Ces modifications sont indexées"},
	{"Unstage them to edit, or edit the file under Changes.", "请先取消暂存再编辑，或在“更改”列表里编辑该文件。", "請先取消暫存再編輯，或在「變更」清單裡編輯該檔案。", "ステージを解除するか、「変更」の一覧でファイルを編集してください。", "Quítalos del área de preparación o edita el archivo en Cambios.", "Désindexez-les ou modifiez le fichier sous Modifications."},
	{"Copy line reference", "复制行位置", "複製行位置", "行の参照をコピー", "Copiar referencia de líneas", "Copier la référence des lignes"},
	{"line reference", "行位置", "行位置", "行の参照", "referencia de líneas", "référence des lignes"},
	{"Edit in diff", "在差异中编辑", "在差異中編輯", "差分内で編集", "Editar en el diff", "Modifier dans le diff"},
	{"Edit the file here, with its changes marked", "在这里直接编辑文件，改动保持高亮", "在這裡直接編輯檔案，變更保持標示", "変更箇所を表示したまま、ここでファイルを編集します", "Edita el archivo aquí, con sus cambios marcados", "Modifiez le fichier ici, avec ses changements indiqués"},
	{"Save the file", "保存文件", "儲存檔案", "ファイルを保存", "Guardar el archivo", "Enregistrer le fichier"},
	{"Unsaved changes. %s saves.", "有未保存的修改，按 %s 保存。", "有未儲存的修改，按 %s 儲存。", "未保存の変更があります。%s で保存します。", "Cambios sin guardar. %s para guardar.", "Modifications non enregistrées. %s pour enregistrer."},
	{"Saved.", "已保存。", "已儲存。", "保存しました。", "Guardado.", "Enregistré."},
	{"Save your changes before staging?", "暂存前先保存修改吗？", "暫存前先儲存修改嗎？", "ステージする前に変更を保存しますか？", "¿Guardar los cambios antes de preparar?", "Enregistrer les modifications avant d’indexer ?"},
	{"Save and stage", "保存并暂存", "儲存並暫存", "保存してステージ", "Guardar y preparar", "Enregistrer et indexer"},
	{"Stage without them", "不保存，直接暂存", "不儲存，直接暫存", "保存せずにステージ", "Preparar sin ellos", "Indexer sans elles"},
	{"Your unsaved edits are discarded too, and cannot be restored.", "你未保存的修改也会被丢弃，且无法恢复。", "你未儲存的修改也會被捨棄，且無法復原。", "未保存の編集内容も破棄され、元に戻せません。", "Tus cambios sin guardar también se descartan y no se pueden recuperar.", "Vos modifications non enregistrées sont aussi abandonnées et irrécupérables."},
}

func addEditReferenceWords(all catalogSet) {
	for _, entry := range editReferenceTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addEditReferenceWords) }
