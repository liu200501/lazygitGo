package i18n

// What Settings promises about crash logs.
func addDiagnosticsPrivacyWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Crash logs stay on this computer. The app never uploads them.\nExport saves one text file where you choose. You can read, edit or delete it, and nobody gets it unless you send it yourself.\nPasswords and tokens the app recognizes and your home folder's path are taken out. Error messages can still name files, branches and servers, so read it before you share it.": {
			"崩溃日志只保存在这台电脑上，应用绝不会上传。\n导出时由你选择位置，存成一个文本文件。你可以随时查看、修改或删除；除非你自己发出去，否则没有人能看到。\n能识别的密码、令牌和主目录路径会自动去掉。但报错信息里仍可能有文件名、分支名和服务器名，分享前请先看一遍。",
			"當機記錄只儲存在這台電腦上，應用程式絕不會上傳。\n匯出時由你選擇位置，存成一個文字檔。你可以隨時檢視、修改或刪除；除非你自己傳出去，否則沒有人能看到。\n能辨識的密碼、權杖和主目錄路徑會自動移除。但錯誤訊息裡仍可能有檔名、分支名和伺服器名，分享前請先看一遍。",
			"クラッシュログはこのコンピューターにだけ保存され、アプリがアップロードすることはありません。\n書き出すと、選んだ場所に 1 つのテキストファイルとして保存されます。閲覧、編集、削除は自由で、自分で送らない限り誰にも渡りません。\n検出できたパスワードやトークン、ホームフォルダーのパスは取り除かれます。エラーメッセージにはファイル名、ブランチ名、サーバー名が残ることがあるため、共有する前に確認してください。",
			"Los registros de fallos se quedan en este equipo. La aplicación nunca los sube.\nAl exportar se guarda un archivo de texto donde elijas. Puedes leerlo, editarlo o borrarlo, y nadie lo recibe si no lo envías tú.\nSe quitan las contraseñas y los tokens que la aplicación reconoce y la ruta de tu carpeta personal. Los mensajes de error aún pueden nombrar archivos, ramas y servidores: léelo antes de compartirlo.",
			"Les journaux de plantage restent sur cet ordinateur. L'application ne les envoie jamais.\nL'export enregistre un fichier texte à l'endroit de votre choix. Vous pouvez le lire, le modifier ou le supprimer, et personne ne le reçoit si vous ne l'envoyez pas vous-même.\nLes mots de passe et jetons que l'application reconnaît et le chemin de votre dossier personnel sont retirés. Les messages d'erreur peuvent encore nommer des fichiers, des branches et des serveurs : relisez-le avant de le partager.",
			"충돌 로그는 이 컴퓨터에만 보관되며 앱이 업로드하는 일은 없습니다.\n내보내면 선택한 위치에 텍스트 파일 하나로 저장됩니다. 직접 읽고 수정하거나 삭제할 수 있으며, 직접 보내지 않는 한 아무도 받지 않습니다.\n앱이 알아본 비밀번호와 토큰, 홈 폴더 경로는 제거됩니다. 오류 메시지에는 파일, 브랜치, 서버 이름이 남을 수 있으니 공유하기 전에 읽어 보세요.",
		},
	})
}

func init() { register(addDiagnosticsPrivacyWords) }
