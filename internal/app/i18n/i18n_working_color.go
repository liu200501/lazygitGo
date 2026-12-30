package i18n

// The color of running work, in the appearance settings.
func workingColorTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Working color": "加载中颜色",
			"The progress line, spinner and text of running work": "加载时的进度线、转圈图标和文字",
			"Follow the accent color":                             "跟随强调色",
			"Custom working color":                                "自定义加载中颜色",
			"Choose a custom working color":                       "选择自定义加载中颜色",
			"Show for a few seconds what running work looks like": "看几秒加载时的样子",
			"Test the working color":                              "测试加载中颜色",
			"Working color preview":                               "加载中颜色预览",
		},
		"zh-Hant": {
			"Working color": "載入中顏色",
			"The progress line, spinner and text of running work": "載入時的進度線、轉圈圖示和文字",
			"Follow the accent color":                             "跟隨強調色",
			"Custom working color":                                "自訂載入中顏色",
			"Choose a custom working color":                       "選擇自訂載入中顏色",
			"Show for a few seconds what running work looks like": "看幾秒載入時的樣子",
			"Test the working color":                              "測試載入中顏色",
			"Working color preview":                               "載入中顏色預覽",
		},
		"ja": {
			"Working color": "処理中の色",
			"The progress line, spinner and text of running work": "実行中の処理の進行ライン、スピナー、文字",
			"Follow the accent color":                             "アクセントカラーに合わせる",
			"Custom working color":                                "カスタムの処理中の色",
			"Choose a custom working color":                       "カスタムの処理中の色を選択",
			"Show for a few seconds what running work looks like": "処理中の表示を数秒間表示します",
			"Test the working color":                              "処理中の色をテスト",
			"Working color preview":                               "処理中の色のプレビュー",
		},
		"ko": {
			"Working color": "작업 중 색상",
			"The progress line, spinner and text of running work": "실행 중인 작업의 진행 선, 스피너, 텍스트",
			"Follow the accent color":                             "강조 색상 따르기",
			"Custom working color":                                "사용자 지정 작업 중 색상",
			"Choose a custom working color":                       "사용자 지정 작업 중 색상 선택",
			"Show for a few seconds what running work looks like": "작업 중 모습을 몇 초 동안 보여 줍니다",
			"Test the working color":                              "작업 중 색상 테스트",
			"Working color preview":                               "작업 중 색상 미리보기",
		},
		"es": {
			"Working color": "Color de actividad",
			"The progress line, spinner and text of running work": "La línea de progreso, el indicador y el texto del trabajo en curso",
			"Follow the accent color":                             "Seguir el color de énfasis",
			"Custom working color":                                "Color de actividad personalizado",
			"Choose a custom working color":                       "Elegir un color de actividad personalizado",
			"Show for a few seconds what running work looks like": "Muestra durante unos segundos cómo se ve el trabajo en curso",
			"Test the working color":                              "Probar el color de actividad",
			"Working color preview":                               "Vista previa del color de actividad",
		},
		"fr": {
			"Working color": "Couleur d’activité",
			"The progress line, spinner and text of running work": "La ligne de progression, l’indicateur et le texte du travail en cours",
			"Follow the accent color":                             "Suivre la couleur d’accentuation",
			"Custom working color":                                "Couleur d’activité personnalisée",
			"Choose a custom working color":                       "Choisir une couleur d’activité personnalisée",
			"Show for a few seconds what running work looks like": "Montre pendant quelques secondes l’aspect du travail en cours",
			"Test the working color":                              "Tester la couleur d’activité",
			"Working color preview":                               "Aperçu de la couleur d’activité",
		},
	}
}

func addWorkingColorWords(all catalogSet) {
	for language, additions := range workingColorTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addWorkingColorWords) }
