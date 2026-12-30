package i18n

// Repositories under More on Home.
func addRecentMoreWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"Move to More":                           "移到“更多”",
			"Move back to the list":                  "移回列表",
			"Keep repositories out of sight on Home": "把不想展示的仓库收起来",
			"Move the ones you would rather not show to More, a folded row at the end of the recent list, from the menu of each or several at once.": "把不想让人看到的仓库移到“更多”：它是最近列表末尾收起的一行。可以从每个仓库的菜单移动，也可以多选后一起移动。",
		},
		"zh-Hant": {
			"Move to More":                           "移到「更多」",
			"Move back to the list":                  "移回清單",
			"Keep repositories out of sight on Home": "把不想展示的儲存庫收起來",
			"Move the ones you would rather not show to More, a folded row at the end of the recent list, from the menu of each or several at once.": "把不想讓人看到的儲存庫移到「更多」：它是最近清單末尾收合的一列。可以從每個儲存庫的選單移動，也可以多選後一起移動。",
		},
		"ja": {
			"Move to More":                           "「その他」に移動",
			"Move back to the list":                  "リストに戻す",
			"Keep repositories out of sight on Home": "見せたくないリポジトリをしまう",
			"Move the ones you would rather not show to More, a folded row at the end of the recent list, from the menu of each or several at once.": "見せたくないリポジトリを、最近のリストの末尾に折りたたまれた「その他」に移せます。各行のメニューから、または複数まとめて移動できます。",
		},
		"ko": {
			"Move to More":                           "‘더 보기’로 이동",
			"Move back to the list":                  "목록으로 되돌리기",
			"Keep repositories out of sight on Home": "보이고 싶지 않은 저장소 접어 두기",
			"Move the ones you would rather not show to More, a folded row at the end of the recent list, from the menu of each or several at once.": "보이고 싶지 않은 저장소를 최근 목록 끝에 접혀 있는 ‘더 보기’로 옮기세요. 각 항목의 메뉴에서 옮기거나 여러 개를 한꺼번에 옮길 수 있습니다.",
		},
		"es": {
			"Move to More":                           "Mover a Más",
			"Move back to the list":                  "Devolver a la lista",
			"Keep repositories out of sight on Home": "Repositorios fuera de la vista en Inicio",
			"Move the ones you would rather not show to More, a folded row at the end of the recent list, from the menu of each or several at once.": "Mueve los que prefieras no mostrar a Más, una fila plegada al final de la lista de recientes, desde el menú de cada uno o varios a la vez.",
		},
		"fr": {
			"Move to More":                           "Déplacer vers Plus",
			"Move back to the list":                  "Remettre dans la liste",
			"Keep repositories out of sight on Home": "Des dépôts à l’abri des regards sur l’accueil",
			"Move the ones you would rather not show to More, a folded row at the end of the recent list, from the menu of each or several at once.": "Déplacez ceux que vous préférez ne pas montrer vers Plus, une ligne repliée à la fin de la liste des récents, depuis le menu de chacun ou à plusieurs.",
		},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addRecentMoreWords) }
