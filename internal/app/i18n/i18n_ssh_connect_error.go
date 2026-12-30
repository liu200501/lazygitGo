package i18n

func addSshConnectErrorWords(all catalogSet) {
	// Order: zh-Hans, zh-Hant, ja, es, fr, ko.
	additions := map[string][]string{
		"Could not connect": {"无法连接", "無法連線", "接続できません", "No se pudo conectar", "Connexion impossible", "연결할 수 없습니다"},
		"Close error":       {"关闭错误提示", "關閉錯誤提示", "エラーを閉じる", "Cerrar el error", "Fermer l’erreur", "오류 닫기"},
		"The server refused the credentials. Check the user name and the password or key in this profile.": {
			"服务器拒绝了登录凭据。请检查此配置中的用户名，以及密码或密钥。",
			"伺服器拒絕了登入認證。請檢查此設定中的使用者名稱，以及密碼或金鑰。",
			"サーバーが認証情報を拒否しました。このプロファイルのユーザー名と、パスワードまたは鍵を確認してください。",
			"El servidor rechazó las credenciales. Revisa el usuario y la contraseña o la clave de este perfil.",
			"Le serveur a refusé les identifiants. Vérifiez le nom d’utilisateur et le mot de passe ou la clé de ce profil.",
			"서버가 자격 증명을 거부했습니다. 이 프로필의 사용자 이름과 비밀번호 또는 키를 확인하세요.",
		},
		"The server's host key did not match the one trusted before.": {
			"服务器的主机密钥与之前信任的不一致。",
			"伺服器的主機金鑰與先前信任的不一致。",
			"サーバーのホストキーが、以前に信頼したものと一致しません。",
			"La clave del host del servidor no coincide con la que se confió antes.",
			"La clé d’hôte du serveur ne correspond pas à celle approuvée précédemment.",
			"서버의 호스트 키가 이전에 신뢰한 키와 일치하지 않습니다.",
		},
		"The server did not answer. Check the address, the port and the network.": {
			"服务器没有响应。请检查地址、端口和网络。",
			"伺服器沒有回應。請檢查位址、連接埠和網路。",
			"サーバーから応答がありません。アドレス、ポート、ネットワークを確認してください。",
			"El servidor no respondió. Revisa la dirección, el puerto y la red.",
			"Le serveur ne répond pas. Vérifiez l’adresse, le port et le réseau.",
			"서버가 응답하지 않습니다. 주소, 포트, 네트워크를 확인하세요.",
		},
		"The server refused the connection. Check that SSH is running on this port.": {
			"服务器拒绝了连接。请确认此端口上正在运行 SSH。",
			"伺服器拒絕了連線。請確認此連接埠上正在執行 SSH。",
			"サーバーが接続を拒否しました。このポートで SSH が動作しているか確認してください。",
			"El servidor rechazó la conexión. Comprueba que SSH se esté ejecutando en este puerto.",
			"Le serveur a refusé la connexion. Vérifiez que SSH fonctionne sur ce port.",
			"서버가 연결을 거부했습니다. 이 포트에서 SSH가 실행 중인지 확인하세요.",
		},
		"Delete SSH profile": {"删除 SSH 配置", "刪除 SSH 設定檔", "SSH プロファイルを削除", "Eliminar perfil SSH", "Supprimer le profil SSH", "SSH 프로필 삭제"},
		"Its saved password or passphrase is removed too.": {
			"已保存的密码或口令也会一并删除。", "已儲存的密碼或通關密語也會一併刪除。", "保存されているパスワードまたはパスフレーズも削除されます。",
			"También se elimina la contraseña o frase de contraseña guardada.", "Le mot de passe ou la phrase secrète enregistré(e) est également supprimé(e).",
			"저장된 비밀번호 또는 암호도 함께 삭제됩니다.",
		},
		"Delete repository data": {"删除仓库数据", "刪除儲存庫資料", "リポジトリのデータを削除", "Eliminar los datos del repositorio", "Supprimer les données du dépôt", "저장소 데이터 삭제"},
		"This holds every commit and branch of the repository. Deleting it removes the history from the server, and this cannot be undone.": {
			"这里保存着仓库的全部提交和分支。删除后，历史记录将从服务器上消失，且无法撤销。",
			"這裡保存著儲存庫的全部提交和分支。刪除後，歷史記錄將從伺服器上消失，且無法復原。",
			"ここにはリポジトリのすべてのコミットとブランチが保存されています。削除すると履歴がサーバーから失われ、元に戻せません。",
			"Aquí se guardan todos los commits y ramas del repositorio. Al eliminarlo, el historial desaparece del servidor y no se puede deshacer.",
			"Ce dossier contient tous les commits et toutes les branches du dépôt. Le supprimer efface l’historique du serveur, de façon irréversible.",
			"여기에는 저장소의 모든 커밋과 브랜치가 들어 있습니다. 삭제하면 서버에서 기록이 사라지며 되돌릴 수 없습니다.",
		},
		"Delete remote file":       {"删除远程文件", "刪除遠端檔案", "リモートファイルを削除", "Eliminar archivo remoto", "Supprimer le fichier distant", "원격 파일 삭제"},
		"Delete remote folder":     {"删除远程文件夹", "刪除遠端資料夾", "リモートフォルダーを削除", "Eliminar carpeta remota", "Supprimer le dossier distant", "원격 폴더 삭제"},
		"Delete %s on the server?": {"要在服务器上删除 %s 吗？", "要在伺服器上刪除 %s 嗎？", "サーバー上の %s を削除しますか？", "¿Eliminar %s en el servidor?", "Supprimer %s sur le serveur ?", "서버에서 %s을(를) 삭제할까요?"},
		"The file is deleted from the server. This cannot be undone.":                         {"该文件将从服务器上删除，且无法撤销。", "該檔案將從伺服器上刪除，且無法復原。", "このファイルはサーバーから削除され、元に戻せません。", "El archivo se elimina del servidor. No se puede deshacer.", "Le fichier est supprimé du serveur. Cette action est irréversible.", "이 파일은 서버에서 삭제되며 되돌릴 수 없습니다."},
		"The folder and everything in it are deleted from the server. This cannot be undone.": {"该文件夹及其中所有内容将从服务器上删除，且无法撤销。", "該資料夾及其中所有內容將從伺服器上刪除，且無法復原。", "このフォルダーとその中身はすべてサーバーから削除され、元に戻せません。", "La carpeta y todo su contenido se eliminan del servidor. No se puede deshacer.", "Le dossier et tout son contenu sont supprimés du serveur. Cette action est irréversible.", "이 폴더와 그 안의 모든 내용은 서버에서 삭제되며 되돌릴 수 없습니다."},
		"Edit this profile":      {"编辑此配置", "編輯此設定", "このプロファイルを編集", "Editar este perfil", "Modifier ce profil", "이 프로필 편집"},
		"Delete this profile":    {"删除此配置", "刪除此設定", "このプロファイルを削除", "Eliminar este perfil", "Supprimer ce profil", "이 프로필 삭제"},
		"Delete SSH profile %s?": {"要删除 SSH 配置 %s 吗？", "要刪除 SSH 設定檔 %s 嗎？", "SSH プロファイル %s を削除しますか？", "¿Eliminar el perfil SSH %s?", "Supprimer le profil SSH %s ?", "SSH 프로필 %s을(를) 삭제할까요?"},
		"Git is not installed on the server, so it cannot be created here.":                                                {"服务器上没有安装 Git，无法在此创建仓库。", "伺服器上沒有安裝 Git，無法在此建立儲存庫。", "サーバーに Git がないため、ここでは作成できません。", "Git no está instalado en el servidor, así que no se puede crear aquí.", "Git n’est pas installé sur le serveur, il est donc impossible de le créer ici.", "서버에 Git이 설치되어 있지 않아 여기에 만들 수 없습니다."},
		"It is open in the Editor. Initialize Git to enable changes, history, branches and the other repository features.": {"已在编辑器中打开。初始化 Git 即可使用更改、历史、分支等仓库功能。", "已在編輯器中開啟。初始化 Git 即可使用變更、歷史、分支等儲存庫功能。", "エディターで開きました。Git を初期化すると、変更、履歴、ブランチなどのリポジトリ機能が使えます。", "Está abierta en el editor. Inicializa Git para usar cambios, historial, ramas y las demás funciones del repositorio.", "Le dossier est ouvert dans l’éditeur. Initialisez Git pour activer les modifications, l’historique, les branches et les autres fonctions du dépôt.", "편집기에서 열었습니다. Git을 초기화하면 변경 사항, 기록, 브랜치 등 저장소 기능을 사용할 수 있습니다."},
		"%d Git repositories are inside this folder. The folder itself is not one.":                                        {"此文件夹内有 %d 个 Git 仓库，文件夹本身不是仓库。", "此資料夾內有 %d 個 Git 儲存庫，資料夾本身不是儲存庫。", "このフォルダー内に Git リポジトリが %d 個あります。フォルダー自体はリポジトリではありません。", "Hay %d repositorios Git dentro de esta carpeta. La carpeta en sí no lo es.", "%d dépôts Git se trouvent dans ce dossier. Le dossier lui-même n’en est pas un.", "이 폴더 안에 Git 저장소가 %d개 있습니다. 폴더 자체는 저장소가 아닙니다."},
		"Git repositories found": {"发现 Git 仓库", "發現 Git 儲存庫", "Git リポジトリが見つかりました", "Repositorios Git encontrados", "Dépôts Git trouvés", "Git 저장소를 찾았습니다"},
		"Open a Git repository":  {"打开 Git 仓库", "開啟 Git 儲存庫", "Git リポジトリを開く", "Abrir un repositorio Git", "Ouvrir un dépôt Git", "Git 저장소 열기"},
		"Choose the repository to open. This folder stays available in the Editor.": {"选择要打开的仓库。此文件夹仍可在编辑器中使用。", "選擇要開啟的儲存庫。此資料夾仍可在編輯器中使用。", "開くリポジトリを選んでください。このフォルダーはエディターでも引き続き使えます。", "Elige el repositorio que abrir. Esta carpeta sigue disponible en el editor.", "Choisissez le dépôt à ouvrir. Ce dossier reste disponible dans l’éditeur.", "열 저장소를 선택하세요. 이 폴더는 편집기에서 계속 사용할 수 있습니다."},
	}
	catalogs := []map[string]string{all["zh-Hans"], all["zh-Hant"], all["ja"], all["es"], all["fr"]}
	korean := map[string]string{}
	for english, values := range additions {
		for i, catalog := range catalogs {
			catalog[english] = values[i]
		}
		all["ko"][english] = values[5]
	}
	addKorean(all, korean)
}

func init() { register(addSshConnectErrorWords) }
