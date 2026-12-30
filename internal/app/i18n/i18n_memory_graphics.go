package i18n

func memoryGraphicsTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Code and data of the system, its drivers and the libraries the app uses.":        "系统、驱动和应用所用库的代码与数据。",
			"The app's part of the computer's memory, without the graphics card's.":           "应用占用的电脑内存，不含显卡上的显存。",
			"Held on the graphics card to draw the window, apart from the computer's memory.": "为绘制窗口占用的显卡显存，不属于电脑内存。",

			"CPU memory": "CPU 内存",
			"GPU memory": "GPU 内存",
			"Held in the computer's own memory: Apple chips have no separate video memory.": "占用的是电脑内存：Apple 芯片没有独立显存。",
			"Total": "合计",
			"Follow activity updates while the app is drawing anyway. Live updates on every change and keeps the graphics driver's memory held.": "跟随操作：应用本来就在绘制时更新。实时：有变化就更新，显卡驱动的内存会一直占着。",

			"Go heap": "Go 堆",
			"The app's own memory: files, commits, diffs and caches.": "应用自己的内存：文件、提交、差异和缓存。",

			"Window buffers": "画面缓冲",
			"The picture of the window. It grows with the window's size.": "窗口的画面。窗口越大占得越多。",
			"Graphics driver": "显卡驱动",
			"Apple's driver. About 100 MB while the window is drawing, freed a few seconds after.": "Apple 的驱动。窗口绘制时约 100 MB，停止几秒后释放。",
			"System libraries and other":                             "系统库及其他",
			"Code and data of macOS and the libraries the app uses.": "macOS 和应用所用库的代码与数据。",
			"Shown in the status bar":                                "状态栏显示",
			"The system total without the graphics driver.":          "系统总占用减去显卡驱动。",
			"Status bar refresh":                                     "状态栏刷新",
			"Follow activity":                                        "跟随操作",
			"Live":                                                   "实时",
		},
		"zh-Hant": {
			"Code and data of the system, its drivers and the libraries the app uses.":        "系統、驅動程式與應用程式所用函式庫的程式碼與資料。",
			"The app's part of the computer's memory, without the graphics card's.":           "應用程式佔用的電腦記憶體，不含顯示卡上的記憶體。",
			"Held on the graphics card to draw the window, apart from the computer's memory.": "為繪製視窗佔用的顯示卡記憶體，不屬於電腦記憶體。",

			"CPU memory": "CPU 記憶體",
			"GPU memory": "GPU 記憶體",
			"Held in the computer's own memory: Apple chips have no separate video memory.": "佔用的是電腦記憶體：Apple 晶片沒有獨立顯示記憶體。",
			"Total": "合計",
			"Follow activity updates while the app is drawing anyway. Live updates on every change and keeps the graphics driver's memory held.": "跟隨操作：應用程式本來就在繪製時更新。即時：有變化就更新，顯示卡驅動程式的記憶體會一直佔用。",

			"Go heap": "Go 堆積",
			"The app's own memory: files, commits, diffs and caches.": "應用程式自己的記憶體：檔案、提交、差異與快取。",

			"Window buffers": "畫面緩衝",
			"The picture of the window. It grows with the window's size.": "視窗的畫面。視窗越大佔得越多。",
			"Graphics driver": "顯示卡驅動程式",
			"Apple's driver. About 100 MB while the window is drawing, freed a few seconds after.": "Apple 的驅動程式。視窗繪製時約 100 MB，停止幾秒後釋放。",
			"System libraries and other":                             "系統函式庫及其他",
			"Code and data of macOS and the libraries the app uses.": "macOS 與應用程式所用函式庫的程式碼與資料。",
			"Shown in the status bar":                                "狀態列顯示",
			"The system total without the graphics driver.":          "系統總佔用減去顯示卡驅動程式。",
			"Status bar refresh":                                     "狀態列更新",
			"Follow activity":                                        "跟隨操作",
			"Live":                                                   "即時",
		},
		"ja": {
			"Code and data of the system, its drivers and the libraries the app uses.":        "システム、ドライバ、アプリが使うライブラリのコードとデータです。",
			"The app's part of the computer's memory, without the graphics card's.":           "アプリが使う本体のメモリです。グラフィックスカードのメモリは含みません。",
			"Held on the graphics card to draw the window, apart from the computer's memory.": "ウインドウの描画に使うグラフィックスカードのメモリです。本体のメモリとは別です。",

			"CPU memory": "CPU メモリ",
			"GPU memory": "GPU メモリ",
			"Held in the computer's own memory: Apple chips have no separate video memory.": "本体のメモリを使います。Apple チップに専用のビデオメモリはありません。",
			"Total": "合計",
			"Follow activity updates while the app is drawing anyway. Live updates on every change and keeps the graphics driver's memory held.": "操作に合わせる：もともと描画している間に更新します。リアルタイム：変化のたびに更新し、グラフィックスドライバのメモリは確保されたままです。",

			"Go heap": "Go ヒープ",
			"The app's own memory: files, commits, diffs and caches.": "アプリ自身のメモリ：ファイル、コミット、差分、キャッシュ。",

			"Window buffers": "ウインドウバッファ",
			"The picture of the window. It grows with the window's size.": "ウインドウの画像です。ウインドウが大きいほど増えます。",
			"Graphics driver": "グラフィックスドライバ",
			"Apple's driver. About 100 MB while the window is drawing, freed a few seconds after.": "Apple のドライバです。描画中は約 100 MB で、数秒後に解放されます。",
			"System libraries and other":                             "システムライブラリほか",
			"Code and data of macOS and the libraries the app uses.": "macOS とアプリが使うライブラリのコードとデータです。",
			"Shown in the status bar":                                "ステータスバーの表示",
			"The system total without the graphics driver.":          "全体の使用量からグラフィックスドライバを引いた値です。",
			"Status bar refresh":                                     "ステータスバーの更新",
			"Follow activity":                                        "操作に合わせる",
			"Live":                                                   "リアルタイム",
		},
		"es": {
			"Code and data of the system, its drivers and the libraries the app uses.":        "Código y datos del sistema, sus controladores y las bibliotecas que usa la aplicación.",
			"The app's part of the computer's memory, without the graphics card's.":           "La parte de la memoria del equipo que usa la aplicación, sin la de la tarjeta gráfica.",
			"Held on the graphics card to draw the window, apart from the computer's memory.": "Memoria de la tarjeta gráfica usada para dibujar la ventana, aparte de la del equipo.",

			"CPU memory": "Memoria de CPU",
			"GPU memory": "Memoria de GPU",
			"Held in the computer's own memory: Apple chips have no separate video memory.": "Usa la memoria del equipo: los chips de Apple no tienen memoria de vídeo aparte.",
			"Total": "Total",
			"Follow activity updates while the app is drawing anyway. Live updates on every change and keeps the graphics driver's memory held.": "Según la actividad: se actualiza cuando la app ya está dibujando. En directo: se actualiza con cada cambio y mantiene la memoria del controlador gráfico.",

			"Go heap": "Heap de Go",
			"The app's own memory: files, commits, diffs and caches.": "La memoria propia de la aplicación: archivos, commits, diffs y cachés.",

			"Window buffers": "Búferes de ventana",
			"The picture of the window. It grows with the window's size.": "La imagen de la ventana. Crece con su tamaño.",
			"Graphics driver": "Controlador gráfico",
			"Apple's driver. About 100 MB while the window is drawing, freed a few seconds after.": "El controlador de Apple. Unos 100 MB mientras la ventana dibuja; se libera unos segundos después.",
			"System libraries and other":                             "Bibliotecas del sistema y otros",
			"Code and data of macOS and the libraries the app uses.": "Código y datos de macOS y de las bibliotecas que usa la aplicación.",
			"Shown in the status bar":                                "En la barra de estado",
			"The system total without the graphics driver.":          "El total del sistema sin el controlador gráfico.",
			"Status bar refresh":                                     "Actualización de la barra de estado",
			"Follow activity":                                        "Con la actividad",
			"Live":                                                   "En vivo",
		},
		"fr": {
			"Code and data of the system, its drivers and the libraries the app uses.":        "Code et données du système, de ses pilotes et des bibliothèques utilisées.",
			"The app's part of the computer's memory, without the graphics card's.":           "La part de la mémoire de l’ordinateur prise par l’application, sans celle de la carte graphique.",
			"Held on the graphics card to draw the window, apart from the computer's memory.": "Mémoire de la carte graphique prise pour dessiner la fenêtre, à part de celle de l’ordinateur.",

			"CPU memory": "Mémoire CPU",
			"GPU memory": "Mémoire GPU",
			"Held in the computer's own memory: Apple chips have no separate video memory.": "Prise sur la mémoire de l’ordinateur : les puces Apple n’ont pas de mémoire vidéo séparée.",
			"Total": "Total",
			"Follow activity updates while the app is drawing anyway. Live updates on every change and keeps the graphics driver's memory held.": "Selon l’activité : mise à jour quand l’application dessine déjà. En direct : à chaque changement, et le pilote graphique garde sa mémoire.",

			"Go heap": "Tas Go",
			"The app's own memory: files, commits, diffs and caches.": "La mémoire propre à l’application : fichiers, commits, diffs et caches.",

			"Window buffers": "Tampons de fenêtre",
			"The picture of the window. It grows with the window's size.": "L’image de la fenêtre. Elle grandit avec sa taille.",
			"Graphics driver": "Pilote graphique",
			"Apple's driver. About 100 MB while the window is drawing, freed a few seconds after.": "Le pilote d’Apple. Environ 100 Mo pendant le dessin, libérés quelques secondes après.",
			"System libraries and other":                             "Bibliothèques système et autres",
			"Code and data of macOS and the libraries the app uses.": "Code et données de macOS et des bibliothèques utilisées.",
			"Shown in the status bar":                                "Affiché dans la barre d’état",
			"The system total without the graphics driver.":          "Le total système sans le pilote graphique.",
			"Status bar refresh":                                     "Actualisation de la barre d’état",
			"Follow activity":                                        "Selon l’activité",
			"Live":                                                   "En direct",
		},
		"ko": {
			"Code and data of the system, its drivers and the libraries the app uses.":        "시스템, 드라이버, 앱이 사용하는 라이브러리의 코드와 데이터입니다.",
			"The app's part of the computer's memory, without the graphics card's.":           "앱이 사용하는 컴퓨터 메모리이며 그래픽 카드 메모리는 제외됩니다.",
			"Held on the graphics card to draw the window, apart from the computer's memory.": "창을 그리는 데 쓰는 그래픽 카드 메모리이며 컴퓨터 메모리와 별개입니다.",

			"CPU memory": "CPU 메모리",
			"GPU memory": "GPU 메모리",
			"Held in the computer's own memory: Apple chips have no separate video memory.": "컴퓨터 메모리를 사용합니다. Apple 칩에는 별도의 비디오 메모리가 없습니다.",
			"Total": "합계",
			"Follow activity updates while the app is drawing anyway. Live updates on every change and keeps the graphics driver's memory held.": "활동 따름: 앱이 이미 그리는 동안 갱신합니다. 실시간: 변할 때마다 갱신하며 그래픽 드라이버 메모리를 계속 차지합니다.",

			"Go heap": "Go 힙",
			"The app's own memory: files, commits, diffs and caches.": "앱 자체의 메모리: 파일, 커밋, diff, 캐시.",

			"Window buffers": "창 버퍼",
			"The picture of the window. It grows with the window's size.": "창의 화면입니다. 창이 클수록 늘어납니다.",
			"Graphics driver": "그래픽 드라이버",
			"Apple's driver. About 100 MB while the window is drawing, freed a few seconds after.": "Apple 드라이버입니다. 그리는 동안 약 100MB이며 몇 초 뒤 해제됩니다.",
			"System libraries and other":                             "시스템 라이브러리 및 기타",
			"Code and data of macOS and the libraries the app uses.": "macOS와 앱이 사용하는 라이브러리의 코드와 데이터입니다.",
			"Shown in the status bar":                                "상태 표시줄에 표시",
			"The system total without the graphics driver.":          "시스템 총 사용량에서 그래픽 드라이버를 뺀 값입니다.",
			"Status bar refresh":                                     "상태 표시줄 새로 고침",
			"Follow activity":                                        "작업에 맞춰",
			"Live":                                                   "실시간",
		},
	}
}

func addMemoryGraphicsWords(all catalogSet) {
	for language, additions := range memoryGraphicsTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addMemoryGraphicsWords) }
