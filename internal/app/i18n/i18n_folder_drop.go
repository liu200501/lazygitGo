package i18n

// Folder drag-and-drop overlay prompt shown when dragging a folder over the window.
var folderDropTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Drop folder to open in a new tab": "松开以在新标签页中打开文件夹",
	},
	"zh-Hant": {
		"Drop folder to open in a new tab": "放開以在新分頁中開啟資料夾",
	},
	"ja": {
		"Drop folder to open in a new tab": "ドロップして新しいタブでフォルダーを開く",
	},
	"es": {
		"Drop folder to open in a new tab": "Suelta la carpeta para abrirla en una nueva pestaña",
	},
	"fr": {
		"Drop folder to open in a new tab": "Déposez le dossier pour l’ouvrir dans un nouvel onglet",
	},
}

func init() {
	for language, additions := range folderDropTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
