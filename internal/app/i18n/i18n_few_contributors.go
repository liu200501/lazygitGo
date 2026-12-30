package i18n

// The Contributors card with one to three people.
func addFewContributorsWords(all catalogSet) {
	languages := []string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"}
	for key, texts := range map[string][]string{
		"contributor was active": {"位活跃贡献者", "位活躍貢獻者", "人が活動", "명의 기여자가 활동함", "colaborador activo", "contributeur actif"},
		"of 1 contributor was active": {"位活跃贡献者（共 1 位）", "位活躍貢獻者（共 1 位）", "人が活動（全 1 人）",
			"/ 전체 1명의 기여자가 활동함", "activo de 1 colaborador", "actif sur 1 contributeur"},
		"of %d contributors was active": {"位活跃贡献者（共 %d 位）", "位活躍貢獻者（共 %d 位）", "人が活動（全 %d 人）",
			"/ 전체 %d명의 기여자가 활동함", "activo de %d colaboradores", "actif sur %d contributeurs"},
		"Only contributor in this period": {"本期唯一贡献者", "本期唯一貢獻者", "この期間の唯一の貢献者",
			"이 기간의 유일한 기여자", "Único colaborador del periodo", "Seul contributeur de la période"},
		"Most active · %d people": {"最活跃 · %d 人", "最活躍 · %d 人", "最も活発 · %d 人",
			"가장 활발 · %d명", "Más activos · %d personas", "Les plus actifs · %d personnes"},
		"%s of the period's commits": {"占本期提交的 %s", "占本期提交的 %s", "期間内のコミットの %s",
			"기간 커밋의 %s", "%s de los commits del periodo", "%s des commits de la période"},
		"latest %s commits read": {"只读取了最新 %s 个提交", "只讀取了最新 %s 個提交", "最新の %s コミットのみ読み込み",
			"최신 커밋 %s개만 읽음", "solo los últimos %s commits", "seuls les %s derniers commits"},
		"reading the rest of the history…": {"正在读取其余历史…", "正在讀取其餘歷史…", "残りの履歴を読み込み中…",
			"나머지 기록을 읽는 중…", "leyendo el resto del historial…", "lecture du reste de l’historique…"},
		"Active days": {"活跃天数", "活躍天數", "活動日数", "활동 일수", "Días activos", "Jours actifs"},
		"Commits per active day": {"每活跃日提交", "每活躍日提交", "活動日あたりのコミット",
			"활동일당 커밋", "Commits por día activo", "Commits par jour actif"},
		"Active %d days":    {"活跃 %d 天", "活躍 %d 天", "%d 日活動", "%d일 활동", "%d días activos", "%d jours actifs"},
		"Active %d/%d days": {"活跃 %d/%d 天", "活躍 %d/%d 天", "%d/%d 日活動", "%d/%d일 활동", "%d/%d días activos", "%d/%d jours actifs"},
		"Active 1 day":      {"活跃 1 天", "活躍 1 天", "1 日活動", "1일 활동", "1 día activo", "1 jour actif"},
	} {
		for i, language := range languages {
			all[language][key] = texts[i]
		}
	}
}

func init() { register(addFewContributorsWords) }
