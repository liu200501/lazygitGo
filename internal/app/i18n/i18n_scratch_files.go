package i18n

// Temporary files of the Editor and its language mode picker.
func scratchFileTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Save As":              "另存为",
			"New untitled file":    "新建无标题文件",
			"Empty tab bar":        "空白标签栏",
			"Empty editor":         "空白编辑器",
			"Select Language Mode": "选择语言模式",
			"Search languages":     "搜索语言",
			"Auto Detect":          "自动检测",
			"Plain Text":           "纯文本",
			"Drop a file to open it, or a folder for a new tab": "拖放文件即可打开，拖放文件夹则在新标签页中打开",
		},
		"zh-Hant": {
			"Save As":              "另存新檔",
			"New untitled file":    "新增未命名檔案",
			"Empty tab bar":        "空白分頁列",
			"Empty editor":         "空白編輯器",
			"Select Language Mode": "選擇語言模式",
			"Search languages":     "搜尋語言",
			"Auto Detect":          "自動偵測",
			"Plain Text":           "純文字",
			"Drop a file to open it, or a folder for a new tab": "拖放檔案即可開啟，拖放資料夾則在新分頁中開啟",
		},
		"ja": {
			"Save As":              "名前を付けて保存",
			"New untitled file":    "無題のファイルを新規作成",
			"Empty tab bar":        "タブバーの空き領域",
			"Empty editor":         "空のエディター",
			"Select Language Mode": "言語モードの選択",
			"Search languages":     "言語を検索",
			"Auto Detect":          "自動検出",
			"Plain Text":           "プレーンテキスト",
			"Drop a file to open it, or a folder for a new tab": "ファイルをドロップすると開き、フォルダーは新しいタブで開きます",
		},
		"es": {
			"Save As":              "Guardar como",
			"New untitled file":    "Nuevo archivo sin título",
			"Empty tab bar":        "Barra de pestañas vacía",
			"Empty editor":         "Editor vacío",
			"Select Language Mode": "Seleccionar modo de lenguaje",
			"Search languages":     "Buscar lenguajes",
			"Auto Detect":          "Detección automática",
			"Plain Text":           "Texto sin formato",
			"Drop a file to open it, or a folder for a new tab": "Suelta un archivo para abrirlo, o una carpeta para una pestaña nueva",
		},
		"fr": {
			"Save As":              "Enregistrer sous",
			"New untitled file":    "Nouveau fichier sans titre",
			"Empty tab bar":        "Zone libre des onglets",
			"Empty editor":         "Éditeur vide",
			"Select Language Mode": "Sélectionner le mode de langage",
			"Search languages":     "Rechercher un langage",
			"Auto Detect":          "Détection automatique",
			"Plain Text":           "Texte brut",
			"Drop a file to open it, or a folder for a new tab": "Déposez un fichier pour l’ouvrir, ou un dossier pour un nouvel onglet",
		},
		"ko": {
			"Save As":              "다른 이름으로 저장",
			"New untitled file":    "제목 없는 새 파일",
			"Empty tab bar":        "빈 탭 표시줄",
			"Empty editor":         "빈 편집기",
			"Select Language Mode": "언어 모드 선택",
			"Search languages":     "언어 검색",
			"Auto Detect":          "자동 감지",
			"Plain Text":           "일반 텍스트",
			"Drop a file to open it, or a folder for a new tab": "파일을 놓으면 열리고, 폴더는 새 탭에서 열립니다",
		},
	}
}

func addScratchFilesWords(all catalogSet) {
	for language, table := range map[string]map[string]string{
		"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"], "ko": all["ko"],
	} {
		for key, value := range scratchFileTranslations()[language] {
			if _, ok := table[key]; !ok {
				table[key] = value
			}
		}
	}
}

func init() { register(addScratchFilesWords) }
