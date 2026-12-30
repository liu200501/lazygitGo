package i18n

// Completions, spelling and export of the Markdown editor.
func addMarkdownWritingWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"The Markdown renderer does much more": "Markdown 渲染器功能更多了",
			"READMEs look as they do on GitHub, with badges, GIFs and videos. Sort tables by a column, write formulas, and export a document with its local pictures as one HTML file.": "README 显示得和 GitHub 一样，徽章、GIF 和视频都有。表格可以按列排序，支持公式，还能把文档连同本地图片导出为一个 HTML 文件。",

			"Write Markdown with more help": "写 Markdown 更省力",
			"Type [[ to link a file and @ to name a person or a day. Turn on spell checking in its settings to have misspelled words marked.": "输入 [[ 链接文件，输入 @ 提到人名或日期。在编辑器设置中打开拼写检查，即可标出拼错的单词。",

			"Mentions":                      "提及",
			"Markdown files":                "Markdown 文件",
			"Tomorrow":                      "明天",
			"No Markdown file is called %s": "没有名为 %s 的 Markdown 文件",
			"Export as HTML":                "导出为 HTML",
			"Download as Markdown":          "下载为 Markdown",
			"Download as HTML":              "下载为 HTML",
			"Exported as HTML":              "已导出为 HTML",
			"Could not export the document": "无法导出文档",
			"Check spelling in Markdown":    "检查 Markdown 拼写",
			"Load web videos in Markdown":   "加载 Markdown 里的网络视频",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown 文件里的网络视频和音频（例如 GitHub 上的）滚动到时自动加载。关闭后，点击才加载。",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "在 Markdown 编辑器中，用系统词典标出拼错的单词（需要系统带有词典）。",
		},
		"zh-Hant": {
			"The Markdown renderer does much more": "Markdown 渲染器功能更多了",
			"READMEs look as they do on GitHub, with badges, GIFs and videos. Sort tables by a column, write formulas, and export a document with its local pictures as one HTML file.": "README 顯示得和 GitHub 一樣，徽章、GIF 和影片都有。表格可以按欄排序，支援公式，還能把文件連同本機圖片匯出為一個 HTML 檔案。",

			"Write Markdown with more help": "寫 Markdown 更省力",
			"Type [[ to link a file and @ to name a person or a day. Turn on spell checking in its settings to have misspelled words marked.": "輸入 [[ 連結檔案，輸入 @ 提及人名或日期。在編輯器設定中開啟拼字檢查，即可標出拼錯的單字。",

			"Mentions":                      "提及",
			"Markdown files":                "Markdown 檔案",
			"Tomorrow":                      "明天",
			"No Markdown file is called %s": "沒有名為 %s 的 Markdown 檔案",
			"Export as HTML":                "匯出為 HTML",
			"Download as Markdown":          "下載為 Markdown",
			"Download as HTML":              "下載為 HTML",
			"Exported as HTML":              "已匯出為 HTML",
			"Could not export the document": "無法匯出文件",
			"Check spelling in Markdown":    "檢查 Markdown 拼字",
			"Load web videos in Markdown":   "載入 Markdown 裡的網路影片",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown 檔案裡的網路影片和音訊（例如 GitHub 上的）捲動到時自動載入。關閉後，按下才載入。",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "在 Markdown 編輯器中，用系統字典標出拼錯的單字（需要系統附有字典）。",
		},
		"ja": {
			"The Markdown renderer does much more": "Markdown レンダラーがさらに多機能に",
			"READMEs look as they do on GitHub, with badges, GIFs and videos. Sort tables by a column, write formulas, and export a document with its local pictures as one HTML file.": "README は GitHub と同じ見た目で、バッジ、GIF、動画も表示されます。表は列で並べ替えられ、数式も書けます。文書はローカルの画像ごと 1 つの HTML ファイルに書き出せます。",

			"Write Markdown with more help": "Markdown がもっと書きやすく",
			"Type [[ to link a file and @ to name a person or a day. Turn on spell checking in its settings to have misspelled words marked.": "[[ でファイルへのリンク、@ で人名や日付を入力できます。エディターの設定でスペルチェックをオンにすると、つづりの誤りに印が付きます。",

			"Mentions":                      "メンション",
			"Markdown files":                "Markdown ファイル",
			"Tomorrow":                      "明日",
			"No Markdown file is called %s": "%s という Markdown ファイルはありません",
			"Export as HTML":                "HTML として書き出す",
			"Download as Markdown":          "Markdown としてダウンロード",
			"Download as HTML":              "HTML としてダウンロード",
			"Exported as HTML":              "HTML として書き出しました",
			"Could not export the document": "ドキュメントを書き出せませんでした",
			"Check spelling in Markdown":    "Markdown のスペルチェック",
			"Load web videos in Markdown":   "Markdown の Web 動画を読み込む",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown ファイルにある Web 上の動画と音声（GitHub のものなど）を、表示されたときに読み込みます。オフにすると、押したときに読み込みます。",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Markdown エディターで、システムの辞書を使ってつづりの誤りに印を付けます（システムに辞書がある場合）。",
		},
		"ko": {
			"The Markdown renderer does much more": "훨씬 강력해진 Markdown 렌더러",
			"READMEs look as they do on GitHub, with badges, GIFs and videos. Sort tables by a column, write formulas, and export a document with its local pictures as one HTML file.": "README가 배지, GIF, 동영상까지 GitHub처럼 보입니다. 표를 열 기준으로 정렬하고, 수식을 쓰고, 문서를 로컬 그림과 함께 HTML 파일 하나로 내보내세요.",

			"Write Markdown with more help": "더 편해진 Markdown 작성",
			"Type [[ to link a file and @ to name a person or a day. Turn on spell checking in its settings to have misspelled words marked.": "[[로 파일을 링크하고 @로 사람이나 날짜를 넣으세요. 편집기 설정에서 맞춤법 검사를 켜면 철자가 틀린 단어가 표시됩니다.",

			"Mentions":                      "멘션",
			"Markdown files":                "Markdown 파일",
			"Tomorrow":                      "내일",
			"No Markdown file is called %s": "이름이 %s인 Markdown 파일이 없습니다",
			"Export as HTML":                "HTML로 내보내기",
			"Download as Markdown":          "Markdown으로 다운로드",
			"Download as HTML":              "HTML로 다운로드",
			"Exported as HTML":              "HTML로 내보냈습니다",
			"Could not export the document": "문서를 내보낼 수 없습니다",
			"Check spelling in Markdown":    "Markdown 맞춤법 검사",
			"Load web videos in Markdown":   "Markdown의 웹 동영상 불러오기",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Markdown 파일에 있는 웹 동영상과 소리(GitHub의 것 등)를 화면에 보일 때 불러옵니다. 끄면 누를 때 불러옵니다.",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Markdown 편집기에서 시스템 사전으로 철자가 틀린 단어를 표시합니다(시스템에 사전이 있는 경우).",
		},
		"es": {
			"The Markdown renderer does much more": "El renderizador de Markdown hace mucho más",
			"READMEs look as they do on GitHub, with badges, GIFs and videos. Sort tables by a column, write formulas, and export a document with its local pictures as one HTML file.": "Los README se ven como en GitHub, con insignias, GIF y vídeos. Ordena tablas por columna, escribe fórmulas y exporta un documento con sus imágenes locales en un solo archivo HTML.",

			"Write Markdown with more help": "Escribe Markdown con más ayuda",
			"Type [[ to link a file and @ to name a person or a day. Turn on spell checking in its settings to have misspelled words marked.": "Escribe [[ para enlazar un archivo y @ para nombrar a una persona o un día. Activa la revisión ortográfica en los ajustes del editor para marcar las palabras mal escritas.",

			"Mentions":                      "Menciones",
			"Markdown files":                "Archivos Markdown",
			"Tomorrow":                      "Mañana",
			"No Markdown file is called %s": "Ningún archivo Markdown se llama %s",
			"Export as HTML":                "Exportar como HTML",
			"Download as Markdown":          "Descargar como Markdown",
			"Download as HTML":              "Descargar como HTML",
			"Exported as HTML":              "Exportado como HTML",
			"Could not export the document": "No se pudo exportar el documento",
			"Check spelling in Markdown":    "Revisar la ortografía en Markdown",
			"Load web videos in Markdown":   "Cargar los vídeos web en Markdown",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Carga los vídeos y sonidos que un archivo Markdown tiene en la web, como los de GitHub, al aparecer en pantalla. Si está desactivado, cada uno se carga al pulsarlo.",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Marca las palabras mal escritas en el editor de Markdown con los diccionarios del sistema, si el sistema los tiene.",
		},
		"fr": {
			"The Markdown renderer does much more": "Le moteur de rendu Markdown en fait bien plus",
			"READMEs look as they do on GitHub, with badges, GIFs and videos. Sort tables by a column, write formulas, and export a document with its local pictures as one HTML file.": "Les README s’affichent comme sur GitHub, avec badges, GIF et vidéos. Triez les tableaux par colonne, écrivez des formules et exportez un document et ses images locales en un seul fichier HTML.",

			"Write Markdown with more help": "Écrivez en Markdown avec plus d’aide",
			"Type [[ to link a file and @ to name a person or a day. Turn on spell checking in its settings to have misspelled words marked.": "Tapez [[ pour lier un fichier et @ pour nommer une personne ou un jour. Activez la vérification orthographique dans les réglages de l’éditeur pour signaler les mots mal orthographiés.",

			"Mentions":                      "Mentions",
			"Markdown files":                "Fichiers Markdown",
			"Tomorrow":                      "Demain",
			"No Markdown file is called %s": "Aucun fichier Markdown ne s’appelle %s",
			"Export as HTML":                "Exporter en HTML",
			"Download as Markdown":          "Télécharger en Markdown",
			"Download as HTML":              "Télécharger en HTML",
			"Exported as HTML":              "Exporté en HTML",
			"Could not export the document": "Impossible d’exporter le document",
			"Check spelling in Markdown":    "Vérifier l’orthographe en Markdown",
			"Load web videos in Markdown":   "Charger les vidéos du web en Markdown",
			"Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.": "Charge les vidéos et les sons du web d’un fichier Markdown, comme ceux de GitHub, quand ils apparaissent à l’écran. Si désactivé, chacun se charge quand vous appuyez dessus.",
			"Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.":                                      "Signale les mots mal orthographiés dans l’éditeur Markdown avec les dictionnaires du système, s’il en a.",
		},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addMarkdownWritingWords) }
