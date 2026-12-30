package i18n

// The notice shown when the safety journal is turned on.
func safetyWarningTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Safety journal is on": "安全日志已开启",
			"Before most actions the app now saves a recovery point of your working tree, so they can be undone.":                                                                   "现在大多数操作之前，应用都会保存工作区的恢复点，以便撤销这些操作。",
			"In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.": "在大型仓库中，这可能让某些操作变得非常慢，例如检出、合并、删除分支或删除储藏记录。你可以随时再次关闭它。",
			"Turn it off": "关闭",
			"Keep it on":  "保持开启",
		},
		"zh-Hant": {
			"Safety journal is on": "安全日誌已開啟",
			"Before most actions the app now saves a recovery point of your working tree, so they can be undone.":                                                                   "現在大多數操作之前，應用程式都會儲存工作區的復原點，以便復原這些操作。",
			"In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.": "在大型儲存庫中，這可能讓某些操作變得非常慢，例如簽出、合併、刪除分支或刪除儲藏記錄。你可以隨時再次關閉它。",
			"Turn it off": "關閉",
			"Keep it on":  "保持開啟",
		},
		"ja": {
			"Safety journal is on": "安全ジャーナルはオンです",
			"Before most actions the app now saves a recovery point of your working tree, so they can be undone.":                                                                   "ほとんどの操作の前に、作業ツリーのリカバリポイントを保存します。操作を元に戻せるようになります。",
			"In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.": "大きなリポジトリでは、チェックアウト、マージ、ブランチの削除、スタッシュの破棄などが非常に遅くなることがあります。いつでもオフに戻せます。",
			"Turn it off": "オフにする",
			"Keep it on":  "オンのままにする",
		},
		"es": {
			"Safety journal is on": "El diario de seguridad está activado",
			"Before most actions the app now saves a recovery point of your working tree, so they can be undone.":                                                                   "Antes de la mayoría de las acciones, la aplicación guarda ahora un punto de recuperación de tu árbol de trabajo para poder deshacerlas.",
			"In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.": "En un repositorio grande esto puede hacer muy lentas algunas operaciones, como cambiar de rama, fusionar, eliminar una rama o descartar un stash. Puedes desactivarlo de nuevo en cualquier momento.",
			"Turn it off": "Desactivar",
			"Keep it on":  "Mantener activado",
		},
		"fr": {
			"Safety journal is on": "Le journal de sécurité est activé",
			"Before most actions the app now saves a recovery point of your working tree, so they can be undone.":                                                                   "Avant la plupart des actions, l'application enregistre désormais un point de récupération de votre arbre de travail, afin de pouvoir les annuler.",
			"In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.": "Dans un grand dépôt, cela peut ralentir fortement certaines opérations, comme le changement de branche, la fusion, la suppression d'une branche ou la suppression d’un stash. Vous pouvez le désactiver à tout moment.",
			"Turn it off": "Le désactiver",
			"Keep it on":  "Le garder activé",
		},
	}
}

func addSafetyWarningWords(all catalogSet) {
	for language, additions := range safetyWarningTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addSafetyWarningWords) }
