package i18n

func addAddressesWords(all catalogSet) {
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			"Folder, Git URL or ssh://": "文件夹、Git 地址或 ssh://",
			"Open a folder, or an address that starts with ssh://, docker://, podman:// or wsl://. To copy a repository from a URL, use Clone repository.": "可以打开文件夹，或以 ssh://、docker://、podman://、wsl:// 开头的地址。要从网址复制仓库，请用“克隆仓库”。",
			"Write a container's folder as docker://container/path or podman://container/path.":                                                            "容器里的文件夹请写成 docker://容器/路径 或 podman://容器/路径。",
			"Write a WSL folder as wsl://distribution/path.":                                                                                               "WSL 里的文件夹请写成 wsl://发行版/路径。",
			"WSL folders open only on Windows.":                                                                                                            "WSL 里的文件夹只能在 Windows 上打开。",
			"Write an SSH folder as ssh://user@host/path, or ssh://user@host:port/path.":                                                                   "SSH 上的文件夹请写成 ssh://用户名@主机/路径，或 ssh://用户名@主机:端口/路径。",
			"Leave the password out of the address. You can enter it when you connect.":                                                                    "地址里不要写密码，连接时再输入。",
		},
		"zh-Hant": {
			"Folder, Git URL or ssh://": "資料夾、Git 網址或 ssh://",
			"Open a folder, or an address that starts with ssh://, docker://, podman:// or wsl://. To copy a repository from a URL, use Clone repository.": "可以開啟資料夾，或以 ssh://、docker://、podman://、wsl:// 開頭的位址。要從網址複製儲存庫，請用「複製儲存庫」。",
			"Write a container's folder as docker://container/path or podman://container/path.":                                                            "容器裡的資料夾請寫成 docker://容器/路徑 或 podman://容器/路徑。",
			"Write a WSL folder as wsl://distribution/path.":                                                                                               "WSL 裡的資料夾請寫成 wsl://發行版/路徑。",
			"WSL folders open only on Windows.":                                                                                                            "WSL 裡的資料夾只能在 Windows 上開啟。",
			"Write an SSH folder as ssh://user@host/path, or ssh://user@host:port/path.":                                                                   "SSH 上的資料夾請寫成 ssh://使用者@主機/路徑，或 ssh://使用者@主機:連接埠/路徑。",
			"Leave the password out of the address. You can enter it when you connect.":                                                                    "位址裡不要寫密碼，連線時再輸入。",
		},
		"ja": {
			"Folder, Git URL or ssh://": "フォルダー、Git URL、ssh://",
			"Open a folder, or an address that starts with ssh://, docker://, podman:// or wsl://. To copy a repository from a URL, use Clone repository.": "フォルダー、または ssh://、docker://、podman://、wsl:// で始まるアドレスを開けます。URL からリポジトリを取得するには「リポジトリをクローン」を使ってください。",
			"Write a container's folder as docker://container/path or podman://container/path.":                                                            "コンテナー内のフォルダーは docker://コンテナー/パス または podman://コンテナー/パス と入力してください。",
			"Write a WSL folder as wsl://distribution/path.":                                                                                               "WSL のフォルダーは wsl://ディストリビューション/パス と入力してください。",
			"WSL folders open only on Windows.":                                                                                                            "WSL のフォルダーは Windows でのみ開けます。",
			"Write an SSH folder as ssh://user@host/path, or ssh://user@host:port/path.":                                                                   "SSH のフォルダーは ssh://ユーザー@ホスト/パス または ssh://ユーザー@ホスト:ポート/パス と入力してください。",
			"Leave the password out of the address. You can enter it when you connect.":                                                                    "アドレスにパスワードを含めないでください。接続時に入力できます。",
		},
		"ko": {
			"Folder, Git URL or ssh://": "폴더, Git URL 또는 ssh://",
			"Open a folder, or an address that starts with ssh://, docker://, podman:// or wsl://. To copy a repository from a URL, use Clone repository.": "폴더 또는 ssh://, docker://, podman://, wsl://로 시작하는 주소를 여세요. URL에서 저장소를 가져오려면 저장소 클론을 사용하세요.",
			"Write a container's folder as docker://container/path or podman://container/path.":                                                            "컨테이너 폴더는 docker://컨테이너/경로 또는 podman://컨테이너/경로로 입력하세요.",
			"Write a WSL folder as wsl://distribution/path.":                                                                                               "WSL 폴더는 wsl://배포판/경로로 입력하세요.",
			"WSL folders open only on Windows.":                                                                                                            "WSL 폴더는 Windows에서만 열 수 있습니다.",
			"Write an SSH folder as ssh://user@host/path, or ssh://user@host:port/path.":                                                                   "SSH 폴더는 ssh://사용자@호스트/경로 또는 ssh://사용자@호스트:포트/경로로 입력하세요.",
			"Leave the password out of the address. You can enter it when you connect.":                                                                    "주소에 비밀번호를 넣지 마세요. 연결할 때 입력할 수 있습니다.",
		},
		"es": {
			"Folder, Git URL or ssh://": "Carpeta, URL de Git o ssh://",
			"Open a folder, or an address that starts with ssh://, docker://, podman:// or wsl://. To copy a repository from a URL, use Clone repository.": "Abre una carpeta o una dirección que empiece por ssh://, docker://, podman:// o wsl://. Para copiar un repositorio desde una URL, usa Clonar repositorio.",
			"Write a container's folder as docker://container/path or podman://container/path.":                                                            "Escribe la carpeta de un contenedor como docker://contenedor/ruta o podman://contenedor/ruta.",
			"Write a WSL folder as wsl://distribution/path.":                                                                                               "Escribe una carpeta de WSL como wsl://distribución/ruta.",
			"WSL folders open only on Windows.":                                                                                                            "Las carpetas de WSL solo se abren en Windows.",
			"Write an SSH folder as ssh://user@host/path, or ssh://user@host:port/path.":                                                                   "Escribe una carpeta SSH como ssh://usuario@host/ruta o ssh://usuario@host:puerto/ruta.",
			"Leave the password out of the address. You can enter it when you connect.":                                                                    "No incluyas la contraseña en la dirección. Podrás introducirla al conectar.",
		},
		"fr": {
			"Folder, Git URL or ssh://": "Dossier, URL Git ou ssh://",
			"Open a folder, or an address that starts with ssh://, docker://, podman:// or wsl://. To copy a repository from a URL, use Clone repository.": "Ouvrez un dossier ou une adresse commençant par ssh://, docker://, podman:// ou wsl://. Pour copier un dépôt depuis une URL, utilisez Cloner le dépôt.",
			"Write a container's folder as docker://container/path or podman://container/path.":                                                            "Écrivez le dossier d'un conteneur sous la forme docker://conteneur/chemin ou podman://conteneur/chemin.",
			"Write a WSL folder as wsl://distribution/path.":                                                                                               "Écrivez un dossier WSL sous la forme wsl://distribution/chemin.",
			"WSL folders open only on Windows.":                                                                                                            "Les dossiers WSL ne s'ouvrent que sous Windows.",
			"Write an SSH folder as ssh://user@host/path, or ssh://user@host:port/path.":                                                                   "Écrivez un dossier SSH sous la forme ssh://utilisateur@hôte/chemin ou ssh://utilisateur@hôte:port/chemin.",
			"Leave the password out of the address. You can enter it when you connect.":                                                                    "N'indiquez pas le mot de passe dans l'adresse. Vous pourrez le saisir à la connexion.",
		},
	} {
		for english, word := range words {
			all[language][english] = word
		}
	}
}

func init() { register(addAddressesWords) }
