package i18n

// The jj menu's author setting.
func jjAuthorTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Set author": "设置作者", "Email": "邮箱", "Save": "保存", "jj has its own author, apart from Git's. It is saved in your jj user settings and applies to every jj repository.": "jj 有自己的作者信息，与 Git 的分开。它会保存到你的 jj 用户设置，对所有 jj 仓库生效。"},
		"zh-Hant": {"Set author": "設定作者", "Email": "電子郵件", "Save": "儲存", "jj has its own author, apart from Git's. It is saved in your jj user settings and applies to every jj repository.": "jj 有自己的作者資訊，與 Git 的分開。它會儲存到你的 jj 使用者設定，對所有 jj 儲存庫生效。"},
		"ja":      {"Set author": "作成者を設定", "Email": "メール", "Save": "保存", "jj has its own author, apart from Git's. It is saved in your jj user settings and applies to every jj repository.": "jj には Git とは別の作成者情報があります。jj のユーザー設定に保存され、すべての jj リポジトリに適用されます。"},
		"ko":      {"Set author": "작성자 설정", "Email": "이메일", "Save": "저장", "jj has its own author, apart from Git's. It is saved in your jj user settings and applies to every jj repository.": "jj는 Git과 별개의 작성자 정보를 가집니다. jj 사용자 설정에 저장되며 모든 jj 저장소에 적용됩니다."},
		"es":      {"Set author": "Definir autor", "Email": "Correo", "Save": "Guardar", "jj has its own author, apart from Git's. It is saved in your jj user settings and applies to every jj repository.": "jj tiene su propio autor, aparte del de Git. Se guarda en tu configuración de usuario de jj y vale para todos los repositorios jj."},
		"fr":      {"Set author": "Définir l’auteur", "Email": "E-mail", "Save": "Enregistrer", "jj has its own author, apart from Git's. It is saved in your jj user settings and applies to every jj repository.": "jj a son propre auteur, distinct de celui de Git. Il est enregistré dans vos réglages utilisateur jj et vaut pour tous les dépôts jj."},
	}
}

func addJjAuthorWords(all catalogSet) {
	for language, additions := range jjAuthorTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, ok := catalog[english]; !ok {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addJjAuthorWords) }
