package i18n

// The question asked before the full safety journal is turned on.
func safetyJournalAskTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Before most actions the app would save a recovery point of your working tree, so they can be undone.": "启用后，应用会在大多数操作前保存工作区恢复点，以便撤销操作。", "Not now": "暂不", "Turn it on": "开启"},
		"zh-Hant": {"Before most actions the app would save a recovery point of your working tree, so they can be undone.": "啟用後，應用程式會在大多數操作前儲存工作區復原點，以便復原操作。", "Not now": "暫不", "Turn it on": "開啟"},
		"ja":      {"Before most actions the app would save a recovery point of your working tree, so they can be undone.": "ほとんどの操作の前に、作業ツリーの復元ポイントを保存し、元に戻せるようにします。", "Not now": "今はしない", "Turn it on": "オンにする"},
		"es":      {"Before most actions the app would save a recovery point of your working tree, so they can be undone.": "Antes de la mayoría de las acciones, la aplicación guardaría un punto de recuperación de tu árbol de trabajo, para poder deshacerlas.", "Not now": "Ahora no", "Turn it on": "Activar"},
		"fr":      {"Before most actions the app would save a recovery point of your working tree, so they can be undone.": "Avant la plupart des actions, l'application enregistrerait un point de récupération de votre arbre de travail, pour pouvoir les annuler.", "Not now": "Pas maintenant", "Turn it on": "Activer"},
	}
}

func addSafetyJournalAskWords(all catalogSet) {
	for language, additions := range safetyJournalAskTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addSafetyJournalAskWords) }
