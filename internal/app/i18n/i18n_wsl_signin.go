package i18n

// A repository inside WSL signs in with the distribution's own credentials.
const wslSignInText = "Git was not allowed in. This repository is inside WSL, so set up a Git credential helper or load your SSH key there, then try again."

func wslSignInTranslations() map[string]string {
	return map[string]string{
		"zh-Hans": "Git 未获得访问权限。此仓库位于 WSL 内，请在 WSL 里配置 Git 凭据助手或加载 SSH 密钥，然后重试。",
		"zh-Hant": "Git 未取得存取權限。此儲存庫位於 WSL 內，請在 WSL 裡設定 Git 認證協助程式或載入 SSH 金鑰，然後再試一次。",
		"ja":      "Git のアクセスが拒否されました。このリポジトリは WSL 内にあるため、WSL 側で Git の認証情報ヘルパーを設定するか SSH キーを読み込んでから、もう一度お試しください。",
		"ko":      "Git 접근이 거부되었습니다. 이 저장소는 WSL 안에 있으므로 WSL에서 Git 자격 증명 도우미를 설정하거나 SSH 키를 로드한 뒤 다시 시도하세요.",
		"es":      "Git no tuvo permiso. Este repositorio está dentro de WSL: configure allí un asistente de credenciales de Git o cargue su clave SSH y vuelva a intentarlo.",
		"fr":      "Git n'a pas été autorisé. Ce dépôt est dans WSL : configurez-y un assistant d'identification Git ou chargez votre clé SSH, puis réessayez.",
	}
}

func addWslSigninWords(all catalogSet) {
	for language, translated := range wslSignInTranslations() {
		all[language][wslSignInText] = translated
	}
}

func init() { register(addWslSigninWords) }
