package i18n

// The words of requests opened in a worktree.
func addRequestWorktreeWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Fetch this request's code into a folder of its own; your work here stays as it is": {
			"把这个请求的代码取到单独的文件夹；这里的工作不受影响",
			"把這個請求的程式碼取到獨立的資料夾；這裡的工作不受影響",
			"このリクエストのコードを専用フォルダーに取得します。ここでの作業はそのままです",
			"Trae el código de esta solicitud a su propia carpeta; tu trabajo aquí no cambia",
			"Récupère le code de cette demande dans son propre dossier ; votre travail ici reste intact",
			"이 요청의 코드를 별도 폴더로 가져옵니다. 여기 작업은 그대로입니다",
		},
		"Already checked out here": {
			"已在这里检出",
			"已在這裡簽出",
			"すでにここでチェックアウトされています",
			"Ya está activa aquí",
			"Déjà extraite ici",
			"이미 여기에 체크아웃되어 있습니다",
		},
		"This folder is on %s, the branch of this request.": {
			"这个文件夹当前就在该请求的分支 %s 上。",
			"這個資料夾目前就在該請求的分支 %s 上。",
			"このフォルダーはこのリクエストのブランチ %s にあります。",
			"Esta carpeta está en %s, la rama de esta solicitud.",
			"Ce dossier est sur %s, la branche de cette demande.",
			"이 폴더는 이 요청의 브랜치 %s에 있습니다.",
		},
		"Fetched %s": {
			"已获取 %s",
			"已擷取 %s",
			"%s を取得しました",
			"Se trajo %s",
			"%s récupérée",
			"%s을(를) 가져왔습니다",
		},
	})
}

func init() { register(addRequestWorktreeWords) }
