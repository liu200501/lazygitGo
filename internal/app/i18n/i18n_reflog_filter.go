package i18n

// The reflog filter dialog: operations, fields and the notes around them.
var reflogFilterTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Filter reflog", "筛选 reflog", "篩選 reflog", "reflog を絞り込む", "Filtrar reflog", "Filtrer le reflog"},
	{"Narrow the reference movements by operation, text, author, hash and time.", "按操作、文本、作者、哈希和时间筛选引用日志。", "依操作、文字、作者、雜湊與時間篩選參照日誌。", "操作・テキスト・作者・ハッシュ・時間で参照の移動履歴を絞り込みます。", "Acota los movimientos de referencias por operación, texto, autor, hash y fecha.", "Restreignez les mouvements de références par opération, texte, auteur, hash et date."},
	{"Filter reflog by operation, text, author, hash and time", "按操作、文本、作者、哈希和时间筛选 reflog", "依操作、文字、作者、雜湊與時間篩選 reflog", "操作・テキスト・作者・ハッシュ・時間で reflog を絞り込む", "Filtrar el reflog por operación, texto, autor, hash y fecha", "Filtrer le reflog par opération, texte, auteur, hash et date"},
	{"Clear every filter and show all entries", "清除所有筛选并显示全部条目", "清除所有篩選並顯示所有項目", "すべてのフィルターを解除して全エントリを表示", "Borrar todos los filtros y mostrar todas las entradas", "Effacer tous les filtres et afficher toutes les entrées"},
	{"Operation", "操作", "操作", "操作", "Operación", "Opération"},
	{"Any operation", "任意操作", "任何操作", "すべての操作", "Cualquier operación", "Toute opération"},
	{"Commit", "提交", "提交", "コミット", "Commit", "Commit"},
	{"Amend", "修订", "修訂", "修正", "Enmendar", "Amender"},
	{"Merge", "合并", "合併", "マージ", "Fusión", "Fusion"},
	{"Checkout", "检出", "簽出", "チェックアウト", "Cambio de rama", "Checkout"},
	{"Reset", "重置", "重設", "リセット", "Reset", "Reset"},
	{"Rebase", "变基", "重定基底", "リベース", "Rebase", "Rebase"},
	{"Pull", "拉取", "拉取", "プル", "Pull", "Pull"},
	{"Cherry-pick", "拣选提交", "揀選提交", "チェリーピック", "Cherry-pick", "Cherry-pick"},
	{"Revert", "还原", "還原", "リバート", "Revertir", "Revert"},
	{"Branch", "分支", "分支", "ブランチ", "Rama", "Branche"},
	{"Clone", "克隆", "複製", "クローン", "Clonar", "Clone"},
	{"Other", "其他", "其他", "その他", "Otros", "Autres"},
	{"Message or branch", "消息或分支", "訊息或分支", "メッセージまたはブランチ", "Mensaje o rama", "Message ou branche"},
	{"Words in the entry, such as a branch name", "条目中的文字，例如分支名", "項目中的文字，例如分支名稱", "エントリ内の語句（ブランチ名など）", "Palabras de la entrada, como el nombre de una rama", "Mots de l’entrée, comme un nom de branche"},
	{"Commit hash", "提交哈希", "提交雜湊", "コミットハッシュ", "Hash del commit", "Hash du commit"},
	{"Any part of a hash", "哈希的任意部分", "雜湊的任意部分", "ハッシュの一部", "Cualquier parte de un hash", "Toute partie d’un hash"},
	{"Time range", "时间范围", "時間範圍", "期間", "Rango de tiempo", "Plage de temps"},
	{"Today", "今天", "今天", "今日", "Hoy", "Aujourd’hui"},
	{"7 days", "7 天", "7 天", "7 日間", "7 días", "7 jours"},
	{"30 days", "30 天", "30 天", "30 日間", "30 días", "30 jours"},
	{"From", "从", "從", "開始", "Desde", "Du"},
	{"To", "到", "到", "終了", "Hasta", "Au"},
	{"Apply filter", "应用筛选", "套用篩選", "フィルターを適用", "Aplicar filtro", "Appliquer le filtre"},
	{"Show only the entries that match", "只显示匹配的条目", "只顯示符合的項目", "一致するエントリのみ表示", "Mostrar solo las entradas que coinciden", "N’afficher que les entrées correspondantes"},
	{"%d of %d loaded entries match", "已加载的 %[2]d 条中有 %[1]d 条匹配", "已載入的 %[2]d 筆中有 %[1]d 筆符合", "読み込み済み %[2]d 件中 %[1]d 件が一致", "%[1]d de %[2]d entradas cargadas coinciden", "%[1]d entrées chargées sur %[2]d correspondent"},
}

func addReflogFilterWords(all catalogSet) {
	for _, entry := range reflogFilterTranslations {
		for lang, text := range map[string]string{
			"zh-Hans": entry.ZhHans, "zh-Hant": entry.ZhHant, "ja": entry.Japanese,
			"es": entry.Spanish, "fr": entry.French,
		} {
			// Words the catalogs already translate keep their earlier wording.
			if _, exists := all[lang][entry.English]; !exists {
				all[lang][entry.English] = text
			}
		}
	}
}

func init() { register(addReflogFilterWords) }
