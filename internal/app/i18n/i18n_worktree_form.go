package i18n

// What each field and option of the New Worktree form is for.
func worktreeFormTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Where the worktree's files are created.":                                                                                          "工作树文件的创建位置。",
			"The branch, tag or commit the worktree starts from. Type to search.":                                                              "工作树起始的分支、标签或提交。输入即可搜索。",
			"Creates this branch at the base ref. Leave empty to use the base ref itself.":                                                     "在基准引用处创建此分支。留空则直接使用基准引用。",
			"A throwaway checkout on no branch. The suggested folder name starts with tmp-.":                                                   "不属于任何分支的临时检出。建议的文件夹名以 tmp- 开头。",
			"Check out the commit without a branch.":                                                                                           "检出该提交，不在任何分支上。",
			"Start a new branch with no history and no files.":                                                                                 "新建一个没有历史和文件的分支。",
			"Start from the remote branch named like the folder, instead of the base ref.":                                                     "从与文件夹同名的远程分支开始，而不是基准引用。",
			"Pull from the base branch and compare with it.":                                                                                   "从基准分支拉取，并与它比较。",
			"Create the worktree without writing any files into it.":                                                                           "创建工作树，但不写入任何文件。",
			"Keep Git from pruning or removing it, for example on a removable drive.":                                                          "阻止 Git 清理或删除它，例如位于可移动磁盘时。",
			"Create it even if Git refuses, such as for a branch checked out elsewhere.":                                                       "即使 Git 拒绝也要创建，例如分支已在别处检出。",
			"Check out only these folders, one per line, to save disk space. Top-level files are always included. Leave empty for everything.": "只检出这些文件夹（每行一个）以节省磁盘空间。顶层文件总会包含。留空则检出全部。",
		},
		"zh-Hant": {
			"Where the worktree's files are created.":                                                                                          "工作樹檔案的建立位置。",
			"The branch, tag or commit the worktree starts from. Type to search.":                                                              "工作樹起始的分支、標籤或提交。輸入即可搜尋。",
			"Creates this branch at the base ref. Leave empty to use the base ref itself.":                                                     "在基準參照處建立此分支。留空則直接使用基準參照。",
			"A throwaway checkout on no branch. The suggested folder name starts with tmp-.":                                                   "不屬於任何分支的暫時簽出。建議的資料夾名稱以 tmp- 開頭。",
			"Check out the commit without a branch.":                                                                                           "簽出該提交，不在任何分支上。",
			"Start a new branch with no history and no files.":                                                                                 "新建一個沒有歷史和檔案的分支。",
			"Start from the remote branch named like the folder, instead of the base ref.":                                                     "從與資料夾同名的遠端分支開始，而不是基準參照。",
			"Pull from the base branch and compare with it.":                                                                                   "從基準分支拉取，並與它比較。",
			"Create the worktree without writing any files into it.":                                                                           "建立工作樹，但不寫入任何檔案。",
			"Keep Git from pruning or removing it, for example on a removable drive.":                                                          "阻止 Git 清理或移除它，例如位於卸除式磁碟時。",
			"Create it even if Git refuses, such as for a branch checked out elsewhere.":                                                       "即使 Git 拒絕也要建立，例如分支已在別處簽出。",
			"Check out only these folders, one per line, to save disk space. Top-level files are always included. Leave empty for everything.": "只簽出這些資料夾（每行一個）以節省磁碟空間。頂層檔案一律包含。留空則簽出全部。",
		},
		"ja": {
			"Where the worktree's files are created.":                                                                                          "ワークツリーのファイルを作成する場所です。",
			"The branch, tag or commit the worktree starts from. Type to search.":                                                              "ワークツリーの起点となるブランチ、タグ、コミット。入力して検索できます。",
			"Creates this branch at the base ref. Leave empty to use the base ref itself.":                                                     "ベース参照にこのブランチを作成します。空欄ならベース参照をそのまま使います。",
			"A throwaway checkout on no branch. The suggested folder name starts with tmp-.":                                                   "どのブランチにも属さない使い捨てのチェックアウト。推奨フォルダー名は tmp- で始まります。",
			"Check out the commit without a branch.":                                                                                           "ブランチなしでコミットをチェックアウトします。",
			"Start a new branch with no history and no files.":                                                                                 "履歴もファイルもない新しいブランチを始めます。",
			"Start from the remote branch named like the folder, instead of the base ref.":                                                     "ベース参照ではなく、フォルダー名と同じリモートブランチから始めます。",
			"Pull from the base branch and compare with it.":                                                                                   "ベースブランチからプルし、それと比較します。",
			"Create the worktree without writing any files into it.":                                                                           "ファイルを書き出さずにワークツリーを作成します。",
			"Keep Git from pruning or removing it, for example on a removable drive.":                                                          "Git による整理や削除を防ぎます（リムーバブルドライブなど）。",
			"Create it even if Git refuses, such as for a branch checked out elsewhere.":                                                       "別の場所でチェックアウト中のブランチなど、Git が拒否しても作成します。",
			"Check out only these folders, one per line, to save disk space. Top-level files are always included. Leave empty for everything.": "ディスク節約のため、指定フォルダーのみチェックアウトします（1 行に 1 つ）。最上位のファイルは常に含まれます。空欄はすべてです。",
		},
		"ko": {
			"Where the worktree's files are created.":                                                                                          "워크트리 파일이 생성되는 위치입니다.",
			"The branch, tag or commit the worktree starts from. Type to search.":                                                              "워크트리의 시작점이 되는 브랜치, 태그 또는 커밋입니다. 입력해 검색하세요.",
			"Creates this branch at the base ref. Leave empty to use the base ref itself.":                                                     "기준 참조에 이 브랜치를 만듭니다. 비워 두면 기준 참조를 그대로 사용합니다.",
			"A throwaway checkout on no branch. The suggested folder name starts with tmp-.":                                                   "어느 브랜치에도 속하지 않는 임시 체크아웃입니다. 추천 폴더 이름은 tmp-로 시작합니다.",
			"Check out the commit without a branch.":                                                                                           "브랜치 없이 커밋을 체크아웃합니다.",
			"Start a new branch with no history and no files.":                                                                                 "기록과 파일이 없는 새 브랜치를 시작합니다.",
			"Start from the remote branch named like the folder, instead of the base ref.":                                                     "기준 참조 대신 폴더 이름과 같은 원격 브랜치에서 시작합니다.",
			"Pull from the base branch and compare with it.":                                                                                   "기준 브랜치에서 풀하고 그것과 비교합니다.",
			"Create the worktree without writing any files into it.":                                                                           "파일을 쓰지 않고 워크트리를 만듭니다.",
			"Keep Git from pruning or removing it, for example on a removable drive.":                                                          "Git이 정리하거나 제거하지 못하게 합니다(예: 이동식 드라이브).",
			"Create it even if Git refuses, such as for a branch checked out elsewhere.":                                                       "다른 곳에서 체크아웃된 브랜치처럼 Git이 거부해도 생성합니다.",
			"Check out only these folders, one per line, to save disk space. Top-level files are always included. Leave empty for everything.": "디스크를 아끼도록 이 폴더만 체크아웃합니다(한 줄에 하나). 최상위 파일은 항상 포함됩니다. 비워 두면 전체입니다.",
		},
		"es": {
			"Where the worktree's files are created.":                                                                                          "Dónde se crean los archivos del worktree.",
			"The branch, tag or commit the worktree starts from. Type to search.":                                                              "La rama, etiqueta o commit desde el que empieza el worktree. Escribe para buscar.",
			"Creates this branch at the base ref. Leave empty to use the base ref itself.":                                                     "Crea esta rama en la referencia base. Déjalo vacío para usar la propia referencia base.",
			"A throwaway checkout on no branch. The suggested folder name starts with tmp-.":                                                   "Un checkout desechable sin rama. La carpeta sugerida empieza por tmp-.",
			"Check out the commit without a branch.":                                                                                           "Saca el commit sin ninguna rama.",
			"Start a new branch with no history and no files.":                                                                                 "Empieza una rama nueva sin historial ni archivos.",
			"Start from the remote branch named like the folder, instead of the base ref.":                                                     "Parte de la rama remota que se llama como la carpeta, en vez de la referencia base.",
			"Pull from the base branch and compare with it.":                                                                                   "Hace pull de la rama base y compara con ella.",
			"Create the worktree without writing any files into it.":                                                                           "Crea el worktree sin escribir ningún archivo.",
			"Keep Git from pruning or removing it, for example on a removable drive.":                                                          "Impide que Git lo purgue o elimine, por ejemplo en una unidad extraíble.",
			"Create it even if Git refuses, such as for a branch checked out elsewhere.":                                                       "Lo crea aunque Git se niegue, como con una rama ya sacada en otro sitio.",
			"Check out only these folders, one per line, to save disk space. Top-level files are always included. Leave empty for everything.": "Saca solo estas carpetas, una por línea, para ahorrar disco. Los archivos de la raíz siempre se incluyen. Vacío: todo.",
		},
		"fr": {
			"Where the worktree's files are created.":                                                                                          "Emplacement où les fichiers du worktree sont créés.",
			"The branch, tag or commit the worktree starts from. Type to search.":                                                              "La branche, l’étiquette ou le commit de départ. Saisissez pour chercher.",
			"Creates this branch at the base ref. Leave empty to use the base ref itself.":                                                     "Crée cette branche sur la référence de base. Laissez vide pour utiliser la référence elle-même.",
			"A throwaway checkout on no branch. The suggested folder name starts with tmp-.":                                                   "Un checkout jetable, sans branche. Le dossier proposé commence par tmp-.",
			"Check out the commit without a branch.":                                                                                           "Extrait le commit sans branche.",
			"Start a new branch with no history and no files.":                                                                                 "Démarre une nouvelle branche sans historique ni fichiers.",
			"Start from the remote branch named like the folder, instead of the base ref.":                                                     "Part de la branche distante portant le nom du dossier, au lieu de la référence de base.",
			"Pull from the base branch and compare with it.":                                                                                   "Tire depuis la branche de base et s’y compare.",
			"Create the worktree without writing any files into it.":                                                                           "Crée le worktree sans y écrire de fichiers.",
			"Keep Git from pruning or removing it, for example on a removable drive.":                                                          "Empêche Git de l’élaguer ou de le supprimer, par exemple sur un disque amovible.",
			"Create it even if Git refuses, such as for a branch checked out elsewhere.":                                                       "Le crée même si Git refuse, par exemple pour une branche déjà extraite ailleurs.",
			"Check out only these folders, one per line, to save disk space. Top-level files are always included. Leave empty for everything.": "N’extrait que ces dossiers, un par ligne, pour gagner de la place. Les fichiers racine sont toujours inclus. Vide : tout.",
		},
	}
}

func addWorktreeFormWords(all catalogSet) {
	for language, additions := range worktreeFormTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addWorktreeFormWords) }
