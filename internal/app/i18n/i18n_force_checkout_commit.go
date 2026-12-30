package i18n

// The commit menu's force checkout.
func forceCheckoutCommitTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Force checkout to this commit": "强制检出到此提交", "Check out %s in detached HEAD mode and discard what is in the way?": "以游离 HEAD 方式检出 %s，并丢弃挡路的改动？", "You have %d changed files that may be lost.": "你有 %d 个已更改的文件可能会丢失。", "Changes to tracked files are overwritten and cannot be recovered. Untracked files stay. HEAD ends up detached.": "已跟踪文件的改动会被覆盖且无法恢复，未跟踪文件保留。完成后 HEAD 处于游离状态。", "Force checked out %s": "已强制检出 %s"},
		"zh-Hant": {"Force checkout to this commit": "強制簽出到此提交", "Check out %s in detached HEAD mode and discard what is in the way?": "以分離 HEAD 方式簽出 %s，並捨棄擋路的變更？", "You have %d changed files that may be lost.": "你有 %d 個已變更的檔案可能會遺失。", "Changes to tracked files are overwritten and cannot be recovered. Untracked files stay. HEAD ends up detached.": "已追蹤檔案的變更會被覆寫且無法復原，未追蹤檔案保留。完成後 HEAD 處於分離狀態。", "Force checked out %s": "已強制簽出 %s"},
		"ja":      {"Force checkout to this commit": "このコミットを強制チェックアウト", "Check out %s in detached HEAD mode and discard what is in the way?": "%s を HEAD 分離状態でチェックアウトし、邪魔な変更を破棄しますか？", "You have %d changed files that may be lost.": "変更された %d 個のファイルが失われる可能性があります。", "Changes to tracked files are overwritten and cannot be recovered. Untracked files stay. HEAD ends up detached.": "追跡中ファイルの変更は上書きされ、元に戻せません。未追跡ファイルは残ります。完了後、HEAD は分離状態になります。", "Force checked out %s": "%s を強制チェックアウトしました"},
		"ko":      {"Force checkout to this commit": "이 커밋으로 강제 체크아웃", "Check out %s in detached HEAD mode and discard what is in the way?": "%s을(를) 분리된 HEAD로 체크아웃하고 방해되는 변경을 버릴까요?", "You have %d changed files that may be lost.": "변경된 파일 %d개가 사라질 수 있습니다.", "Changes to tracked files are overwritten and cannot be recovered. Untracked files stay. HEAD ends up detached.": "추적 중인 파일의 변경은 덮어쓰이며 복구할 수 없습니다. 추적하지 않는 파일은 그대로 남습니다. 완료 후 HEAD는 분리됩니다.", "Force checked out %s": "%s을(를) 강제 체크아웃했습니다"},
		"es":      {"Force checkout to this commit": "Forzar cambio a este commit", "Check out %s in detached HEAD mode and discard what is in the way?": "¿Cambiar a %s con HEAD desacoplado y descartar lo que estorbe?", "You have %d changed files that may be lost.": "Tienes %d archivos modificados que podrían perderse.", "Changes to tracked files are overwritten and cannot be recovered. Untracked files stay. HEAD ends up detached.": "Los cambios en archivos rastreados se sobrescriben y no se pueden recuperar. Los archivos sin rastrear se conservan. HEAD queda desacoplado.", "Force checked out %s": "Cambio forzado a %s"},
		"fr":      {"Force checkout to this commit": "Forcer le checkout de ce commit", "Check out %s in detached HEAD mode and discard what is in the way?": "Basculer sur %s en HEAD détaché et écarter ce qui gêne ?", "You have %d changed files that may be lost.": "Vous avez %d fichiers modifiés qui peuvent être perdus.", "Changes to tracked files are overwritten and cannot be recovered. Untracked files stay. HEAD ends up detached.": "Les modifications des fichiers suivis sont écrasées et irrécupérables. Les fichiers non suivis restent. HEAD finit détaché.", "Force checked out %s": "Checkout forcé de %s effectué"},
	}
}

func addForceCheckoutCommitWords(all catalogSet) {
	for language, additions := range forceCheckoutCommitTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, ok := catalog[english]; !ok {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addForceCheckoutCommitWords) }
