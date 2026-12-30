package i18n

// Sync recovery copy turns a rejected push or diverged pull into an actionable next step.
func syncTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Pull first, then push": "先拉取，再推送",
			"The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again.": "远程分支包含本地没有的更改。请先拉取并解决所有冲突，然后再次推送。",
			"Pull now":           "立即拉取",
			"Choose how to pull": "选择拉取方式",
			"Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip.": "本地分支和远程分支已分叉。合并会保留双方历史；变基会将本地提交重新应用到远程分支的最新提交之上。",
			"Pull with merge":  "通过合并拉取",
			"Pull with rebase": "通过变基拉取",
			"Fetch the upstream branch and merge it into the current branch. This creates a merge commit when needed, and conflicts may require resolution. It does not change your Git configuration.":       "获取上游分支并将其合并到当前分支。必要时会创建合并提交，并可能需要解决冲突。此操作不会更改你的 Git 配置。",
			"Fetch the upstream branch and replay your local commits onto its tip. This rewrites your local commit history, and conflicts may require resolution. It does not change your Git configuration.": "获取上游分支，并将本地提交重新应用到其最新提交之上。这会重写本地提交历史，并可能需要解决冲突。此操作不会更改你的 Git 配置。",
		},
		"zh-Hant": {
			"Pull first, then push": "先拉取，再推送",
			"The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again.": "遠端分支包含本機沒有的更改。請先拉取並解決所有衝突，然後再次推送。",
			"Pull now":           "立即拉取",
			"Choose how to pull": "選擇拉取方式",
			"Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip.": "本機分支和遠端分支已分叉。合併會保留雙方歷史；rebase 會將本機提交重新套用到遠端分支的最新提交之上。",
			"Pull with merge":  "透過合併拉取",
			"Pull with rebase": "透過 rebase 拉取",
			"Fetch the upstream branch and merge it into the current branch. This creates a merge commit when needed, and conflicts may require resolution. It does not change your Git configuration.":       "擷取上游分支並將其合併到目前分支。必要時會建立合併提交，且可能需要解決衝突。此操作不會變更你的 Git 設定。",
			"Fetch the upstream branch and replay your local commits onto its tip. This rewrites your local commit history, and conflicts may require resolution. It does not change your Git configuration.": "擷取上游分支，並將本機提交重新套用到其最新提交之上。這會重寫本機提交歷史，且可能需要解決衝突。此操作不會變更你的 Git 設定。",
		},
		"ja": {
			"Pull first, then push": "プルしてからプッシュしてください",
			"The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again.": "リモートブランチにローカルにない変更があります。プルして競合を解決してから、もう一度プッシュしてください。",
			"Pull now":           "今すぐプル",
			"Choose how to pull": "プル方法を選択",
			"Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip.": "ローカルブランチとリモートブランチが分岐しています。マージは両方の履歴を保持し、リベースはローカルコミットをリモートの最新コミットに再適用します。",
			"Pull with merge":  "マージでプル",
			"Pull with rebase": "リベースでプル",
			"Fetch the upstream branch and merge it into the current branch. This creates a merge commit when needed, and conflicts may require resolution. It does not change your Git configuration.":       "上流ブランチをフェッチして現在のブランチにマージします。必要に応じてマージコミットを作成し、競合の解決が必要な場合があります。Git 設定は変更しません。",
			"Fetch the upstream branch and replay your local commits onto its tip. This rewrites your local commit history, and conflicts may require resolution. It does not change your Git configuration.": "上流ブランチをフェッチし、その最新コミットにローカルコミットを再適用します。ローカルのコミット履歴が書き換わり、競合の解決が必要な場合があります。Git 設定は変更しません。",
		},
		"es": {
			"Pull first, then push": "Haz pull antes de volver a hacer push",
			"The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again.": "La rama remota tiene cambios que no están en tu copia local. Haz pull, resuelve los conflictos y vuelve a hacer push.",
			"Pull now":           "Hacer pull ahora",
			"Choose how to pull": "Elige cómo hacer pull",
			"Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip.": "Tus ramas local y remota han divergido. La fusión conserva ambos historiales; el rebase vuelve a aplicar tus commits locales sobre el último commit de la rama remota.",
			"Pull with merge":  "Hacer pull con fusión",
			"Pull with rebase": "Hacer pull con rebase",
			"Fetch the upstream branch and merge it into the current branch. This creates a merge commit when needed, and conflicts may require resolution. It does not change your Git configuration.":       "Hace fetch de la rama upstream y la fusiona en la rama actual. La operación crea un commit de fusión cuando hace falta, y pueden surgir conflictos que tendrás que resolver. No cambia tu configuración de Git.",
			"Fetch the upstream branch and replay your local commits onto its tip. This rewrites your local commit history, and conflicts may require resolution. It does not change your Git configuration.": "Hace fetch de la rama upstream y vuelve a aplicar tus commits locales sobre su último commit. Esta operación reescribe tu historial de commits local, y pueden surgir conflictos que tendrás que resolver. No cambia tu configuración de Git.",
		},
		"fr": {
			"Pull first, then push": "Tirez d’abord, puis poussez",
			"The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again.": "La branche distante contient des modifications absentes de votre copie locale. Effectuez un pull, résolvez les éventuels conflits, puis réessayez de pousser vos commits.",
			"Pull now":           "Tirer maintenant",
			"Choose how to pull": "Choisir la méthode de pull",
			"Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip.": "Vos branches locale et distante ont divergé. La fusion conserve les deux historiques ; le rebase réapplique vos commits locaux sur le dernier commit de la branche distante.",
			"Pull with merge":  "Tirer avec fusion",
			"Pull with rebase": "Tirer avec rebase",
			"Fetch the upstream branch and merge it into the current branch. This creates a merge commit when needed, and conflicts may require resolution. It does not change your Git configuration.":       "Récupère la branche amont et la fusionne dans la branche actuelle. Un commit de fusion est créé si nécessaire ; vous devrez peut-être aussi résoudre des conflits. Cette opération ne modifie pas votre configuration Git.",
			"Fetch the upstream branch and replay your local commits onto its tip. This rewrites your local commit history, and conflicts may require resolution. It does not change your Git configuration.": "Récupère la branche amont et réapplique vos commits locaux sur son dernier commit. Cette opération réécrit votre historique de commits local et vous devrez peut-être résoudre des conflits. Elle ne modifie pas votre configuration Git.",
		},
	}
}

func addSyncWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range syncTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addSyncWords) }
