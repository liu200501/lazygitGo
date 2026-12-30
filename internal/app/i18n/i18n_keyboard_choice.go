package i18n

func keyboardChoiceTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Show keyboard regions": "显示键盘导航区域",
			"Outline the regions the arrow keys move between, and where each arrow leads from the focused one": "标出方向键在其间移动的区域，以及从当前区域按各方向键会到哪里",
			"Move down out of the list":  "向下移出列表",
			"Move up out of the filter":  "向上移出筛选框",
			"Move to the previous tab":   "移到上一个标签页",
			"Move to the next tab":       "移到下一个标签页",
			"Move down into the page":    "向下进入页面",
			"Choose the previous option": "选择上一个选项",
			"Choose the next option":     "选择下一个选项",
		},
		"zh-Hant": {
			"Show keyboard regions": "顯示鍵盤導覽區域",
			"Outline the regions the arrow keys move between, and where each arrow leads from the focused one": "標出方向鍵在其間移動的區域，以及從目前區域按各方向鍵會到哪裡",
			"Move down out of the list":  "向下移出清單",
			"Move up out of the filter":  "向上移出篩選框",
			"Move to the previous tab":   "移到上一個分頁",
			"Move to the next tab":       "移到下一個分頁",
			"Move down into the page":    "向下進入頁面",
			"Choose the previous option": "選擇上一個選項",
			"Choose the next option":     "選擇下一個選項",
		},
		"ja": {
			"Show keyboard regions": "キーボードで移動できる領域を表示",
			"Outline the regions the arrow keys move between, and where each arrow leads from the focused one": "矢印キーで移動する領域と、フォーカスのある領域から各矢印キーで移る先を表示します",
			"Move down out of the list":  "リストの下へ移動",
			"Move up out of the filter":  "フィルターの上へ移動",
			"Move to the previous tab":   "前のタブへ移動",
			"Move to the next tab":       "次のタブへ移動",
			"Move down into the page":    "下のページへ移動",
			"Choose the previous option": "前の選択肢を選ぶ",
			"Choose the next option":     "次の選択肢を選ぶ",
		},
		"es": {
			"Show keyboard regions": "Mostrar las zonas de navegación con el teclado",
			"Outline the regions the arrow keys move between, and where each arrow leads from the focused one": "Resalta las regiones entre las que se mueven las flechas y adónde lleva cada flecha desde la región enfocada",
			"Move down out of the list":  "Bajar fuera de la lista",
			"Move up out of the filter":  "Subir fuera del filtro",
			"Move to the previous tab":   "Ir a la pestaña anterior",
			"Move to the next tab":       "Ir a la pestaña siguiente",
			"Move down into the page":    "Bajar a la página",
			"Choose the previous option": "Elegir la opción anterior",
			"Choose the next option":     "Elegir la opción siguiente",
		},
		"fr": {
			"Show keyboard regions": "Afficher les zones de navigation au clavier",
			"Outline the regions the arrow keys move between, and where each arrow leads from the focused one": "Entoure les régions entre lesquelles se déplacent les flèches, et où mène chaque flèche depuis la région active",
			"Move down out of the list":  "Descendre hors de la liste",
			"Move up out of the filter":  "Monter hors du filtre",
			"Move to the previous tab":   "Aller à l’onglet précédent",
			"Move to the next tab":       "Aller à l’onglet suivant",
			"Move down into the page":    "Descendre dans la page",
			"Choose the previous option": "Choisir l’option précédente",
			"Choose the next option":     "Choisir l’option suivante",
		},
	}
}

func addKeyboardChoiceWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range keyboardChoiceTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addKeyboardChoiceWords) }
