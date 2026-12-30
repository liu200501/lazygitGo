package i18n

// Pull and Push are disabled until the repository has a remote.
func noRemoteTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"This repository has no remote yet. Add one in Remotes first.": "此仓库还没有远程仓库。请先在“远程”中添加。"},
		"zh-Hant": {"This repository has no remote yet. Add one in Remotes first.": "此儲存庫還沒有遠端儲存庫。請先在「遠端」中新增。"},
		"ja":      {"This repository has no remote yet. Add one in Remotes first.": "このリポジトリにはまだリモートがありません。先にリモートで追加してください。"},
		"es":      {"This repository has no remote yet. Add one in Remotes first.": "Este repositorio aún no tiene remoto. Añade uno primero en Remotos."},
		"fr":      {"This repository has no remote yet. Add one in Remotes first.": "Ce dépôt n'a pas encore de dépôt distant. Ajoutez-en un d'abord dans Dépôts distants."},
	}
}

func addNoRemoteWords(all catalogSet) {
	for language, additions := range noRemoteTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addNoRemoteWords) }
