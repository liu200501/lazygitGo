package i18n

// The recent repositories list on Home: its views, its order and its groups.
var homeRecentTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French, Korean string
}{
	{"This week", "本周", "本週", "今週", "Esta semana", "Cette semaine", "이번 주"},
	{"List options", "列表选项", "清單選項", "リストのオプション", "Opciones de la lista", "Options de la liste", "목록 옵션"},
	{"Change the view, the order, or select multiple folders", "更改视图、排序，或选择多个文件夹", "變更檢視、排序，或選擇多個資料夾", "表示や並び順の変更、複数フォルダーの選択", "Cambiar la vista o el orden, o seleccionar varias carpetas", "Changer la vue ou l’ordre, ou sélectionner plusieurs dossiers", "보기나 순서를 바꾸거나 여러 폴더 선택"},
	{"Comfortable view", "舒适视图", "舒適檢視", "ゆったり表示", "Vista amplia", "Vue confortable", "넓게 보기"},
	{"Compact view", "紧凑视图", "緊湊檢視", "コンパクト表示", "Vista compacta", "Vue compacte", "좁게 보기"},
	{"Sort by last opened", "按上次打开时间排序", "依上次開啟時間排序", "最終アクセス順に並べ替え", "Ordenar por última apertura", "Trier par dernière ouverture", "마지막으로 연 시간순 정렬"},
	{"Sort by name", "按名称排序", "依名稱排序", "名前順に並べ替え", "Ordenar por nombre", "Trier par nom", "이름순 정렬"},
	{"Reverse order", "反向排序", "反向排序", "逆順にする", "Invertir el orden", "Inverser l’ordre", "역순으로 정렬"},
}

func init() {
	register(func(all catalogSet) {
		for _, entry := range homeRecentTranslations {
			for lang, text := range map[string]string{
				"zh-Hans": entry.ZhHans, "zh-Hant": entry.ZhHant, "ja": entry.Japanese,
				"es": entry.Spanish, "fr": entry.French, "ko": entry.Korean,
			} {
				// Words the catalogs already translate keep their earlier wording.
				if _, exists := all[lang][entry.English]; !exists {
					all[lang][entry.English] = text
				}
			}
		}
	})
}
