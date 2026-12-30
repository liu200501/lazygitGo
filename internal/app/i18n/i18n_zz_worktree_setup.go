package i18n

// The words of the New Worktree form's setup and the removal that takes a branch with it.
var worktreeSetupTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Korean, Spanish, French string
}{
	{"Advanced options", "高级选项", "進階選項", "詳細オプション", "고급 옵션", "Opciones avanzadas", "Options avancées"},
	{"Uncommitted changes here", "这里未提交的改动", "這裡未提交的變更", "ここの未コミットの変更", "여기의 커밋하지 않은 변경", "Cambios sin confirmar aquí", "Modifications non validées ici"},
	{"Move takes them to the new worktree. Copy leaves them here too. If they do not apply there, they stay here.", "“移动”把改动带到新工作树；“复制”则这里也保留。如果在那边应用不上，改动会留在这里。", "「移動」把變更帶到新工作樹；「複製」則這裡也保留。如果在那邊套用不上，變更會留在這裡。", "「移動」は新しいワークツリーへ持っていきます。「コピー」はここにも残します。適用できない場合はここに残ります。", "'이동'은 새 워크트리로 가져갑니다. '복사'는 여기에도 남깁니다. 적용할 수 없으면 여기에 남습니다.", "Mover los lleva al nuevo árbol de trabajo. Copiar también los deja aquí. Si no se pueden aplicar allí, se quedan aquí.", "Déplacer les emmène dans le nouvel arbre de travail. Copier les garde aussi ici. S’ils ne s’appliquent pas là-bas, ils restent ici."},
	{"Leave here", "留在这里", "留在這裡", "ここに残す", "여기에 두기", "Dejar aquí", "Laisser ici"},
	{"Move", "移动", "移動", "移動", "이동", "Mover", "Déplacer"},
	{"Copy", "复制", "複製", "コピー", "복사", "Copiar", "Copier"},
	{"Copy ignored files", "复制被忽略的文件", "複製被忽略的檔案", "無視ファイルをコピー", "무시된 파일 복사", "Copiar archivos ignorados", "Copier les fichiers ignorés"},
	{"Files Git ignores, such as .env, that the new worktree needs. One pattern per line; nothing is overwritten.", "新工作树需要、但被 Git 忽略的文件，例如 .env。每行一个匹配模式；不会覆盖任何文件。", "新工作樹需要、但被 Git 忽略的檔案，例如 .env。每行一個比對模式；不會覆寫任何檔案。", ".env など、Git が無視していても新しいワークツリーに必要なファイル。1行に1パターン。上書きはしません。", ".env처럼 Git이 무시하지만 새 워크트리에 필요한 파일입니다. 한 줄에 패턴 하나. 덮어쓰지 않습니다.", "Archivos que Git ignora, como .env, y que el nuevo árbol necesita. Un patrón por línea; no se sobrescribe nada.", "Fichiers ignorés par Git, comme .env, dont le nouvel arbre a besoin. Un motif par ligne ; rien n’est écrasé."},
	{"Run after creating", "创建后运行", "建立後執行", "作成後に実行", "생성 후 실행", "Ejecutar tras crear", "Exécuter après la création"},
	{"A command for a terminal in the new worktree, such as npm install. Remembered for this repository.", "在新工作树的终端里运行的命令，例如 npm install。按仓库记住。", "在新工作樹的終端機裡執行的命令，例如 npm install。依儲存庫記住。", "新しいワークツリーのターミナルで実行するコマンド（例: npm install）。このリポジトリ用に記憶します。", "새 워크트리의 터미널에서 실행할 명령입니다(예: npm install). 이 저장소에 기억됩니다.", "Un comando para un terminal en el nuevo árbol, como npm install. Se recuerda para este repositorio.", "Une commande pour un terminal dans le nouvel arbre, comme npm install. Mémorisée pour ce dépôt."},
	{"The worktree was created, but not fully set up", "工作树已创建，但设置未全部完成", "工作樹已建立，但設定未全部完成", "ワークツリーは作成されましたが、設定は完了していません", "워크트리는 만들었지만 설정을 다 마치지 못했습니다", "Se creó el árbol de trabajo, pero no se completó su preparación", "L’arbre de travail a été créé, mais sa préparation est incomplète"},
	{"npm install", "npm install", "npm install", "npm install", "npm install", "npm install", "npm install"},
	{"Not copied: %s", "未复制：%s", "未複製：%s", "コピーしなかったもの：%s", "복사하지 않음: %s", "No copiados: %s", "Non copiés : %s"},
	{"Also delete branch %s", "同时删除分支 %s", "同時刪除分支 %s", "ブランチ %s も削除", "브랜치 %s도 삭제", "Eliminar también la rama %s", "Supprimer aussi la branche %s"},
	{"Checking what the branch holds…", "正在检查分支内容…", "正在檢查分支內容…", "ブランチの内容を確認中…", "브랜치 내용을 확인하는 중…", "Comprobando qué contiene la rama…", "Vérification du contenu de la branche…"},
	{"Its commits are already merged or pushed.", "它的提交已合并或已推送。", "它的提交已合併或已推送。", "コミットはマージ済みかプッシュ済みです。", "커밋이 이미 병합되었거나 푸시되었습니다.", "Sus commits ya están fusionados o enviados.", "Ses commits sont déjà fusionnés ou poussés."},
	{"%d commits on it are neither merged here nor pushed; deleting the branch drops them.", "它有 %d 个提交既没合并到这里也没推送；删除分支会丢掉它们。", "它有 %d 個提交既沒合併到這裡也沒推送；刪除分支會丟掉它們。", "%d 件のコミットは未マージかつ未プッシュです。ブランチを削除すると失われます。", "커밋 %d개가 여기에 병합되지도 푸시되지도 않았습니다. 브랜치를 삭제하면 사라집니다.", "%d commits no están fusionados aquí ni enviados; al eliminar la rama se pierden.", "%d commits ne sont ni fusionnés ici ni poussés ; supprimer la branche les fait perdre."},
	{"Merge into current", "合并到当前分支", "合併到目前分支", "現在のブランチにマージ", "현재 브랜치에 병합", "Fusionar en la actual", "Fusionner dans la branche actuelle"},
	{"Merge this worktree's branch into the one checked out here", "把这个工作树的分支合并到当前检出的分支", "把這個工作樹的分支合併到目前簽出的分支", "このワークツリーのブランチを、ここでチェックアウト中のブランチにマージします", "이 워크트리의 브랜치를 여기에서 체크아웃한 브랜치에 병합합니다", "Fusiona la rama de este árbol en la que está extraída aquí", "Fusionne la branche de cet arbre dans celle extraite ici"},
	{"Not included", "不包含", "不包含", "含まれないもの", "포함되지 않음", "No incluido", "Non inclus"},
	{"Uncommitted changes in that worktree", "那个工作树里未提交的改动", "那個工作樹裡未提交的變更", "そのワークツリーの未コミットの変更", "해당 워크트리의 커밋하지 않은 변경", "Cambios sin confirmar de ese árbol", "Modifications non validées de cet arbre"},
}

func addWorktreeSetupWords(all catalogSet) {
	for _, entry := range worktreeSetupTranslations {
		if _, ok := all["zh-Hans"][entry.English]; !ok {
			all["zh-Hans"][entry.English] = entry.ZhHans
		}
		if _, ok := all["zh-Hant"][entry.English]; !ok {
			all["zh-Hant"][entry.English] = entry.ZhHant
		}
		if _, ok := all["ja"][entry.English]; !ok {
			all["ja"][entry.English] = entry.Japanese
		}
		if _, ok := all["ko"][entry.English]; !ok {
			all["ko"][entry.English] = entry.Korean
		}
		if _, ok := all["es"][entry.English]; !ok {
			all["es"][entry.English] = entry.Spanish
		}
		if _, ok := all["fr"][entry.English]; !ok {
			all["fr"][entry.English] = entry.French
		}
	}
}

func init() { register(addWorktreeSetupWords) }
