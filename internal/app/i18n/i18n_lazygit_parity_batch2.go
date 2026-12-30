package i18n

// Strings of the batch commit actions: revert, copy and tag.
func lazygitParityBatch2Translations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"commit hashes": "提交哈希", "commit list": "提交列表", "Revert selected commits": "还原所选提交", "Copy selected commit hashes": "复制所选提交的哈希", "Copy selected commits as a list": "将所选提交复制为列表",
			"Tag selected commits…": "为所选提交打标签…", "Revert Selected Commits": "还原所选提交", "Revert %d selected commits?": "回退所选的 %d 个提交？",
			"A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation.": "从最新的提交开始，依次为每个提交创建一个新提交来撤销其更改。如果发生冲突，请解决后继续，或中止操作。",
			"Reverted %d commits": "已回退 %d 个提交", "Tagged %d commits": "已为 %d 个提交打标签", "Tag Selected Commits": "为所选提交打标签", "Tag prefix": "标签前缀", "Create tags": "创建标签",
			"Each selected commit gets a lightweight tag named like the prefix followed by its short hash.": "每个所选提交都会得到一个轻量标签，名称为前缀加上它的短哈希。",
			"A tag name cannot contain spaces or ~ ^ : ? * [ \\":                                            "标签名不能包含空格或 ~ ^ : ? * [ \\"},
		"zh-Hant": {"commit hashes": "提交雜湊", "commit list": "提交清單", "Revert selected commits": "以反向提交撤銷所選提交", "Copy selected commit hashes": "複製所選提交的雜湊", "Copy selected commits as a list": "將所選提交複製為清單",
			"Tag selected commits…": "為所選提交建立標籤…", "Revert Selected Commits": "以反向提交撤銷所選提交", "Revert %d selected commits?": "建立反向提交以撤銷所選 %d 個提交的變更？",
			"A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation.": "從最新的提交開始，依序為每個提交建立一個反向提交。若發生衝突，請解決後繼續，或中止操作。",
			"Reverted %d commits": "已建立反向提交以撤銷 %d 個提交的變更", "Tagged %d commits": "已為 %d 個提交建立標籤", "Tag Selected Commits": "為所選提交建立標籤", "Tag prefix": "標籤前綴", "Create tags": "建立標籤",
			"Each selected commit gets a lightweight tag named like the prefix followed by its short hash.": "每個所選提交都會得到一個輕量標籤，名稱為前綴加上它的短雜湊。",
			"A tag name cannot contain spaces or ~ ^ : ? * [ \\":                                            "標籤名稱不能包含空格或 ~ ^ : ? * [ \\"},
		"ja": {"commit hashes": "コミットのハッシュ", "commit list": "コミット一覧", "Revert selected commits": "選択したコミットを打ち消す", "Copy selected commit hashes": "選択したコミットのハッシュをコピー", "Copy selected commits as a list": "選択したコミットを一覧としてコピー",
			"Tag selected commits…": "選択したコミットにタグを付ける…", "Revert Selected Commits": "選択したコミットを打ち消す", "Revert %d selected commits?": "選択した %d 件のコミットを打ち消しますか？",
			"A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation.": "それぞれを打ち消す新しいコミットが新しい順に作られます。競合したら解決して続行するか、操作を中止してください。",
			"Reverted %d commits": "%d 件のコミットを打ち消しました", "Tagged %d commits": "%d 件のコミットにタグを付けました", "Tag Selected Commits": "選択したコミットにタグを付ける", "Tag prefix": "タグの接頭辞", "Create tags": "タグを作成",
			"Each selected commit gets a lightweight tag named like the prefix followed by its short hash.": "選択した各コミットに、接頭辞と短いハッシュを合わせた名前の軽量タグが付きます。",
			"A tag name cannot contain spaces or ~ ^ : ? * [ \\":                                            "タグ名に空白や ~ ^ : ? * [ \\ は使えません"},
		"es": {"commit hashes": "hashes de commits", "commit list": "lista de commits", "Revert selected commits": "Revertir los commits seleccionados", "Copy selected commit hashes": "Copiar los hashes de los commits seleccionados", "Copy selected commits as a list": "Copiar los commits seleccionados como lista",
			"Tag selected commits…": "Etiquetar los commits seleccionados…", "Revert Selected Commits": "Revertir los commits seleccionados", "Revert %d selected commits?": "¿Revertir los %d commits seleccionados?",
			"A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation.": "Un commit nuevo deshace cada uno, del más reciente al más antiguo. Si hay un conflicto, resuélvelo y continúa, o aborta la operación.",
			"Reverted %d commits": "%d commits revertidos", "Tagged %d commits": "%d commits etiquetados", "Tag Selected Commits": "Etiquetar los commits seleccionados", "Tag prefix": "Prefijo de la etiqueta", "Create tags": "Crear etiquetas",
			"Each selected commit gets a lightweight tag named like the prefix followed by its short hash.": "Cada commit seleccionado recibe una etiqueta ligera con el prefijo seguido de su hash corto.",
			"A tag name cannot contain spaces or ~ ^ : ? * [ \\":                                            "El nombre de una etiqueta no puede contener espacios ni ~ ^ : ? * [ \\"},
		"fr": {"commit hashes": "hachages de commits", "commit list": "liste de commits", "Revert selected commits": "Créer un revert des commits sélectionnés", "Copy selected commit hashes": "Copier les hashes des commits sélectionnés", "Copy selected commits as a list": "Copier les commits sélectionnés sous forme de liste",
			"Tag selected commits…": "Étiqueter les commits sélectionnés…", "Revert Selected Commits": "Créer un revert des commits sélectionnés", "Revert %d selected commits?": "Créer un revert des %d commits sélectionnés ?",
			"A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation.": "Un nouveau commit annule chacun d’eux, du plus récent au plus ancien. En cas de conflit, résolvez-le et continuez, ou abandonnez l’opération.",
			"Reverted %d commits": "%d commits annulés", "Tagged %d commits": "%d commits étiquetés", "Tag Selected Commits": "Étiqueter les commits sélectionnés", "Tag prefix": "Préfixe du tag", "Create tags": "Créer des tags",
			"Each selected commit gets a lightweight tag named like the prefix followed by its short hash.": "Chaque commit sélectionné reçoit un tag léger dont le nom se compose du préfixe suivi du hash court du commit.",
			"A tag name cannot contain spaces or ~ ^ : ? * [ \\":                                            "Un nom de tag ne peut pas contenir d’espaces ni les caractères ~ ^ : ? * [ \\"},
	}
}

func addLazygitParityBatch2Words(all catalogSet) {
	for language, additions := range lazygitParityBatch2Translations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityBatch2Words) }
