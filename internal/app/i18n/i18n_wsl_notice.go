package i18n

func addWslNoticeWords(all catalogSet) {
	const title = "This repository is inside WSL"
	const body = "Opening it through the Windows share can be slow. For a faster experience, open it over SSH to WSL. That needs an SSH server running there."
	for language, entries := range map[string][2]string{
		"zh-Hans": {"此仓库位于 WSL 中", "通过 Windows 共享路径打开可能较慢。用 SSH 连接 WSL 打开，体验会更快；需要 WSL 里运行 SSH 服务。"},
		"zh-Hant": {"此儲存庫位於 WSL 中", "透過 Windows 共用路徑開啟可能較慢。用 SSH 連線 WSL 開啟，體驗會更快；需要 WSL 中執行 SSH 服務。"},
		"ja":      {"このリポジトリは WSL 内にあります", "Windows の共有経由で開くと遅くなることがあります。SSH で WSL に接続して開くと速くなります。WSL 側で SSH サーバーが必要です。"},
		"ko":      {"이 저장소는 WSL 안에 있습니다", "Windows 공유를 통해 열면 느릴 수 있습니다. SSH로 WSL에 연결해 열면 더 빠릅니다. WSL에서 SSH 서버가 실행 중이어야 합니다."},
		"es":      {"Este repositorio está en WSL", "Abrirlo a través del recurso compartido de Windows puede ser lento. Ábrelo por SSH en WSL para que vaya más rápido; allí debe haber un servidor SSH en marcha."},
		"fr":      {"Ce dépôt se trouve dans WSL", "L’ouvrir via le partage Windows peut être lent. Pour plus de rapidité, ouvrez-le par SSH vers WSL ; un serveur SSH doit y être lancé."},
	} {
		all[language][title], all[language][body] = entries[0], entries[1]
	}
}

func init() { register(addWslNoticeWords) }
