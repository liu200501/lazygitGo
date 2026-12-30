package i18n

// The Submodules page's detail card: what the submodule is and the actions on it.
var submoduleTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Submodule", "子模块", "子模組", "サブモジュール", "Submódulo", "Sous-module"},
	{"Every submodule", "所有子模块", "所有子模組", "すべてのサブモジュール", "Todos los submódulos", "Tous les sous-modules"},
	{"Path", "路径", "路徑", "パス", "Ruta", "Chemin"},
	{"Sync URL", "同步 URL", "同步 URL", "URL を同期", "Sincronizar URL", "Synchroniser l’URL"},
	{"Copy submodule path", "复制子模块路径", "複製子模組路徑", "サブモジュールのパスをコピー", "Copiar la ruta del submódulo", "Copier le chemin du sous-module"},
	{"Copy submodule URL", "复制子模块 URL", "複製子模組 URL", "サブモジュールの URL をコピー", "Copiar la URL del submódulo", "Copier l’URL du sous-module"},
	{"submodule path", "子模块路径", "子模組路徑", "サブモジュールのパス", "ruta del submódulo", "chemin du sous-module"},
	{"submodule URL", "子模块 URL", "子模組 URL", "サブモジュールの URL", "URL del submódulo", "URL du sous-module"},
	{"Check out the commit the superproject records", "检出主仓库记录的提交", "簽出主儲存庫記錄的提交", "親リポジトリが記録しているコミットをチェックアウトします", "Cambia al commit que registra el superproyecto", "Bascule sur le commit enregistré par le dépôt parent"},
	{"Move to the tip of the submodule's remote tracking branch", "移动到子模块远程跟踪分支的最新提交", "移動到子模組遠端追蹤分支的最新提交", "サブモジュールのリモート追跡ブランチの先頭へ移動します", "Ir al último commit de la rama de seguimiento remoto del submódulo", "Passer au dernier commit de la branche de suivi distant du sous-module"},
	{"Update this submodule and the submodules inside it", "更新此子模块及其内部的子模块", "更新此子模組及其內部的子模組", "このサブモジュールとその内部のサブモジュールを更新します", "Actualiza este submódulo y los que contiene", "Met à jour ce sous-module et ceux qu’il contient"},
	{"Copy this submodule's URL from .gitmodules into the repository's config", "把此子模块的 URL 从 .gitmodules 复制到仓库配置", "把此子模組的 URL 從 .gitmodules 複製到儲存庫設定", "このサブモジュールの URL を .gitmodules からリポジトリ設定へコピーします", "Copia la URL de este submódulo de .gitmodules a la configuración del repositorio", "Copie l’URL de ce sous-module de .gitmodules vers la configuration du dépôt"},
	{"Show the checkout in the file manager", "在文件管理器中显示检出目录", "在檔案總管中顯示簽出目錄", "チェックアウトをファイルマネージャーで表示します", "Muestra la copia de trabajo en el gestor de archivos", "Affiche la copie de travail dans le gestionnaire de fichiers"},
	{"Remove this submodule and stage the change", "移除此子模块并暂存该更改", "移除此子模組並暫存該變更", "このサブモジュールを削除して変更をステージします", "Elimina este submódulo y prepara el cambio", "Supprime ce sous-module et indexe la modification"},
	{"Update every submodule and the ones inside them", "更新所有子模块及其内部的子模块", "更新所有子模組及其內部的子模組", "すべてのサブモジュールとその内部のものを更新します", "Actualiza todos los submódulos y los que contienen", "Met à jour tous les sous-modules et ceux qu’ils contiennent"},
	{"Copy worktree path", "复制工作树路径", "複製工作樹路徑", "ワークツリーのパスをコピー", "Copiar la ruta del worktree", "Copier le chemin du worktree"},
	{"Detached at", "HEAD 游离于", "HEAD 分離於", "分離先", "HEAD desacoplado en", "HEAD détaché sur"},
	{"Every worktree", "所有工作树", "所有工作樹", "すべてのワークツリー", "Todos los worktrees", "Tous les worktrees"},
	{"Compare the current worktree with this worktree, including its uncommitted changes", "把当前工作树与此工作树比较，包含它未提交的改动", "把目前工作樹與此工作樹比較，包含其未提交的變更", "現在のワークツリーとこのワークツリーを、未コミットの変更も含めて比較します", "Compara el worktree actual con este, incluidos sus cambios sin confirmar", "Compare le worktree actuel à celui-ci, modifications non validées comprises"},
	{"Copy every submodule's URL from .gitmodules into the config", "把所有子模块的 URL 从 .gitmodules 复制到配置", "把所有子模組的 URL 從 .gitmodules 複製到設定", "すべてのサブモジュールの URL を .gitmodules から設定へコピーします", "Copia la URL de todos los submódulos de .gitmodules a la configuración", "Copie l’URL de tous les sous-modules de .gitmodules vers la configuration"},
}

func addSubmodulesWords(all catalogSet) {
	for _, entry := range submoduleTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addSubmodulesWords) }

var worktreeChangesTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Uncommitted files", "未提交的文件", "未提交的檔案", "未コミットのファイル", "Archivos sin confirmar", "Fichiers non validés"},
	{"No uncommitted changes", "没有未提交的改动", "沒有未提交的變更", "未コミットの変更はありません", "No hay cambios pendientes de commit", "Aucune modification non validée"},
	{"Reading the worktree's changes", "正在读取工作树的改动", "正在讀取工作樹的變更", "ワークツリーの変更を読み込み中", "Leyendo los cambios del worktree", "Lecture des modifications du worktree"},
	{"Reading the worktree's changes…", "正在读取工作树的改动…", "正在讀取工作樹的變更…", "ワークツリーの変更を読み込み中…", "Leyendo los cambios del worktree…", "Lecture des modifications du worktree…"},
	{"The changes of this worktree cannot be read here.", "此处无法读取该工作树的改动。", "此處無法讀取該工作樹的變更。", "このワークツリーの変更はここでは読み取れません。", "Aquí no se pueden leer los cambios de este worktree.", "Les modifications de ce worktree ne peuvent pas être lues ici."},
}

func addSubmodulesWords2(all catalogSet) {
	for _, entry := range worktreeChangesTranslations {
		for lang, text := range map[string]string{
			"zh-Hans": entry.ZhHans, "zh-Hant": entry.ZhHant, "ja": entry.Japanese,
			"es": entry.Spanish, "fr": entry.French,
		} {
			if _, exists := all[lang][entry.English]; !exists {
				all[lang][entry.English] = text
			}
		}
	}
}

func init() { register(addSubmodulesWords2) }
