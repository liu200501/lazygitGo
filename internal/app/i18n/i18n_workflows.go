package i18n

// Three-way merge, precision-stash, moved-line, and media-review strings are
// shared by their panes, notifications, confirmations, and accessibility labels.
func advancedWorkflowTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Base": "基础版本", "Current": "当前", "Incoming": "传入", "Result": "结果",
			"Read the common ancestor from index stage 1": "读取索引阶段 1 的共同祖先",
			"Read the current branch from index stage 2":  "读取索引阶段 2 的当前分支",
			"Read the incoming branch from index stage 3": "读取索引阶段 3 的传入分支",
			"Edit the resolution in the working tree":     "在工作区中编辑解决结果",
			"Immutable merge stage":                       "只读合并版本", "No version at this stage": "此阶段没有文件版本",
			"This side deleted the file, or never added it.": "这一侧删除了文件，或从未添加该文件。",
			"Moved to line %d": "移至第 %d 行", "Moved from line %d": "从第 %d 行移来", "Selected line": "选中的行",
			"Stash selected lines": "储藏选中的行", "Save only the selected lines in a stash": "仅将选中的行保存到储藏",
			"Save only the selected lines to restore them later.":                                                "仅保存选中的行，以便以后恢复。",
			"Save only the selected file to restore it later.":                                                   "仅保存所选文件，以便以后恢复。",
			"Only the selected lines are saved and removed. The rest of this file and the index stay unchanged.": "仅将选中的行保存到储藏并移除。此文件的其余部分和暂存区保持不变。",
			"Only the selected file is saved and removed. Other changed files stay exactly as they are.":         "只储藏所选文件的更改，并从工作区移除这些更改。其他文件保持不变。",
			"Stashed selected lines": "已储藏选中的行", "Stashed selected file": "已储藏所选文件", "Stash selected file": "储藏所选文件",
			"Before": "之前", "After": "之后", "No file on this side": "这一侧没有文件", "Preview unavailable": "无法预览",
			"This side is not a supported image": "这一侧不是受支持的图像", "Image has more than 40 million pixels": "图像超过 4000 万像素",
			"This side could not be decoded": "无法解码这一侧", "%s image: %s": "%s 图像：%s",
			"Image is larger than 10 MiB": "图像大于 10 MiB", "Git LFS object is not available locally": "本地没有此 Git LFS 对象",
			"Local Git LFS object has the wrong size": "本地 Git LFS 对象大小不正确", "Local Git LFS object failed its checksum": "本地 Git LFS 对象校验失败",
		},
		"zh-Hant": {
			"Base": "基礎版本", "Current": "目前", "Incoming": "傳入", "Result": "結果",
			"Read the common ancestor from index stage 1": "讀取索引階段 1 的共同祖先",
			"Read the current branch from index stage 2":  "讀取索引階段 2 的目前分支",
			"Read the incoming branch from index stage 3": "讀取索引階段 3 的傳入分支",
			"Edit the resolution in the working tree":     "在工作區中編輯解決結果",
			"Immutable merge stage":                       "唯讀合併版本", "No version at this stage": "此階段沒有檔案版本",
			"This side deleted the file, or never added it.": "這一側刪除了檔案，或從未新增該檔案。",
			"Moved to line %d": "移至第 %d 行", "Moved from line %d": "從第 %d 行移來", "Selected line": "選取的行",
			"Stash selected lines": "儲藏選取的行", "Save only the selected lines in a stash": "僅將選取的行儲存到儲藏",
			"Save only the selected lines to restore them later.":                                                "僅儲存選取的行，以便日後還原。",
			"Save only the selected file to restore it later.":                                                   "僅儲存所選檔案，以便日後還原。",
			"Only the selected lines are saved and removed. The rest of this file and the index stay unchanged.": "僅將選取的行儲存到儲藏並移除。此檔案其餘部分及暫存區保持不變。",
			"Only the selected file is saved and removed. Other changed files stay exactly as they are.":         "僅儲藏所選檔案的變更，並從工作區移除這些變更。其他檔案維持原樣。",
			"Stashed selected lines": "已儲藏選取的行", "Stashed selected file": "已儲藏所選檔案", "Stash selected file": "儲藏所選檔案",
			"Before": "之前", "After": "之後", "No file on this side": "這一側沒有檔案", "Preview unavailable": "無法預覽",
			"This side is not a supported image": "這一側不是支援的影像", "Image has more than 40 million pixels": "影像超過 4000 萬畫素",
			"This side could not be decoded": "無法解碼這一側", "%s image: %s": "%s 影像：%s",
			"Image is larger than 10 MiB": "影像大於 10 MiB", "Git LFS object is not available locally": "本機沒有此 Git LFS 物件",
			"Local Git LFS object has the wrong size": "本機 Git LFS 物件大小不正確", "Local Git LFS object failed its checksum": "本機 Git LFS 物件校驗失敗",
		},
		"ja": {
			"Base": "ベース", "Current": "現在", "Incoming": "相手側", "Result": "結果",
			"Read the common ancestor from index stage 1": "インデックス ステージ 1 から共通祖先を読む",
			"Read the current branch from index stage 2":  "インデックス ステージ 2 から現在のブランチを読む",
			"Read the incoming branch from index stage 3": "インデックス ステージ 3 から相手側ブランチを読む",
			"Edit the resolution in the working tree":     "作業ツリーで解決結果を編集",
			"Immutable merge stage":                       "マージ用のバージョン（読み取り専用）", "No version at this stage": "このステージにはファイルがありません",
			"This side deleted the file, or never added it.": "この側でファイルが削除されたか、もともと存在していませんでした。",
			"Moved to line %d": "%d 行目へ移動", "Moved from line %d": "%d 行目から移動", "Selected line": "選択した行",
			"Stash selected lines": "選択した行をスタッシュ", "Save only the selected lines in a stash": "選択した行だけをスタッシュに保存",
			"Save only the selected lines to restore them later.":                                                "後で復元できるよう、選択した行だけを保存します。",
			"Save only the selected file to restore it later.":                                                   "後で復元できるよう、選択したファイルだけを保存します。",
			"Only the selected lines are saved and removed. The rest of this file and the index stay unchanged.": "選択した行だけをスタッシュに保存して削除します。ファイルの残りとインデックスは変更されません。",
			"Only the selected file is saved and removed. Other changed files stay exactly as they are.":         "選択したファイルの変更だけをスタッシュし、作業ツリーから取り除きます。他のファイルは変更しません。",
			"Stashed selected lines": "選択した行をスタッシュしました", "Stashed selected file": "選択したファイルをスタッシュしました", "Stash selected file": "選択したファイルをスタッシュ",
			"Before": "変更前", "After": "変更後", "No file on this side": "この側にはファイルがありません", "Preview unavailable": "プレビューを表示できません",
			"This side is not a supported image": "この側のファイルは対応する画像形式ではありません", "Image has more than 40 million pixels": "画像が 4,000 万ピクセルを超えています",
			"This side could not be decoded": "この側の画像をデコードできません", "%s image: %s": "%sの画像: %s",
			"Image is larger than 10 MiB": "画像が 10 MiB を超えています", "Git LFS object is not available locally": "Git LFS オブジェクトがローカルにありません",
			"Local Git LFS object has the wrong size": "ローカル Git LFS オブジェクトのサイズが不正です", "Local Git LFS object failed its checksum": "ローカル Git LFS オブジェクトのチェックサムが一致しません",
		},
		"es": {
			"Base": "Base", "Current": "Actual", "Incoming": "Entrante", "Result": "Resultado",
			"Read the common ancestor from index stage 1": "Leer el ancestro común de la etapa 1 del índice",
			"Read the current branch from index stage 2":  "Leer la rama actual de la etapa 2 del índice",
			"Read the incoming branch from index stage 3": "Leer la rama entrante de la etapa 3 del índice",
			"Edit the resolution in the working tree":     "Editar la resolución en el árbol de trabajo",
			"Immutable merge stage":                       "Versión de fusión de solo lectura", "No version at this stage": "No hay versión en esta etapa",
			"This side deleted the file, or never added it.": "En este lado se eliminó el archivo o nunca se añadió.",
			"Moved to line %d": "Movido a la línea %d", "Moved from line %d": "Movido desde la línea %d", "Selected line": "Línea seleccionada",
			"Stash selected lines": "Guardar líneas seleccionadas en un stash", "Save only the selected lines in a stash": "Guardar solo las líneas seleccionadas en un stash",
			"Save only the selected lines to restore them later.":                                                "Guardar solo las líneas seleccionadas para restaurarlas después.",
			"Save only the selected file to restore it later.":                                                   "Guardar solo el archivo seleccionado para restaurarlo después.",
			"Only the selected lines are saved and removed. The rest of this file and the index stay unchanged.": "Solo las líneas seleccionadas se guardan en el stash y se eliminan. El resto del archivo y el índice no cambian.",
			"Only the selected file is saved and removed. Other changed files stay exactly as they are.":         "Solo se guardan en un stash y se retiran del árbol de trabajo los cambios del archivo seleccionado. Los demás archivos no se modifican.",
			"Stashed selected lines": "Líneas seleccionadas guardadas en un stash", "Stashed selected file": "Archivo seleccionado guardado en un stash", "Stash selected file": "Guardar archivo seleccionado en un stash",
			"Before": "Antes", "After": "Después", "No file on this side": "No hay archivo en este lado", "Preview unavailable": "Vista previa no disponible",
			"This side is not a supported image": "La imagen de este lado no es compatible", "Image has more than 40 million pixels": "La imagen supera los 40 millones de píxeles",
			"This side could not be decoded": "No se pudo decodificar la imagen de este lado", "%s image: %s": "Imagen %s: %s",
			"Image is larger than 10 MiB": "La imagen supera los 10 MiB", "Git LFS object is not available locally": "El objeto de Git LFS no está disponible localmente",
			"Local Git LFS object has the wrong size": "El objeto local de Git LFS tiene un tamaño incorrecto", "Local Git LFS object failed its checksum": "La suma de verificación del objeto local de Git LFS no coincide",
		},
		"fr": {
			"Base": "Base", "Current": "Actuel", "Incoming": "Entrant", "Result": "Résultat",
			"Read the common ancestor from index stage 1": "Lire l’ancêtre commun depuis l’étape 1 de l’index",
			"Read the current branch from index stage 2":  "Lire la branche actuelle depuis l’étape 2 de l’index",
			"Read the incoming branch from index stage 3": "Lire la branche entrante depuis l’étape 3 de l’index",
			"Edit the resolution in the working tree":     "Modifier la résolution dans l’arbre de travail",
			"Immutable merge stage":                       "Version de fusion en lecture seule", "No version at this stage": "Aucune version à cette étape",
			"This side deleted the file, or never added it.": "Le fichier a été supprimé de ce côté ou n’y a jamais été ajouté.",
			"Moved to line %d": "Déplacé vers la ligne %d", "Moved from line %d": "Déplacé depuis la ligne %d", "Selected line": "Ligne sélectionnée",
			"Stash selected lines": "Placer les lignes sélectionnées dans un stash", "Save only the selected lines in a stash": "Enregistrer uniquement les lignes sélectionnées dans un stash",
			"Save only the selected lines to restore them later.":                                                "Enregistrer uniquement les lignes sélectionnées pour les restaurer plus tard.",
			"Save only the selected file to restore it later.":                                                   "Enregistrer uniquement le fichier sélectionné pour le restaurer plus tard.",
			"Only the selected lines are saved and removed. The rest of this file and the index stay unchanged.": "Seules les lignes sélectionnées sont placées dans un stash et retirées. Le reste du fichier et l’index restent inchangés.",
			"Only the selected file is saved and removed. Other changed files stay exactly as they are.":         "Seules les modifications du fichier sélectionné sont placées dans un stash et retirées de l’arbre de travail. Les autres fichiers restent intacts.",
			"Stashed selected lines": "Lignes sélectionnées placées dans un stash", "Stashed selected file": "Fichier sélectionné placé dans un stash", "Stash selected file": "Placer le fichier sélectionné dans un stash",
			"Before": "Avant", "After": "Après", "No file on this side": "Aucun fichier de ce côté", "Preview unavailable": "Aperçu indisponible",
			"This side is not a supported image": "L’image de ce côté n’est pas prise en charge", "Image has more than 40 million pixels": "L’image dépasse 40 millions de pixels",
			"This side could not be decoded": "Impossible de décoder l’image de ce côté", "%s image: %s": "Image %s : %s",
			"Image is larger than 10 MiB": "L’image dépasse 10 Mio", "Git LFS object is not available locally": "L’objet Git LFS n’est pas disponible localement",
			"Local Git LFS object has the wrong size": "L’objet Git LFS local a une taille incorrecte", "Local Git LFS object failed its checksum": "La somme de contrôle de l’objet Git LFS local est incorrecte",
		},
	}
}

func addWorkflowsWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range advancedWorkflowTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addWorkflowsWords) }
