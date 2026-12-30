package i18n

// Pull requests and issues a list leaves out, as they could not be read.
func addSkippedEntriesWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"Part of this issue could not be read.":                                               "此议题有部分内容无法读取。",
			"1 entry could not be read and is left out":                                           "有 1 条解析失败，没有显示",
			"%d entries could not be read and are left out":                                       "有 %d 条解析失败，没有显示",
			"The server sent them in a form this version does not know. The others are all here.": "服务器返回的格式这个版本还不认识。其余内容都已正常显示。",
		},
		"zh-Hant": {
			"Part of this issue could not be read.":                                               "此議題有部分內容無法讀取。",
			"1 entry could not be read and is left out":                                           "有 1 筆解析失敗，沒有顯示",
			"%d entries could not be read and are left out":                                       "有 %d 筆解析失敗，沒有顯示",
			"The server sent them in a form this version does not know. The others are all here.": "伺服器傳回的格式這個版本還不認得。其餘內容都已正常顯示。",
		},
		"ja": {
			"Part of this issue could not be read.":                                               "この Issue の一部を読み取れませんでした。",
			"1 entry could not be read and is left out":                                           "1 件を読み取れなかったため表示していません",
			"%d entries could not be read and are left out":                                       "%d 件を読み取れなかったため表示していません",
			"The server sent them in a form this version does not know. The others are all here.": "サーバーから届いた形式にこのバージョンが対応していません。ほかの項目はすべて表示されています。",
		},
		"ko": {
			"Part of this issue could not be read.":                                               "이 이슈의 일부를 읽을 수 없습니다.",
			"1 entry could not be read and is left out":                                           "1개를 읽지 못해 표시하지 않았습니다",
			"%d entries could not be read and are left out":                                       "%d개를 읽지 못해 표시하지 않았습니다",
			"The server sent them in a form this version does not know. The others are all here.": "서버가 보낸 형식을 이 버전에서 알지 못합니다. 나머지는 모두 표시됩니다.",
		},
		"es": {
			"Part of this issue could not be read.":                                               "No se pudo leer parte de esta incidencia.",
			"1 entry could not be read and is left out":                                           "1 entrada no se pudo leer y se ha omitido",
			"%d entries could not be read and are left out":                                       "%d entradas no se pudieron leer y se han omitido",
			"The server sent them in a form this version does not know. The others are all here.": "El servidor las envió en un formato que esta versión no conoce. Las demás están todas aquí.",
		},
		"fr": {
			"Part of this issue could not be read.":                                               "Une partie de ce ticket n’a pas pu être lue.",
			"1 entry could not be read and is left out":                                           "1 élément n’a pas pu être lu et a été omis",
			"%d entries could not be read and are left out":                                       "%d éléments n’ont pas pu être lus et ont été omis",
			"The server sent them in a form this version does not know. The others are all here.": "Le serveur les a envoyés sous une forme que cette version ne connaît pas. Les autres sont tous là.",
		},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addSkippedEntriesWords) }
