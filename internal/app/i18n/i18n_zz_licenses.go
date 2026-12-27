package i18n

// The licenses of the work of others, shown from Settings.
func addLicensesWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Open source licenses": {
			"开源许可",
			"開放原始碼授權",
			"オープンソースライセンス",
			"Licencias de código abierto",
			"Licences open source",
			"오픈 소스 라이선스",
		},
		"View licenses": {
			"查看许可",
			"檢視授權",
			"ライセンスを表示",
			"Ver licencias",
			"Voir les licences",
			"라이선스 보기",
		},
		"The work of others in lazygitGo, with its licenses": {
			"lazygitGo 中用到的他人作品及其许可证",
			"lazygitGo 中用到的他人作品及其授權條款",
			"lazygitGo に含まれる他の作者の成果物とそのライセンス",
			"El trabajo de otros incluido en lazygitGo, con sus licencias",
			"Le travail d’autrui inclus dans lazygitGo, avec ses licences",
			"lazygitGo에 포함된 다른 이들의 저작물과 라이선스",
		},
	})
}

func init() { register(addLicensesWords) }
