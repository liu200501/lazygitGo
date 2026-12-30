package i18n

// The merge preview, the check before committing and the history of lines.
var previewCheckLineTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Conflicts could not be checked: %s", "无法检查冲突：%s", "無法檢查衝突：%s", "競合を確認できませんでした: %s", "No se pudieron comprobar los conflictos: %s", "Impossible de vérifier les conflits : %s"},
	{"Already merged: there is nothing to merge.", "已经合并过了，没有需要合并的内容。", "已經合併過了，沒有需要合併的內容。", "マージ済みです。マージするものはありません。", "Ya está fusionada: no hay nada que fusionar.", "Déjà fusionnée : il n’y a rien à fusionner."},
	{"No conflicts: a fast-forward is possible. Incoming commits: %d", "没有冲突，可以快进。将合入的提交数：%d", "沒有衝突，可以快轉。將併入的提交數：%d", "競合はありません。早送りマージが可能です。取り込むコミット数: %d", "Sin conflictos: es posible un avance rápido. Commits entrantes: %d", "Aucun conflit : une avance rapide est possible. Commits entrants : %d"},
	{"The branches have diverged, so Git will refuse a fast-forward.", "两个分支已经分叉，Git 会拒绝快进。", "兩個分支已經分岔，Git 會拒絕快轉。", "ブランチが分岐しているため、Git は早送りを拒否します。", "Las ramas han divergido, así que Git rechazará el avance rápido.", "Les branches ont divergé : Git refusera l’avance rapide."},
	{"No conflicts expected. Incoming commits: %d", "预计没有冲突。将合入的提交数：%d", "預計沒有衝突。將併入的提交數：%d", "競合はない見込みです。取り込むコミット数: %d", "No se esperan conflictos. Commits entrantes: %d", "Aucun conflit attendu. Commits entrants : %d"},
	{"Files that will conflict: %d", "将产生冲突的文件数：%d", "將產生衝突的檔案數：%d", "競合するファイル数: %d", "Archivos que tendrán conflictos: %d", "Fichiers qui entreront en conflit : %d"},
	{"Check before committing", "提交前请确认", "提交前請確認", "コミット前の確認", "Revisar antes de confirmar", "À vérifier avant de valider"},
	{"The staged changes may hold something that should not be committed. Once pushed, it is hard to remove from history.", "暂存的改动里可能有不应该提交的内容。一旦推送，就很难从历史中清除。", "暫存的變更裡可能有不應該提交的內容。一旦推送，就很難從歷史中清除。", "ステージした変更に、コミットすべきでないものが含まれている可能性があります。プッシュすると履歴から消すのは困難です。", "Los cambios preparados pueden contener algo que no debería confirmarse. Una vez enviado, es difícil borrarlo del historial.", "Les changements indexés contiennent peut-être quelque chose à ne pas valider. Une fois poussé, il est difficile de le retirer de l’historique."},
	{"Commit anyway", "仍然提交", "仍然提交", "このままコミット", "Confirmar de todos modos", "Valider quand même"},
	{"%s line %d: looks like a %s", "%s 第 %d 行：看起来是%s", "%s 第 %d 行：看起來是%s", "%s の %d 行目: %sのようです", "%s, línea %d: parece ser %s", "%s, ligne %d : détection possible de %s"},
	{"%s: this kind of file usually holds secrets", "%s：这类文件通常包含机密信息", "%s：這類檔案通常包含機密資訊", "%s: この種のファイルには通常、機密情報が含まれます", "%s: este tipo de archivo suele contener secretos", "%s : ce type de fichier contient généralement des secrets"},
	{"%s: large file (%d MB)", "%s：大文件（%d MB）", "%s：大型檔案（%d MB）", "%s: 大きなファイル（%d MB）", "%s: archivo grande (%d MB)", "%s : fichier volumineux (%d Mo)"},
	{"private key", "私钥", "私鑰", "秘密鍵", "clave privada", "clé privée"},
	{"AWS access key", "AWS 访问密钥", "AWS 存取金鑰", "AWS アクセスキー", "clave de acceso de AWS", "clé d’accès AWS"},
	{"GitHub token", "GitHub 令牌", "GitHub 權杖", "GitHub トークン", "token de GitHub", "jeton GitHub"},
	{"GitLab token", "GitLab 令牌", "GitLab 權杖", "GitLab トークン", "token de GitLab", "jeton GitLab"},
	{"Slack token", "Slack 令牌", "Slack 權杖", "Slack トークン", "token de Slack", "jeton Slack"},
	{"Google API key", "Google API 密钥", "Google API 金鑰", "Google API キー", "clave de API de Google", "clé d’API Google"},
	{"Stripe secret key", "Stripe 私密密钥", "Stripe 私密金鑰", "Stripe シークレットキー", "clave secreta de Stripe", "clé secrète Stripe"},
	{"AI service API key", "AI 服务 API 密钥", "AI 服務 API 金鑰", "AI サービスの API キー", "clave de API de un servicio de IA", "clé d’API d’un service d’IA"},
	{"History of these lines", "所选行的历史", "所選行的歷史", "選択した行の履歴", "Historial de estas líneas", "Historique de ces lignes"},
	{"Save the file first", "请先保存文件", "請先儲存檔案", "先にファイルを保存してください", "Guarda el archivo primero", "Enregistrez d’abord le fichier"},
	{"Line history reads the saved file.", "行历史读取的是已保存的文件。", "行歷史讀取的是已儲存的檔案。", "行の履歴は保存済みのファイルを読み取ります。", "El historial de líneas lee el archivo guardado.", "L’historique des lignes lit le fichier enregistré."},
	{"These lines are not committed yet.", "这几行还没有提交过。", "這幾行還沒有提交過。", "これらの行はまだコミットされていません。", "Estas líneas aún no se han confirmado.", "Ces lignes n’ont pas encore été validées."},
	{"No commit changed these lines.", "没有提交改过这几行。", "沒有提交改過這幾行。", "これらの行を変更したコミットはありません。", "Ningún commit cambió estas líneas.", "Aucun commit n’a modifié ces lignes."},
	{"%s, lines %d–%d", "%s，第 %d–%d 行", "%s，第 %d–%d 行", "%s、%d～%d 行目", "%s, líneas %d–%d", "%s, lignes %d à %d"},
}

func addPreviewCheckLinesWords(all catalogSet) {
	for _, entry := range previewCheckLineTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addPreviewCheckLinesWords) }
