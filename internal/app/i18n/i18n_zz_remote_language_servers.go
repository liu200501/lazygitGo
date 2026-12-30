package i18n

// Language servers on the host of an SSH or container workspace.
func addRemoteLanguageServersWords(all catalogSet) {
	languages := [6]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"}
	for _, row := range [][7]string{
		{"Installing it on the remote host…", "正在安装到远程主机…", "正在安裝到遠端主機…", "リモートホストにインストールしています…", "원격 호스트에 설치하는 중…", "Instalándolo en el equipo remoto…", "Installation sur l’hôte distant…"},
		{"This deletes the copy lazygitGo downloaded to the remote host.", "这会删除 lazygitGo 下载到远程主机上的副本。", "這會刪除 lazygitGo 下載到遠端主機上的副本。", "lazygitGo がリモートホストにダウンロードしたコピーを削除します。", "lazygitGo가 원격 호스트에 다운로드한 사본을 삭제합니다.", "Se eliminará la copia que lazygitGo descargó en el equipo remoto.", "La copie téléchargée par lazygitGo sur l’hôte distant sera supprimée."},
		{"Download it to the remote host, for code intelligence in %s files.", "下载到远程主机，为 %s 文件提供代码智能。", "下載到遠端主機，為 %s 檔案提供程式碼智慧功能。", "リモートホストにダウンロードして、%s ファイルのコード支援を有効にします。", "원격 호스트에 다운로드하여 %s 파일의 코드 인텔리전스를 사용합니다.", "Descárgalo en el equipo remoto para tener asistencia de código en archivos %s.", "Téléchargez-le sur l’hôte distant pour l’assistance au code dans les fichiers %s."},
		{"The open workspace is on another machine: its language servers run there and are downloaded to it.", "当前工作区在另一台机器上：语言服务器在那里运行，也下载到那里。", "目前的工作區在另一台機器上：語言伺服器在那裡執行，也下載到那裡。", "開いているワークスペースは別のマシンにあります。言語サーバーはそこで動作し、そこにダウンロードされます。", "열린 작업 공간은 다른 컴퓨터에 있습니다. 언어 서버는 그곳에서 실행되고 그곳에 다운로드됩니다.", "El espacio de trabajo abierto está en otro equipo: sus servidores de lenguaje se ejecutan y se descargan allí.", "L’espace de travail ouvert est sur une autre machine : ses serveurs de langage s’y exécutent et y sont téléchargés."},
		{"Too many language servers run on the remote host. Stop one to start another.", "远程主机上运行的语言服务器太多。停止一个后才能启动另一个。", "遠端主機上執行的語言伺服器太多。停止一個後才能啟動另一個。", "リモートホストで動作中の言語サーバーが多すぎます。別のサーバーを起動するには、いずれかを停止してください。", "원격 호스트에서 실행 중인 언어 서버가 너무 많습니다. 다른 서버를 시작하려면 하나를 중지하세요.", "Hay demasiados servidores de lenguaje en marcha en el equipo remoto. Detén uno para iniciar otro.", "Trop de serveurs de langage s’exécutent sur l’hôte distant. Arrêtez-en un pour en lancer un autre."},
	} {
		for i, language := range languages {
			all[language][row[0]] = row[i+1]
		}
	}
}

func init() { register(addRemoteLanguageServersWords) }
