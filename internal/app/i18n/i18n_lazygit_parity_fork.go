package i18n

// Strings of the quick "add fork remote" action taken over from Lazygit.
func lazygitParityForkTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Add fork remote": "添加 fork 远程", "Add Fork Remote": "添加 fork 远程",
			"Name the account that owns the fork. The remote takes its name and this repository's address.": "填写拥有该 fork 的账号。远程将以它命名，并沿用本仓库的地址。",
			"Fork owner": "Fork 所有者", "octocat": "octocat"},
		"zh-Hant": {"Add fork remote": "新增 fork 遠端", "Add Fork Remote": "新增 fork 遠端",
			"Name the account that owns the fork. The remote takes its name and this repository's address.": "填寫擁有該 fork 的帳號。遠端將以它命名，並沿用本儲存庫的位址。",
			"Fork owner": "Fork 擁有者", "octocat": "octocat"},
		"ja": {"Add fork remote": "フォークのリモートを追加", "Add Fork Remote": "フォークのリモートを追加",
			"Name the account that owns the fork. The remote takes its name and this repository's address.": "フォークを持つアカウントを入力してください。リモート名はそのアカウント名になり、アドレスはこのリポジトリのものを元にします。",
			"Fork owner": "フォークの所有者", "octocat": "octocat"},
		"es": {"Add fork remote": "Añadir remoto del fork", "Add Fork Remote": "Añadir remoto del fork",
			"Name the account that owns the fork. The remote takes its name and this repository's address.": "Indica la cuenta propietaria del fork. El remoto toma su nombre y la dirección de este repositorio.",
			"Fork owner": "Propietario del fork", "octocat": "octocat"},
		"fr": {"Add fork remote": "Ajouter le dépôt distant du fork", "Add Fork Remote": "Ajouter le dépôt distant du fork",
			"Name the account that owns the fork. The remote takes its name and this repository's address.": "Indiquez le compte propriétaire du fork. Le remote porte son nom et reprend l’adresse de ce dépôt.",
			"Fork owner": "Propriétaire du fork", "octocat": "octocat"},
	}
}

func addLazygitParityForkWords(all catalogSet) {
	for language, additions := range lazygitParityForkTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityForkWords) }
