package i18n

// Strings of the submodule actions added from Lazygit: editing a submodule's
// URL and deinitializing one or all of them.
func lazygitParitySubmoduleTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Edit URL": "编辑 URL", "Deinitialize": "取消初始化", "Deinitialize all submodules": "取消初始化所有子模块",
			"Deinitialize all submodules?": "取消初始化所有子模块？", "Deinitialized all submodules": "已取消初始化所有子模块",
			"Deinitialize submodule %s?": "取消初始化子模块 %s？", "Deinitialized submodule %s": "已取消初始化子模块 %s",
			"The checkout is emptied and changes in it that were never committed are lost. The submodule stays configured and can be initialized again.": "检出目录会被清空，其中从未提交的更改将丢失。子模块的配置保留，之后可再次初始化。",
			"Edit Submodule URL": "编辑子模块 URL", "Point this submodule at another address.": "让此子模块指向另一个地址。",
			"Save URL": "保存 URL", "Updated submodule URL": "已更新子模块 URL",
		},
		"zh-Hant": {
			"Edit URL": "編輯 URL", "Deinitialize": "取消初始化", "Deinitialize all submodules": "取消初始化所有子模組",
			"Deinitialize all submodules?": "取消初始化所有子模組？", "Deinitialized all submodules": "已取消初始化所有子模組",
			"Deinitialize submodule %s?": "取消初始化子模組 %s？", "Deinitialized submodule %s": "已取消初始化子模組 %s",
			"The checkout is emptied and changes in it that were never committed are lost. The submodule stays configured and can be initialized again.": "簽出目錄會被清空，其中從未提交的變更將遺失。子模組的設定保留，之後可再次初始化。",
			"Edit Submodule URL": "編輯子模組 URL", "Point this submodule at another address.": "讓此子模組指向另一個位址。",
			"Save URL": "儲存 URL", "Updated submodule URL": "已更新子模組 URL",
		},
		"ja": {
			"Edit URL": "URL を編集", "Deinitialize": "初期化を解除", "Deinitialize all submodules": "すべてのサブモジュールの初期化を解除",
			"Deinitialize all submodules?": "すべてのサブモジュールの初期化を解除しますか？", "Deinitialized all submodules": "すべてのサブモジュールの初期化を解除しました",
			"Deinitialize submodule %s?": "サブモジュール %s の初期化を解除しますか？", "Deinitialized submodule %s": "サブモジュール %s の初期化を解除しました",
			"The checkout is emptied and changes in it that were never committed are lost. The submodule stays configured and can be initialized again.": "チェックアウトは空になり、コミットしていない変更は失われます。サブモジュールの設定は残り、あとで再び初期化できます。",
			"Edit Submodule URL": "サブモジュールの URL を編集", "Point this submodule at another address.": "このサブモジュールの参照先を別のアドレスに変えます。",
			"Save URL": "URL を保存", "Updated submodule URL": "サブモジュールの URL を更新しました",
		},
		"es": {
			"Edit URL": "Editar URL", "Deinitialize": "Desinicializar", "Deinitialize all submodules": "Desinicializar todos los submódulos",
			"Deinitialize all submodules?": "¿Desinicializar todos los submódulos?", "Deinitialized all submodules": "Todos los submódulos desinicializados",
			"Deinitialize submodule %s?": "¿Desinicializar el submódulo %s?", "Deinitialized submodule %s": "Submódulo %s desinicializado",
			"The checkout is emptied and changes in it that were never committed are lost. The submodule stays configured and can be initialized again.": "Se vacía la copia de trabajo y se pierden los cambios que nunca se confirmaron. El submódulo sigue configurado y se puede inicializar de nuevo.",
			"Edit Submodule URL": "Editar la URL del submódulo", "Point this submodule at another address.": "Apunta este submódulo a otra dirección.",
			"Save URL": "Guardar URL", "Updated submodule URL": "URL del submódulo actualizada",
		},
		"fr": {
			"Edit URL": "Modifier l’URL", "Deinitialize": "Désinitialiser", "Deinitialize all submodules": "Désinitialiser tous les sous-modules",
			"Deinitialize all submodules?": "Désinitialiser tous les sous-modules ?", "Deinitialized all submodules": "Tous les sous-modules désinitialisés",
			"Deinitialize submodule %s?": "Désinitialiser le sous-module %s ?", "Deinitialized submodule %s": "Sous-module %s désinitialisé",
			"The checkout is emptied and changes in it that were never committed are lost. The submodule stays configured and can be initialized again.": "Le répertoire extrait est vidé et les changements jamais validés sont perdus. Le sous-module reste configuré et peut être réinitialisé.",
			"Edit Submodule URL": "Modifier l’URL du sous-module", "Point this submodule at another address.": "Fait pointer ce sous-module vers une autre adresse.",
			"Save URL": "Enregistrer l’URL", "Updated submodule URL": "URL du sous-module mise à jour",
		},
	}
}

func addLazygitParitySubmoduleWords(all catalogSet) {
	for language, additions := range lazygitParitySubmoduleTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParitySubmoduleWords) }
