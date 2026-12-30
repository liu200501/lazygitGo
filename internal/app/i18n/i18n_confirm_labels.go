package i18n

// The short words on confirming buttons.
func confirmLabelTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Post": "发布", "Reword": "改写", "Trust": "信任", "Resume": "继续", "Clear & remove": "清除并移除", "Stop & clear": "停止并清除", "Disable": "停用", "Initialize": "初始化", "Set up": "设置", "Repair": "修复"},
		"zh-Hant": {"Post": "發布", "Reword": "改寫", "Trust": "信任", "Resume": "繼續", "Clear & remove": "清除並移除", "Stop & clear": "停止並清除", "Disable": "停用", "Initialize": "初始化", "Set up": "設定", "Repair": "修復", "Rebase": "重定基底"},
		"ja":      {"Post": "投稿", "Reword": "メッセージ変更", "Trust": "信頼", "Resume": "再開", "Clear & remove": "消去して削除", "Stop & clear": "停止して消去", "Disable": "無効にする", "Initialize": "初期化", "Set up": "設定", "Repair": "修復"},
		"ko":      {"Post": "게시", "Reword": "메시지 수정", "Trust": "신뢰", "Resume": "재개", "Clear & remove": "지우고 제거", "Stop & clear": "중지 후 지우기", "Disable": "사용 안 함", "Initialize": "초기화", "Set up": "설정", "Repair": "복구"},
		"es":      {"Post": "Publicar", "Stash": "Guardar", "Reword": "Reformular", "Trust": "Confiar", "Resume": "Reanudar", "Clear & remove": "Borrar y quitar", "Stop & clear": "Detener y borrar", "Disable": "Desactivar", "Squash": "Combinar", "Initialize": "Inicializar", "Set up": "Configurar", "Repair": "Reparar"},
		"fr":      {"Post": "Publier", "Stash": "Remiser", "Reword": "Reformuler", "Trust": "Faire confiance", "Resume": "Reprendre", "Clear & remove": "Effacer et retirer", "Stop & clear": "Arrêter et effacer", "Disable": "Désactiver", "Squash": "Fusionner", "Initialize": "Initialiser", "Set up": "Configurer", "Repair": "Réparer"},
	}
}

func addConfirmLabelsWords(all catalogSet) {
	for language, additions := range confirmLabelTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, ok := catalog[english]; !ok {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addConfirmLabelsWords) }
