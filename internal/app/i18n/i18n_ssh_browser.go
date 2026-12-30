package i18n

func addSshBrowserWords(all catalogSet) {
	additions := map[string][]string{
		"No folder loaded": {"尚未加载文件夹", "尚未載入資料夾", "フォルダーが読み込まれていません", "Ninguna carpeta cargada", "Aucun dossier chargé"},
		"Choose a Git-managed folder or enable repository creation, then click Open.": {"请选择由 Git 管理的文件夹，或允许创建仓库后点击“打开”。", "請選擇由 Git 管理的資料夾，或允許建立儲存庫，再按一下「開啟」。", "Git 管理下のフォルダーを選択するか、リポジトリの作成を許可してから「開く」をクリックしてください。", "Elige una carpeta gestionada por Git o permite la creación de un repositorio y pulsa Abrir.", "Choisissez un dossier géré par Git ou autorisez la création d’un dépôt, puis cliquez sur Ouvrir."},
		"Remote folder does not exist.":                                               {"远程文件夹不存在。", "遠端資料夾不存在。", "リモートフォルダーが存在しません。", "La carpeta remota no existe.", "Le dossier distant n’existe pas."},
		"Remote folder contents":                                                      {"远程文件夹内容", "遠端資料夾內容", "リモートフォルダーの内容", "Contenido de la carpeta remota", "Contenu du dossier distant"},
		"Cancel creating remote entry":                                                {"取消创建远程条目", "取消建立遠端項目", "リモートのファイルまたはフォルダーの作成をキャンセル", "Cancelar creación del elemento remoto", "Annuler la création de l’élément distant"},
		"Create remote entry":                                                         {"创建远程条目", "建立遠端項目", "リモートにファイルまたはフォルダーを作成", "Crear elemento remoto", "Créer un élément distant"},
		"Open creates a Git repository here if needed.":                               {"如有需要，点击“打开”会在此处创建 Git 仓库。", "如有需要，按一下「開啟」會在此處建立 Git 儲存庫。", "必要に応じて、「開く」をクリックするとここに Git リポジトリを作成します。", "Al pulsar Abrir, se crea aquí un repositorio Git si es necesario.", "Le bouton Ouvrir crée ici un dépôt Git si nécessaire."},
		"Browse remote folder":                                                        {"浏览远程文件夹", "瀏覽遠端資料夾", "リモートフォルダーを参照", "Explorar carpeta remota", "Parcourir le dossier distant"},
		"Parent folder":                                                               {"上级文件夹", "上層資料夾", "親フォルダー", "Carpeta superior", "Dossier parent"},
		"Allow creating a Git repository":                                             {"允许创建 Git 仓库", "允許建立 Git 儲存庫", "Git リポジトリの作成を許可", "Permitir crear un repositorio Git", "Autoriser la création d’un dépôt Git"},
		"This folder is empty":                                                        {"此文件夹为空", "此資料夾為空", "このフォルダーは空です", "Esta carpeta está vacía", "Ce dossier est vide"},
		"This folder is managed by Git":                                               {"此文件夹由 Git 管理", "此資料夾由 Git 管理", "このフォルダーは Git で管理されています", "Esta carpeta está gestionada por Git", "Ce dossier est géré par Git"},
		"Loading remote folder…":                                                      {"正在加载远程文件夹…", "正在載入遠端資料夾…", "リモートフォルダーを読み込み中…", "Cargando la carpeta remota…", "Chargement du dossier distant…"},
		"Browse remote folder %s":                                                     {"浏览远程文件夹 %s", "瀏覽遠端資料夾 %s", "リモートフォルダー %s を参照", "Explorar la carpeta remota %s", "Parcourir le dossier distant %s"},
	}
	catalogs := []map[string]string{all["zh-Hans"], all["zh-Hant"], all["ja"], all["es"], all["fr"]}
	for english, values := range additions {
		for i, catalog := range catalogs {
			catalog[english] = values[i]
		}
	}
}

func init() { register(addSshBrowserWords) }
