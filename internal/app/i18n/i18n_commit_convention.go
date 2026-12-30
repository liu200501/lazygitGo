package i18n

// The commit form's type chips and summary counter.
func commitConventionTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"CI configuration and pipelines":                             "CI 配置和流水线",
			"Revert an earlier commit":                                   "回退之前的提交",
			"Add, adjust or remove a feature":                            "新增、调整或移除功能",
			"Fix a bug":                                                  "修复缺陷",
			"Restructure code without changing behaviour":                "重构代码，不改变行为",
			"Improve performance":                                        "提升性能",
			"Formatting only, no change in meaning":                      "仅调整格式，不改变含义",
			"Add or correct tests":                                       "新增或修正测试",
			"Build tooling, CI or dependencies":                          "构建工具、CI 或依赖",
			"Documentation only":                                         "仅文档",
			"Miscellaneous upkeep":                                       "杂项维护",
			"Summary says what changed; the description says why.":       "摘要说明改了什么，描述说明为什么改。",
			"Summaries over 72 characters get cut off in most Git tools": "超过 72 个字符的摘要在多数 Git 工具中会被截断",
		},
		"zh-Hant": {
			"CI configuration and pipelines":                             "CI 設定和流水線",
			"Revert an earlier commit":                                   "還原先前的提交",
			"Add, adjust or remove a feature":                            "新增、調整或移除功能",
			"Fix a bug":                                                  "修復缺陷",
			"Restructure code without changing behaviour":                "重構程式碼，不改變行為",
			"Improve performance":                                        "提升效能",
			"Formatting only, no change in meaning":                      "僅調整格式，不改變含義",
			"Add or correct tests":                                       "新增或修正測試",
			"Build tooling, CI or dependencies":                          "建置工具、CI 或相依套件",
			"Documentation only":                                         "僅文件",
			"Miscellaneous upkeep":                                       "雜項維護",
			"Summary says what changed; the description says why.":       "摘要說明改了什麼，描述說明為什麼改。",
			"Summaries over 72 characters get cut off in most Git tools": "超過 72 個字元的摘要在多數 Git 工具中會被截斷",
		},
		"ja": {
			"CI configuration and pipelines":                             "CI の設定とパイプライン",
			"Revert an earlier commit":                                   "以前のコミットを打ち消す",
			"Add, adjust or remove a feature":                            "機能の追加・調整・削除",
			"Fix a bug":                                                  "バグ修正",
			"Restructure code without changing behaviour":                "動作を変えないコードの再構成",
			"Improve performance":                                        "パフォーマンスの改善",
			"Formatting only, no change in meaning":                      "書式のみで意味は変わらない変更",
			"Add or correct tests":                                       "テストの追加・修正",
			"Build tooling, CI or dependencies":                          "ビルドツール、CI、依存関係",
			"Documentation only":                                         "ドキュメントのみ",
			"Miscellaneous upkeep":                                       "その他の保守作業",
			"Summary says what changed; the description says why.":       "概要は何を変えたか、説明はなぜ変えたかを書きます。",
			"Summaries over 72 characters get cut off in most Git tools": "72 文字を超える概要は多くの Git ツールで切り捨てられます",
		},
		"es": {
			"CI configuration and pipelines":                             "Configuración y pipelines de CI",
			"Revert an earlier commit":                                   "Revertir un commit anterior",
			"Add, adjust or remove a feature":                            "Añadir, ajustar o quitar una función",
			"Fix a bug":                                                  "Corregir un error",
			"Restructure code without changing behaviour":                "Reestructurar código sin cambiar el comportamiento",
			"Improve performance":                                        "Mejorar el rendimiento",
			"Formatting only, no change in meaning":                      "Solo formato, sin cambiar el significado",
			"Add or correct tests":                                       "Añadir o corregir pruebas",
			"Build tooling, CI or dependencies":                          "Herramientas de compilación, CI o dependencias",
			"Documentation only":                                         "Solo documentación",
			"Miscellaneous upkeep":                                       "Mantenimiento general",
			"Summary says what changed; the description says why.":       "El resumen dice qué cambió; la descripción dice por qué.",
			"Summaries over 72 characters get cut off in most Git tools": "Los resúmenes de más de 72 caracteres se cortan en la mayoría de herramientas Git",
		},
		"fr": {
			"CI configuration and pipelines":                             "Configuration et pipelines CI",
			"Revert an earlier commit":                                   "Annuler un commit précédent",
			"Add, adjust or remove a feature":                            "Ajouter, ajuster ou retirer une fonctionnalité",
			"Fix a bug":                                                  "Corriger un bogue",
			"Restructure code without changing behaviour":                "Restructurer le code sans changer le comportement",
			"Improve performance":                                        "Améliorer les performances",
			"Formatting only, no change in meaning":                      "Mise en forme uniquement, sans changer le sens",
			"Add or correct tests":                                       "Ajouter ou corriger des tests",
			"Build tooling, CI or dependencies":                          "Outils de build, CI ou dépendances",
			"Documentation only":                                         "Documentation uniquement",
			"Miscellaneous upkeep":                                       "Entretien divers",
			"Summary says what changed; the description says why.":       "Le résumé dit ce qui a changé ; la description dit pourquoi.",
			"Summaries over 72 characters get cut off in most Git tools": "Les résumés de plus de 72 caractères sont tronqués dans la plupart des outils Git",
		},
	}
}

func commitPatternTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Commit format check": "提交格式检查", "Check summaries against this repository's own pattern": "按照此仓库的正则表达式检查提交摘要", "Doesn't match your commit format": "不符合你设定的提交格式", "Warn when a summary does not match this repository's pattern. It never blocks a commit.": "提交摘要不符合此仓库的规则时显示提醒，仍可提交。", "Pattern": "正则", "This is not a valid regular expression.": "这不是有效的正则表达式。", "Your current summary matches.": "当前提交摘要符合规则。", "Your current summary does not match.": "当前提交摘要不符合规则。", "Use Conventional Commits": "使用 Conventional Commits", "Turn off": "关闭", "Apply": "应用"},
		"zh-Hant": {"Commit format check": "提交格式檢查", "Check summaries against this repository's own pattern": "依照此儲存庫的正規表示式檢查提交摘要", "Doesn't match your commit format": "不符合你設定的提交格式", "Warn when a summary does not match this repository's pattern. It never blocks a commit.": "提交摘要不符合此儲存庫的規則時顯示提醒，仍可提交。", "Pattern": "正規表示式", "This is not a valid regular expression.": "這不是有效的正規表示式。", "Your current summary matches.": "目前的提交摘要符合規則。", "Your current summary does not match.": "目前的提交摘要不符合規則。", "Use Conventional Commits": "使用 Conventional Commits", "Turn off": "關閉", "Apply": "套用"},
		"ja":      {"Commit format check": "コミット形式チェック", "Check summaries against this repository's own pattern": "このリポジトリ独自のパターンで概要を確認", "Doesn't match your commit format": "設定したコミット形式に一致しません", "Warn when a summary does not match this repository's pattern. It never blocks a commit.": "概要がこのリポジトリのパターンに一致しない場合に警告します。コミットは妨げません。", "Pattern": "パターン", "This is not a valid regular expression.": "有効な正規表現ではありません。", "Your current summary matches.": "現在のコミットの件名はパターンに一致しています。", "Your current summary does not match.": "現在のコミットの件名はパターンに一致しません。", "Use Conventional Commits": "Conventional Commits を使う", "Turn off": "オフにする", "Apply": "適用"},
		"es":      {"Commit format check": "Comprobación del formato de commit", "Check summaries against this repository's own pattern": "Comprobar los resúmenes con el patrón propio de este repositorio", "Doesn't match your commit format": "No coincide con tu formato de commit", "Warn when a summary does not match this repository's pattern. It never blocks a commit.": "Avisa cuando un resumen no coincide con el patrón de este repositorio. Nunca bloquea un commit.", "Pattern": "Patrón", "This is not a valid regular expression.": "No es una expresión regular válida.", "Your current summary matches.": "El resumen actual coincide.", "Your current summary does not match.": "El resumen actual no coincide.", "Use Conventional Commits": "Usar Conventional Commits", "Turn off": "Desactivar", "Apply": "Aplicar"},
		"fr":      {"Commit format check": "Vérification du format de commit", "Check summaries against this repository's own pattern": "Vérifier les résumés avec le motif propre à ce dépôt", "Doesn't match your commit format": "Ne correspond pas à votre format de commit", "Warn when a summary does not match this repository's pattern. It never blocks a commit.": "Avertit quand un résumé ne correspond pas au motif de ce dépôt. Ne bloque jamais un commit.", "Pattern": "Motif", "This is not a valid regular expression.": "Ce n'est pas une expression régulière valide.", "Your current summary matches.": "Le résumé du commit correspond au motif.", "Your current summary does not match.": "Le résumé du commit ne correspond pas au motif.", "Use Conventional Commits": "Utiliser Conventional Commits", "Turn off": "Désactiver", "Apply": "Appliquer"},
	}
}

func addCommitConventionWords(all catalogSet) {
	for language, additions := range commitPatternTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
	for language, additions := range commitConventionTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addCommitConventionWords) }
