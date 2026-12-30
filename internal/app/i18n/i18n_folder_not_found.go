package i18n

// The Home card's badge for a folder that is no longer on disk.
func folderNotFoundTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Folder not found": "找不到文件夹", "This folder no longer exists on disk": "该文件夹已不在磁盘上"},
		"zh-Hant": {"Folder not found": "找不到資料夾", "This folder no longer exists on disk": "該資料夾已不在磁碟上"},
		"ja":      {"Folder not found": "フォルダーが見つかりません", "This folder no longer exists on disk": "このフォルダーはディスク上に存在しません"},
		"ko":      {"Folder not found": "폴더를 찾을 수 없음", "This folder no longer exists on disk": "이 폴더는 더 이상 디스크에 없습니다"},
		"es":      {"Folder not found": "Carpeta no encontrada", "This folder no longer exists on disk": "Esta carpeta ya no existe en el disco"},
		"fr":      {"Folder not found": "Dossier introuvable", "This folder no longer exists on disk": "Ce dossier n’existe plus sur le disque"},
	}
}

func addFolderNotFoundWords(all catalogSet) {
	for language, additions := range folderNotFoundTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addFolderNotFoundWords) }
