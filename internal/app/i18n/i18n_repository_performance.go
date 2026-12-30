package i18n

// Repository performance: Git settings for large repositories.
func repositoryPerformanceTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Optimize repository performance": "优化仓库性能", "Repository performance": "仓库性能",
			"Git settings that keep status, history and fetch fast in large repositories.": "用于加快大型仓库中状态检查、历史记录查询和获取操作的 Git 设置。",
			"This repository does not support performance settings.":                       "此仓库不支持性能设置。",
			"Performance settings were updated.":                                           "性能设置已更新。",
			"Large repository":                                                             "大型仓库", "Optimize": "优化", "Applying": "正在应用",
			"%d tracked files. Git's file system monitor, untracked cache and commit-graph can make status and history much faster.": "%d 个已跟踪文件。Git 的文件系统监视器、未跟踪缓存和 commit-graph 可以大幅加快状态检查和历史记录查询。",
			"Reading performance settings": "正在读取性能设置", "Reading performance settings…": "正在读取性能设置…",
			"%d tracked files · Git %s": "%d 个已跟踪文件 · Git %s", "large repository": "大型仓库",
			"On": "开", "Off": "关",
			"File system monitor": "文件系统监视器", "Untracked cache": "未跟踪文件缓存", "Commit-graph": "Commit-graph", "Background maintenance": "后台维护",
			"Git's built-in daemon (core.fsmonitor) tells status which files changed, instead of checking every file.":                                           "Git 内置守护进程 (core.fsmonitor) 会将文件变更告知 status，无需逐个检查所有文件。",
			"Remembers folders without new files (core.untrackedCache), so status skips them.":                                                                   "记住没有新文件的文件夹 (core.untrackedCache)，status 会跳过它们。",
			"Writes a commit-graph with changed-path filters and keeps it current on fetch. Speeds up the graph, file history and blame.":                        "写入带变更路径过滤器的 commit-graph，并在获取时保持更新。可加快提交图、文件历史和逐行追溯。",
			"Registers this repository with git maintenance start: hourly prefetch and commit-graph, daily loose objects and packs. Uses your system scheduler.": "通过 git maintenance start 注册此仓库：每小时预取并更新 commit-graph，每天整理松散对象和 pack 文件。使用系统计划任务。",
			"Not available: this Git has no built-in monitor (Linux, SSH workspaces or Git before 2.37).":                                                        "不可用：此 Git 没有内置监视器（Linux、SSH 工作区或 2.37 之前的 Git）。",
			"Not available for SSH workspaces.": "此功能在 SSH 工作区中不可用。",
		},
		"zh-Hant": {
			"Optimize repository performance": "最佳化儲存庫效能", "Repository performance": "儲存庫效能",
			"Git settings that keep status, history and fetch fast in large repositories.": "用於加快大型儲存庫中狀態檢查、歷史記錄查詢和擷取作業的 Git 設定。",
			"This repository does not support performance settings.":                       "此儲存庫不支援效能設定。",
			"Performance settings were updated.":                                           "效能設定已更新。",
			"Large repository":                                                             "大型儲存庫", "Optimize": "最佳化", "Applying": "正在套用",
			"%d tracked files. Git's file system monitor, untracked cache and commit-graph can make status and history much faster.": "%d 個已追蹤檔案。Git 的檔案系統監視器、未追蹤快取和 commit-graph 可以大幅加快狀態檢查和歷史記錄查詢。",
			"Reading performance settings": "正在讀取效能設定", "Reading performance settings…": "正在讀取效能設定…",
			"%d tracked files · Git %s": "%d 個已追蹤檔案 · Git %s", "large repository": "大型儲存庫",
			"On": "開", "Off": "關",
			"File system monitor": "檔案系統監視器", "Untracked cache": "未追蹤檔案快取", "Commit-graph": "Commit-graph", "Background maintenance": "背景維護",
			"Git's built-in daemon (core.fsmonitor) tells status which files changed, instead of checking every file.":                                           "Git 內建常駐程式 (core.fsmonitor) 會將檔案變更告知 status，無需逐一檢查所有檔案。",
			"Remembers folders without new files (core.untrackedCache), so status skips them.":                                                                   "記住沒有新檔案的資料夾 (core.untrackedCache)，status 會略過它們。",
			"Writes a commit-graph with changed-path filters and keeps it current on fetch. Speeds up the graph, file history and blame.":                        "寫入帶有變更路徑篩選器的 commit-graph，並在擷取時保持更新。可加快提交圖、檔案歷史和逐行追溯。",
			"Registers this repository with git maintenance start: hourly prefetch and commit-graph, daily loose objects and packs. Uses your system scheduler.": "透過 git maintenance start 註冊此儲存庫：每小時預先擷取並更新 commit-graph，每天整理鬆散物件和 pack 檔案。由系統排程器執行。",
			"Not available: this Git has no built-in monitor (Linux, SSH workspaces or Git before 2.37).":                                                        "無法使用：此 Git 沒有內建監視器（Linux、SSH 工作區或 2.37 之前的 Git）。",
			"Not available for SSH workspaces.": "SSH 工作區不支援此功能。",
		},
		"ja": {
			"Optimize repository performance": "リポジトリのパフォーマンスを最適化", "Repository performance": "リポジトリのパフォーマンス",
			"Git settings that keep status, history and fetch fast in large repositories.": "大規模リポジトリでステータス、履歴、フェッチを高速に保つ Git 設定です。",
			"This repository does not support performance settings.":                       "このリポジトリはパフォーマンス設定に対応していません。",
			"Performance settings were updated.":                                           "パフォーマンス設定を更新しました。",
			"Large repository":                                                             "大規模リポジトリ", "Optimize": "最適化", "Applying": "適用中",
			"%d tracked files. Git's file system monitor, untracked cache and commit-graph can make status and history much faster.": "追跡ファイル %d 件。Git のファイルシステムモニター、未追跡キャッシュ、commit-graph により、ステータスと履歴の処理を大幅に高速化できます。",
			"Reading performance settings": "パフォーマンス設定を読み込み中", "Reading performance settings…": "パフォーマンス設定を読み込み中…",
			"%d tracked files · Git %s": "追跡ファイル %d 件 · Git %s", "large repository": "大規模リポジトリ",
			"On": "オン", "Off": "オフ",
			"File system monitor": "ファイルシステムモニター", "Untracked cache": "未追跡ファイルのキャッシュ", "Commit-graph": "Commit-graph", "Background maintenance": "バックグラウンドメンテナンス",
			"Git's built-in daemon (core.fsmonitor) tells status which files changed, instead of checking every file.":                                           "Git 内蔵のデーモン (core.fsmonitor) が変更されたファイルを伝えるため、status は全ファイルを調べずに済みます。",
			"Remembers folders without new files (core.untrackedCache), so status skips them.":                                                                   "新しいファイルのないフォルダーを記憶し (core.untrackedCache)、status がそれらをスキップします。",
			"Writes a commit-graph with changed-path filters and keeps it current on fetch. Speeds up the graph, file history and blame.":                        "変更パスフィルター付きの commit-graph を書き込み、フェッチ時に更新します。グラフ、ファイル履歴、blame が速くなります。",
			"Registers this repository with git maintenance start: hourly prefetch and commit-graph, daily loose objects and packs. Uses your system scheduler.": "git maintenance start でこのリポジトリを登録します。毎時プリフェッチと commit-graph の更新を行い、毎日ルーズオブジェクトとパックを整理します。システムのスケジューラーを使用します。",
			"Not available: this Git has no built-in monitor (Linux, SSH workspaces or Git before 2.37).":                                                        "利用不可：この Git には内蔵モニターがありません（Linux、SSH ワークスペース、または 2.37 より前の Git）。",
			"Not available for SSH workspaces.": "SSH ワークスペースでは利用できません。",
		},
		"es": {
			"Optimize repository performance": "Optimizar el rendimiento del repositorio", "Repository performance": "Rendimiento del repositorio",
			"Git settings that keep status, history and fetch fast in large repositories.": "Ajustes de Git que aceleran la comprobación del estado, el historial y las operaciones de fetch en repositorios grandes.",
			"This repository does not support performance settings.":                       "Este repositorio no admite ajustes de rendimiento.",
			"Performance settings were updated.":                                           "Se actualizaron los ajustes de rendimiento.",
			"Large repository":                                                             "Repositorio grande", "Optimize": "Optimizar", "Applying": "Aplicando",
			"%d tracked files. Git's file system monitor, untracked cache and commit-graph can make status and history much faster.": "%d archivos con seguimiento. El monitor del sistema de archivos de Git, la caché de archivos sin seguimiento y commit-graph pueden acelerar mucho la consulta del estado y del historial.",
			"Reading performance settings": "Leyendo los ajustes de rendimiento", "Reading performance settings…": "Leyendo los ajustes de rendimiento…",
			"%d tracked files · Git %s": "%d archivos con seguimiento · Git %s", "large repository": "repositorio grande",
			"On": "Activado", "Off": "Desactivado",
			"File system monitor": "Monitor del sistema de archivos", "Untracked cache": "Caché de archivos sin seguimiento", "Commit-graph": "Commit-graph", "Background maintenance": "Mantenimiento en segundo plano",
			"Git's built-in daemon (core.fsmonitor) tells status which files changed, instead of checking every file.":                                           "El demonio integrado de Git (core.fsmonitor) informa a status de qué archivos han cambiado, de modo que no es necesario revisar todos los archivos.",
			"Remembers folders without new files (core.untrackedCache), so status skips them.":                                                                   "Recuerda las carpetas sin archivos nuevos (core.untrackedCache) para que status las omita.",
			"Writes a commit-graph with changed-path filters and keeps it current on fetch. Speeds up the graph, file history and blame.":                        "Escribe un commit-graph con filtros de rutas modificadas y lo actualiza al hacer fetch. Acelera el grafo, el historial de archivos y blame.",
			"Registers this repository with git maintenance start: hourly prefetch and commit-graph, daily loose objects and packs. Uses your system scheduler.": "Registra este repositorio con git maintenance start: prefetch y actualización de commit-graph cada hora, y mantenimiento diario de objetos sueltos y archivos pack. Usa el programador del sistema.",
			"Not available: this Git has no built-in monitor (Linux, SSH workspaces or Git before 2.37).":                                                        "No disponible: este Git no tiene monitor integrado (Linux, espacios de trabajo SSH o Git anterior a 2.37).",
			"Not available for SSH workspaces.": "No disponible en espacios de trabajo SSH.",
		},
		"fr": {
			"Optimize repository performance": "Optimiser les performances du dépôt", "Repository performance": "Performances du dépôt",
			"Git settings that keep status, history and fetch fast in large repositories.": "Réglages Git qui accélèrent les opérations de status, la consultation de l’historique et les récupérations (fetch) dans les grands dépôts.",
			"This repository does not support performance settings.":                       "Ce dépôt ne prend pas en charge les réglages de performances.",
			"Performance settings were updated.":                                           "Les réglages de performances ont été mis à jour.",
			"Large repository":                                                             "Grand dépôt", "Optimize": "Optimiser", "Applying": "Application",
			"%d tracked files. Git's file system monitor, untracked cache and commit-graph can make status and history much faster.": "%d fichiers suivis. Le moniteur du système de fichiers de Git, le cache des fichiers non suivis et commit-graph peuvent considérablement accélérer la consultation de l’état et de l’historique.",
			"Reading performance settings": "Lecture des réglages de performances", "Reading performance settings…": "Lecture des réglages de performances…",
			"%d tracked files · Git %s": "%d fichiers suivis · Git %s", "large repository": "grand dépôt",
			"On": "Activé", "Off": "Désactivé",
			"File system monitor": "Moniteur du système de fichiers", "Untracked cache": "Cache des fichiers non suivis", "Commit-graph": "Commit-graph", "Background maintenance": "Maintenance en arrière-plan",
			"Git's built-in daemon (core.fsmonitor) tells status which files changed, instead of checking every file.":                                           "Le démon intégré de Git (core.fsmonitor) indique à status les fichiers modifiés, sans vérifier chaque fichier.",
			"Remembers folders without new files (core.untrackedCache), so status skips them.":                                                                   "Mémorise les dossiers sans nouveaux fichiers (core.untrackedCache) pour que status les ignore.",
			"Writes a commit-graph with changed-path filters and keeps it current on fetch. Speeds up the graph, file history and blame.":                        "Écrit un commit-graph avec filtres de chemins modifiés et le met à jour lors de chaque fetch. Accélère le graphe, l’historique des fichiers et blame.",
			"Registers this repository with git maintenance start: hourly prefetch and commit-graph, daily loose objects and packs. Uses your system scheduler.": "Inscrit ce dépôt avec git maintenance start : prefetch et mise à jour du commit-graph toutes les heures, entretien quotidien des objets non empaquetés et des packs. Utilise le planificateur du système.",
			"Not available: this Git has no built-in monitor (Linux, SSH workspaces or Git before 2.37).":                                                        "Indisponible : ce Git n’a pas de moniteur intégré (Linux, espaces de travail SSH ou Git antérieur à 2.37).",
			"Not available for SSH workspaces.": "Indisponible dans les espaces de travail SSH.",
		},
	}
}

func addRepositoryPerformanceWords(all catalogSet) {
	for language, additions := range repositoryPerformanceTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRepositoryPerformanceWords) }
