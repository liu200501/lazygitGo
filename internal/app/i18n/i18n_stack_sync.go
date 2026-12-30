package i18n

// Stack sync copy names the exact Git operation and keeps publication
// limitations explicit in every supported language.
func stackSyncTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"ff": "快进", "remote rewritten": "远程历史已重写", "local ahead only": "仅本地领先", "up-to-date": "已是最新", "diverged": "已分叉", "no upstream": "无上游", "upstream missing": "找不到上游分支",
			"CAS update-ref → %s": "通过 CAS update-ref 更新到 %s", "Real merge --ff-only → %s": "执行 merge --ff-only 到 %s", "Real merge → %s": "执行 merge 到 %s", "Real rebase onto %s from %s": "执行 rebase：目标 %s，起点 %s", "Skip local update": "跳过本地更新", "Publish with preview-OID lease": "仅当远程 OID 与预览时一致时才推送", "No local change": "本地无需更改",
			"%s → %s": "%s → %s", "parent %s": "父分支 %s", "ahead %d · behind %d": "领先 %d · 落后 %d", "upstream %s/%s · %s": "上游 %s/%s · %s", "worktree %s%s": "工作树 %s%s", " · live %s": " · 进行中：%s",
			"rebase.updateRefs enabled: Git's real TODO owns matching refs; the CAS batch will not update them again.": "已启用 rebase.updateRefs。Git 会在变基时更新操作列表中对应的引用，CAS 批处理不会重复更新。",
			"Base %s · %s": "基线 %s · %s", "Current %s · plan %s": "当前 %s · 计划 %s", "Excluded %d branch%s already merged into %s.": "已排除 %d 个分支%s（均已合并到 %s）。",
			"rebase.updateRefs is enabled. Refs actually listed in Git's generated TODO will be reported as rebase-driven.": "已启用 rebase.updateRefs。Git 生成的操作列表中列出的引用会标记为由变基更新。",
			"No unmerged local branches need review.": "没有需要审查的未合并本地分支。", "Local branch results": "本地分支结果", " · %s → %s": " · %s → %s", "skipped": "已跳过", "Driven by Git's actual rebase TODO: %s": "由实际生成的 rebase TODO 更新：%s",
			"Remote publication · independent, not transactional": "远程发布 · 各自独立，非事务操作", "%d/%d published": "已发布 %d/%d", "Published": "已发布", "Failed": "失败", "%s · %s → %s/%s · %s": "%s · %s → %s/%s · %s",
			"force-with-lease expected remote %s": "force-with-lease 预期的远程 OID：%s", "Each remote branch was attempted independently. A failure does not roll back another remote or any local update.": "各远程分支均独立执行。某个分支失败不会回滚其他远程分支或任何本地更新。",
			"Sync stack": "同步分支栈", "Review the frozen Git operation for every branch.": "查看每个分支已锁定的 Git 操作。", "Close stack sync": "关闭分支栈同步", "Publish changed branches": "发布已更改的分支", "Divergence strategy": "分叉处理策略",
			"Every publish uses force-with-lease bound to that preview's remote OID. Pushes are independent, not a remote transaction.": "每次发布都使用绑定预览远程 OID 的 force-with-lease。推送相互独立，不构成远程事务。",
			"Building a fresh stack sync plan": "正在生成新的分支栈同步计划", "Reading live refs, topology, upstreams, worktrees, and operations…": "正在读取当前引用、分支拓扑、上游分支、工作树和操作状态…",
			"Stack sync results": "分支栈同步结果", "Stack sync finished with %d publication failure%s": "分支栈同步完成，%d 项%s发布失败", "Provide a fresh plan to review stack synchronization.": "请生成新计划以审查分支栈同步。", "Refresh plan": "刷新计划", "New plan": "新建计划", "Apply plan": "应用计划",
			"Preview frozen per-branch updates and preview-OID-leased publishes": "预览各分支已锁定的更新，以及仅在远程与预览一致时才执行的发布",
		},
		"zh-Hant": {
			"ff": "快轉", "remote rewritten": "遠端歷史已重寫", "local ahead only": "僅本機領先", "up-to-date": "已是最新", "diverged": "已分叉", "no upstream": "無上游", "upstream missing": "找不到上游分支",
			"CAS update-ref → %s": "透過 CAS update-ref 更新到 %s", "Real merge --ff-only → %s": "執行 merge --ff-only 到 %s", "Real merge → %s": "執行 merge 到 %s", "Real rebase onto %s from %s": "執行 rebase：目標 %s，起點 %s", "Skip local update": "略過本機更新", "Publish with preview-OID lease": "僅在遠端 OID 與預覽時一致時推送", "No local change": "本機無需變更",
			"%s → %s": "%s → %s", "parent %s": "父分支 %s", "ahead %d · behind %d": "領先 %d · 落後 %d", "upstream %s/%s · %s": "上游 %s/%s · %s", "worktree %s%s": "工作樹 %s%s", " · live %s": " · 進行中：%s",
			"rebase.updateRefs enabled: Git's real TODO owns matching refs; the CAS batch will not update them again.": "已啟用 rebase.updateRefs。Git 會在 rebase 時更新操作清單中對應的參照，CAS 批次作業不會重複更新。",
			"Base %s · %s": "基線 %s · %s", "Current %s · plan %s": "目前 %s · 計畫 %s", "Excluded %d branch%s already merged into %s.": "已排除 %d 個分支%s（均已合併到 %s）。",
			"rebase.updateRefs is enabled. Refs actually listed in Git's generated TODO will be reported as rebase-driven.": "已啟用 rebase.updateRefs。Git 產生的操作清單中列出的參照會標示為由 rebase 更新。",
			"No unmerged local branches need review.": "沒有需要審查的未合併本機分支。", "Local branch results": "本機分支結果", " · %s → %s": " · %s → %s", "skipped": "已略過", "Driven by Git's actual rebase TODO: %s": "由實際產生的 rebase TODO 更新：%s",
			"Remote publication · independent, not transactional": "遠端發布 · 各自獨立，非交易操作", "%d/%d published": "已發布 %d/%d", "Published": "已發布", "Failed": "失敗", "%s · %s → %s/%s · %s": "%s · %s → %s/%s · %s",
			"force-with-lease expected remote %s": "force-with-lease 預期的遠端 OID：%s", "Each remote branch was attempted independently. A failure does not roll back another remote or any local update.": "各遠端分支均獨立執行。某個分支失敗不會復原其他遠端分支或任何本機更新。",
			"Sync stack": "同步堆疊", "Review the frozen Git operation for every branch.": "查看每個分支已鎖定的 Git 操作。", "Close stack sync": "關閉堆疊同步", "Publish changed branches": "發布已變更的分支", "Divergence strategy": "分叉處理策略",
			"Every publish uses force-with-lease bound to that preview's remote OID. Pushes are independent, not a remote transaction.": "每次發布都使用綁定預覽遠端 OID 的 force-with-lease。推送相互獨立，不構成遠端交易。",
			"Building a fresh stack sync plan": "正在產生新的堆疊同步計畫", "Reading live refs, topology, upstreams, worktrees, and operations…": "正在讀取目前的參照、分支拓撲、上游分支、工作樹和操作狀態…",
			"Stack sync results": "堆疊同步結果", "Stack sync finished with %d publication failure%s": "堆疊同步完成，發布失敗 %d 項%s", "Provide a fresh plan to review stack synchronization.": "請產生新計畫以審查堆疊同步。", "Refresh plan": "重新整理計畫", "New plan": "新增計畫", "Apply plan": "套用計畫",
			"Preview frozen per-branch updates and preview-OID-leased publishes": "預覽各分支已鎖定的更新，以及僅在遠端與預覽一致時才執行的發布",
		},
		"ja": {
			"ff": "fast-forward", "remote rewritten": "リモート履歴は書き換え済み", "local ahead only": "ローカルのみ先行", "up-to-date": "最新", "diverged": "分岐", "no upstream": "上流なし", "upstream missing": "上流ブランチが見つかりません",
			"CAS update-ref → %s": "CAS update-ref で %s へ更新", "Real merge --ff-only → %s": "実際に merge --ff-only を実行 → %s", "Real merge → %s": "実際に merge を実行 → %s", "Real rebase onto %s from %s": "実際にリベースを実行：対象 %s、起点 %s", "Skip local update": "ローカル更新をスキップ", "Publish with preview-OID lease": "リモートの OID がプレビュー時と一致する場合のみプッシュ", "No local change": "ローカル変更なし",
			"%s → %s": "%s → %s", "parent %s": "親 %s", "ahead %d · behind %d": "先行 %d · 遅れ %d", "upstream %s/%s · %s": "上流 %s/%s · %s", "worktree %s%s": "ワークツリー %s%s", " · live %s": " · 実行中 %s",
			"rebase.updateRefs enabled: Git's real TODO owns matching refs; the CAS batch will not update them again.": "rebase.updateRefs が有効です。Git が生成した実際の TODO が対象 ref を更新するため、CAS バッチでは再更新しません。",
			"Base %s · %s": "ベース %s · %s", "Current %s · plan %s": "現在 %s · プラン %s", "Excluded %d branch%s already merged into %s.": "%d 個のブランチ%sを除外しました（すべて %s にマージ済み）。",
			"rebase.updateRefs is enabled. Refs actually listed in Git's generated TODO will be reported as rebase-driven.": "rebase.updateRefs が有効です。Git が生成した実際の TODO にある ref はリベースによる更新として表示されます。",
			"No unmerged local branches need review.": "確認が必要な未マージのローカルブランチはありません。", "Local branch results": "ローカルブランチの結果", " · %s → %s": " · %s → %s", "skipped": "スキップ済み", "Driven by Git's actual rebase TODO: %s": "実際のリベース TODO による更新: %s",
			"Remote publication · independent, not transactional": "リモート公開 · 独立実行・非トランザクション", "%d/%d published": "%d/%d を公開", "Published": "公開済み", "Failed": "失敗", "%s · %s → %s/%s · %s": "%s · %s → %s/%s · %s",
			"force-with-lease expected remote %s": "force-with-lease で想定するリモート OID: %s", "Each remote branch was attempted independently. A failure does not roll back another remote or any local update.": "各リモートブランチは独立して処理されます。失敗しても他のリモートやローカル更新はロールバックされません。",
			"Sync stack": "スタックを同期", "Review the frozen Git operation for every branch.": "ブランチごとの確定済み Git 操作を確認します。", "Close stack sync": "スタック同期を閉じる", "Publish changed branches": "変更のあるブランチを公開", "Divergence strategy": "分岐の処理方法",
			"Every publish uses force-with-lease bound to that preview's remote OID. Pushes are independent, not a remote transaction.": "公開時には、そのプレビューのリモート OID に紐付いた force-with-lease を使用します。各プッシュは独立して実行され、リモート側のトランザクションにはなりません。",
			"Building a fresh stack sync plan": "新しいスタック同期プランを作成中", "Reading live refs, topology, upstreams, worktrees, and operations…": "最新の ref、トポロジー、上流、ワークツリー、操作を読み込み中…",
			"Stack sync results": "スタック同期の結果", "Stack sync finished with %d publication failure%s": "スタック同期が完了し、公開失敗は %d 件%sです", "Provide a fresh plan to review stack synchronization.": "新しいプランを生成してスタック同期を確認してください。", "Refresh plan": "プランを更新", "New plan": "新しいプラン", "Apply plan": "プランを適用",
			"Preview frozen per-branch updates and preview-OID-leased publishes": "確定済みのブランチ別更新とプレビュー OID リース付き公開をプレビュー",
		},
		"es": {
			"ff": "avance rápido", "remote rewritten": "historial remoto reescrito", "local ahead only": "solo la rama local va por delante", "up-to-date": "al día", "diverged": "ha divergido", "no upstream": "sin upstream", "upstream missing": "upstream ausente",
			"CAS update-ref → %s": "CAS update-ref hacia %s", "Real merge --ff-only → %s": "Ejecutar merge --ff-only → %s", "Real merge → %s": "Ejecutar merge → %s", "Real rebase onto %s from %s": "Ejecutar rebase: destino %s, origen %s", "Skip local update": "Omitir actualización local", "Publish with preview-OID lease": "Publicar solo si el OID remoto coincide con el de la vista previa", "No local change": "Sin cambios locales",
			"%s → %s": "%s → %s", "parent %s": "rama padre %s", "ahead %d · behind %d": "%d por delante · %d por detrás", "upstream %s/%s · %s": "upstream %s/%s · %s", "worktree %s%s": "worktree %s%s", " · live %s": " · %s en curso",
			"rebase.updateRefs enabled: Git's real TODO owns matching refs; the CAS batch will not update them again.": "rebase.updateRefs está activado. Git actualiza las referencias incluidas en su lista de operaciones de rebase y el lote CAS no las vuelve a actualizar.",
			"Base %s · %s": "Base %s · %s", "Current %s · plan %s": "Actual %s · plan %s", "Excluded %d branch%s already merged into %s.": "Exclusión de %d rama%s con historial ya integrado en %s.",
			"rebase.updateRefs is enabled. Refs actually listed in Git's generated TODO will be reported as rebase-driven.": "rebase.updateRefs está activado. Las referencias incluidas en la lista de operaciones generada por Git se mostrarán como actualizadas por el rebase.",
			"No unmerged local branches need review.": "No hay ramas locales sin fusionar que revisar.", "Local branch results": "Resultados de ramas locales", " · %s → %s": " · %s → %s", "skipped": "omitida", "Driven by Git's actual rebase TODO: %s": "Actualización indicada por el TODO real de rebase: %s",
			"Remote publication · independent, not transactional": "Publicación remota · independiente, no transaccional", "%d/%d published": "%d/%d publicadas", "Published": "Publicada", "Failed": "Error", "%s · %s → %s/%s · %s": "%s · %s → %s/%s · %s",
			"force-with-lease expected remote %s": "OID remoto esperado por force-with-lease: %s", "Each remote branch was attempted independently. A failure does not roll back another remote or any local update.": "Cada rama remota se procesó por separado. Un fallo no revierte las demás ramas remotas ni ninguna actualización local.",
			"Sync stack": "Sincronizar la pila de ramas", "Review the frozen Git operation for every branch.": "Revisa las operaciones de Git definidas para cada rama.", "Close stack sync": "Cerrar la sincronización de la pila de ramas", "Publish changed branches": "Publicar ramas modificadas", "Divergence strategy": "Estrategia de divergencia",
			"Every publish uses force-with-lease bound to that preview's remote OID. Pushes are independent, not a remote transaction.": "Cada publicación usa force-with-lease vinculado al OID remoto de esa vista previa. Los pushes se ejecutan por separado, no como una transacción remota.",
			"Building a fresh stack sync plan": "Creando un nuevo plan de sincronización de la pila de ramas", "Reading live refs, topology, upstreams, worktrees, and operations…": "Leyendo las referencias, la topología, las ramas upstream, los worktrees y las operaciones actuales…",
			"Stack sync results": "Resultados de sincronización de pila", "Stack sync finished with %d publication failure%s": "La sincronización terminó con %d fallo%s de publicación", "Provide a fresh plan to review stack synchronization.": "Genera un plan nuevo para revisar la sincronización.", "Refresh plan": "Actualizar plan", "New plan": "Nuevo plan", "Apply plan": "Aplicar plan",
			"Preview frozen per-branch updates and preview-OID-leased publishes": "Previsualiza las actualizaciones definidas para cada rama y las publicaciones con lease del OID de la vista previa",
		},
		"fr": {
			"ff": "avance rapide", "remote rewritten": "historique distant réécrit", "local ahead only": "seule la branche locale est en avance", "up-to-date": "à jour", "diverged": "divergente", "no upstream": "sans amont", "upstream missing": "amont absent",
			"CAS update-ref → %s": "CAS update-ref vers %s", "Real merge --ff-only → %s": "Exécuter merge --ff-only → %s", "Real merge → %s": "Exécuter merge → %s", "Real rebase onto %s from %s": "Exécuter rebase : destination %s, source %s", "Skip local update": "Ignorer la mise à jour locale", "Publish with preview-OID lease": "Publier uniquement si l’OID distant correspond à celui de l’aperçu", "No local change": "Aucun changement local",
			"%s → %s": "%s → %s", "parent %s": "parent %s", "ahead %d · behind %d": "%d en avance · %d en retard", "upstream %s/%s · %s": "amont %s/%s · %s", "worktree %s%s": "worktree %s%s", " · live %s": " · %s en cours",
			"rebase.updateRefs enabled: Git's real TODO owns matching refs; the CAS batch will not update them again.": "rebase.updateRefs est activé : le TODO réel généré par Git met à jour les refs correspondantes et le lot CAS ne les mettra pas de nouveau à jour.",
			"Base %s · %s": "Base %s · %s", "Current %s · plan %s": "Actuelle %s · plan %s", "Excluded %d branch%s already merged into %s.": "Exclusion de %d branche%s dont l’historique est déjà intégré à %s.",
			"rebase.updateRefs is enabled. Refs actually listed in Git's generated TODO will be reported as rebase-driven.": "rebase.updateRefs est activé. Les refs du TODO réel généré par Git seront signalées comme pilotées par rebase.",
			"No unmerged local branches need review.": "Aucune branche locale non fusionnée à examiner.", "Local branch results": "Résultats des branches locales", " · %s → %s": " · %s → %s", "skipped": "ignorée", "Driven by Git's actual rebase TODO: %s": "Mise à jour issue du TODO réel de rebase : %s",
			"Remote publication · independent, not transactional": "Publication distante · indépendante, non transactionnelle", "%d/%d published": "%d/%d publiées", "Published": "Publiée", "Failed": "Échec", "%s · %s → %s/%s · %s": "%s · %s → %s/%s · %s",
			"force-with-lease expected remote %s": "OID distant attendu par force-with-lease : %s", "Each remote branch was attempted independently. A failure does not roll back another remote or any local update.": "Chaque branche distante a été traitée indépendamment. Un échec n’annule ni les autres branches distantes ni les mises à jour locales.",
			"Sync stack": "Synchroniser la pile de branches", "Review the frozen Git operation for every branch.": "Examinez l’opération Git définie pour chaque branche.", "Close stack sync": "Fermer la synchronisation de la pile de branches", "Publish changed branches": "Publier les branches modifiées", "Divergence strategy": "Stratégie de divergence",
			"Every publish uses force-with-lease bound to that preview's remote OID. Pushes are independent, not a remote transaction.": "Chaque publication utilise force-with-lease lié à l’OID distant de cet aperçu. Les pushes sont indépendants et ne constituent pas une transaction distante.",
			"Building a fresh stack sync plan": "Création d’un nouveau plan de synchronisation de la pile de branches", "Reading live refs, topology, upstreams, worktrees, and operations…": "Lecture des références, de la topologie, des branches amont, des worktrees et des opérations en cours…",
			"Stack sync results": "Résultats de synchronisation de pile", "Stack sync finished with %d publication failure%s": "Synchronisation terminée avec %d échec%s de publication", "Provide a fresh plan to review stack synchronization.": "Générez un nouveau plan pour examiner la synchronisation.", "Refresh plan": "Actualiser le plan", "New plan": "Nouveau plan", "Apply plan": "Appliquer le plan",
			"Preview frozen per-branch updates and preview-OID-leased publishes": "Prévisualisez les mises à jour définies pour chaque branche et les publications avec bail de l’OID prévisualisé",
		},
	}
}

func addStackSyncWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range stackSyncTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addStackSyncWords) }
