package i18n

// What the news say of large repositories and the search index.
func addWhatsNewLighterWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"Big repositories feel lighter": "大仓库用起来更轻快",
			"Pull requests and issues load as you scroll, Git blame reads a file's history once, and the pictures of a Markdown preview leave memory when you leave the Editor.": "拉取请求和议题边滚动边加载，Git blame 只读一遍文件历史，离开编辑器后 Markdown 预览的图片会从内存中释放。",
			"Search while the index is checked": "检查索引时也能搜索",
			"The index button pulses green while a saved index is compared with your files. Type a search then, and it runs as soon as the index is ready.": "打开仓库时会把已保存的索引和文件核对一遍，这时索引按钮会闪着绿光。现在就可以输入搜索内容，索引一就绪就会开始搜索。",
		},
		"zh-Hant": {
			"Big repositories feel lighter": "大型儲存庫用起來更輕快",
			"Pull requests and issues load as you scroll, Git blame reads a file's history once, and the pictures of a Markdown preview leave memory when you leave the Editor.": "拉取請求和議題邊捲動邊載入，Git blame 只讀一遍檔案歷史，離開編輯器後 Markdown 預覽的圖片會從記憶體中釋放。",
			"Search while the index is checked": "檢查索引時也能搜尋",
			"The index button pulses green while a saved index is compared with your files. Type a search then, and it runs as soon as the index is ready.": "開啟儲存庫時會把已儲存的索引和檔案核對一遍，這時索引按鈕會閃著綠光。現在就可以輸入搜尋內容，索引一就緒就會開始搜尋。",
		},
		"ja": {
			"Big repositories feel lighter": "大きなリポジトリも軽快に",
			"Pull requests and issues load as you scroll, Git blame reads a file's history once, and the pictures of a Markdown preview leave memory when you leave the Editor.": "プルリクエストと Issue はスクロールに合わせて読み込まれ、Git blame はファイルの履歴を一度だけ読みます。Markdown プレビューの画像は、エディターを離れるとメモリから解放されます。",
			"Search while the index is checked": "インデックスの確認中でも検索",
			"The index button pulses green while a saved index is compared with your files. Type a search then, and it runs as soon as the index is ready.": "保存済みのインデックスをファイルと照合している間、インデックスのボタンが緑色にゆっくり点滅します。その間に検索語を入力すれば、準備ができしだい検索が始まります。",
		},
		"ko": {
			"Big repositories feel lighter": "큰 저장소도 더 가볍게",
			"Pull requests and issues load as you scroll, Git blame reads a file's history once, and the pictures of a Markdown preview leave memory when you leave the Editor.": "풀 리퀘스트와 이슈는 스크롤에 맞춰 불러오고, Git blame은 파일 기록을 한 번만 읽습니다. Markdown 미리보기의 그림은 편집기를 떠나면 메모리에서 해제됩니다.",
			"Search while the index is checked": "인덱스를 확인하는 동안에도 검색",
			"The index button pulses green while a saved index is compared with your files. Type a search then, and it runs as soon as the index is ready.": "저장된 인덱스를 파일과 비교하는 동안 인덱스 버튼이 초록색으로 깜박입니다. 그때 검색어를 입력하면 인덱스가 준비되는 대로 검색합니다.",
		},
		"es": {
			"Big repositories feel lighter": "Los repositorios grandes van más ligeros",
			"Pull requests and issues load as you scroll, Git blame reads a file's history once, and the pictures of a Markdown preview leave memory when you leave the Editor.": "Las pull requests y las incidencias se cargan al desplazarte, Git blame lee el historial de un archivo una sola vez y las imágenes de la vista previa de Markdown salen de la memoria al dejar el editor.",
			"Search while the index is checked": "Busca mientras se comprueba el índice",
			"The index button pulses green while a saved index is compared with your files. Type a search then, and it runs as soon as the index is ready.": "El botón del índice late en verde mientras un índice guardado se compara con tus archivos. Escribe entonces una búsqueda y se hará en cuanto el índice esté listo.",
		},
		"fr": {
			"Big repositories feel lighter": "Les grands dépôts sont plus légers",
			"Pull requests and issues load as you scroll, Git blame reads a file's history once, and the pictures of a Markdown preview leave memory when you leave the Editor.": "Les pull requests et les tickets se chargent au défilement, Git blame ne lit l’historique d’un fichier qu’une fois, et les images de l’aperçu Markdown quittent la mémoire quand vous quittez l’éditeur.",
			"Search while the index is checked": "Cherchez pendant la vérification de l’index",
			"The index button pulses green while a saved index is compared with your files. Type a search then, and it runs as soon as the index is ready.": "Le bouton de l’index pulse en vert pendant qu’un index enregistré est comparé à vos fichiers. Saisissez alors une recherche : elle se lance dès que l’index est prêt.",
		},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addWhatsNewLighterWords) }
