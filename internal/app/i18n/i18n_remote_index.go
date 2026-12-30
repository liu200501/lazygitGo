package i18n

// The search index button of an SSH workspace.
func remoteIndexTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Downloading the remote files to build the search index on this computer. Search is available once it is ready.": "正在下载远程文件，以便在本机建立搜索索引。就绪后即可搜索。",
			"The remote files are not indexed, so search is unavailable. Click to build the index on this computer.":         "远程文件尚未索引，因此无法搜索。点击即可在本机建立索引。",
		},
		"zh-Hant": {
			"Downloading the remote files to build the search index on this computer. Search is available once it is ready.": "正在下載遠端檔案，以便在本機建立搜尋索引。就緒後即可搜尋。",
			"The remote files are not indexed, so search is unavailable. Click to build the index on this computer.":         "遠端檔案尚未建立索引，因此無法搜尋。按一下即可在本機建立索引。",
		},
		"ja": {
			"Downloading the remote files to build the search index on this computer. Search is available once it is ready.": "このコンピューターで検索インデックスを作成するため、リモートのファイルをダウンロードしています。準備ができると検索できます。",
			"The remote files are not indexed, so search is unavailable. Click to build the index on this computer.":         "リモートのファイルはインデックスがないため、検索は利用できません。クリックするとこのコンピューターにインデックスを作成します。",
		},
		"es": {
			"Downloading the remote files to build the search index on this computer. Search is available once it is ready.": "Descargando los archivos remotos para crear el índice de búsqueda en este equipo. La búsqueda estará disponible cuando esté listo.",
			"The remote files are not indexed, so search is unavailable. Click to build the index on this computer.":         "Los archivos remotos no están indexados, así que la búsqueda no está disponible. Haz clic para crear el índice en este equipo.",
		},
		"fr": {
			"Downloading the remote files to build the search index on this computer. Search is available once it is ready.": "Téléchargement des fichiers distants pour créer l'index de recherche sur cet ordinateur. La recherche sera disponible dès qu'il sera prêt.",
			"The remote files are not indexed, so search is unavailable. Click to build the index on this computer.":         "Les fichiers distants ne sont pas indexés : la recherche est indisponible. Cliquez pour créer l'index sur cet ordinateur.",
		},
		"ko": {
			"Downloading the remote files to build the search index on this computer. Search is available once it is ready.": "이 컴퓨터에 검색 색인을 만들기 위해 원격 파일을 내려받는 중입니다. 준비되면 검색할 수 있습니다.",
			"The remote files are not indexed, so search is unavailable. Click to build the index on this computer.":         "원격 파일이 색인되지 않아 검색할 수 없습니다. 클릭하면 이 컴퓨터에 색인을 만듭니다.",
		},
	}
}

func addRemoteIndexWords(all catalogSet) {
	for language, additions := range remoteIndexTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRemoteIndexWords) }
