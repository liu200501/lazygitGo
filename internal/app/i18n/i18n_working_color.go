package i18n

// The color of running work, in the appearance settings.
func workingColorTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Working color": "进行中颜色",
			"The progress line, spinner and text of running work": "运行中任务的进度线、旋转图标和文字",
			"Follow the accent color":                             "跟随强调色",
			"Custom working color":                                "自定义进行中颜色",
			"Choose a custom working color":                       "选择自定义进行中颜色",
		},
		"zh-Hant": {
			"Working color": "進行中顏色",
			"The progress line, spinner and text of running work": "執行中工作的進度線、旋轉圖示和文字",
			"Follow the accent color":                             "跟隨強調色",
			"Custom working color":                                "自訂進行中顏色",
			"Choose a custom working color":                       "選擇自訂進行中顏色",
		},
		"ja": {
			"Working color": "処理中の色",
			"The progress line, spinner and text of running work": "実行中の処理の進行ライン、スピナー、文字",
			"Follow the accent color":                             "アクセントカラーに合わせる",
			"Custom working color":                                "カスタムの処理中の色",
			"Choose a custom working color":                       "カスタムの処理中の色を選択",
		},
		"ko": {
			"Working color": "작업 중 색상",
			"The progress line, spinner and text of running work": "실행 중인 작업의 진행 선, 스피너, 텍스트",
			"Follow the accent color":                             "강조 색상 따르기",
			"Custom working color":                                "사용자 지정 작업 중 색상",
			"Choose a custom working color":                       "사용자 지정 작업 중 색상 선택",
		},
		"es": {
			"Working color": "Color de actividad",
			"The progress line, spinner and text of running work": "La línea de progreso, el indicador y el texto del trabajo en curso",
			"Follow the accent color":                             "Seguir el color de énfasis",
			"Custom working color":                                "Color de actividad personalizado",
			"Choose a custom working color":                       "Elegir un color de actividad personalizado",
		},
		"fr": {
			"Working color": "Couleur d’activité",
			"The progress line, spinner and text of running work": "La ligne de progression, l’indicateur et le texte du travail en cours",
			"Follow the accent color":                             "Suivre la couleur d’accentuation",
			"Custom working color":                                "Couleur d’activité personnalisée",
			"Choose a custom working color":                       "Choisir une couleur d’activité personnalisée",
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
