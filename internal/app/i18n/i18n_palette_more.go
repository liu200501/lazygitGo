package i18n

// Palette commands for the newer toolbar buttons and menu items.
func paletteMoreTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Check out a throwaway worktree beside this repository":                         "在此仓库旁检出一个临时工作树",
			"Checkout the chosen commit as a new branch":                                    "将所选提交检出为新分支",
			"Compare the chosen worktree":                                                   "比较所选工作树",
			"Compare the current worktree with this one, including its uncommitted changes": "将当前工作树与此工作树比较，包含其未提交的更改",
			"Copy the chosen worktree's path":                                               "复制所选工作树的路径",
			"Copy the worktree's folder path to the clipboard":                              "将工作树的文件夹路径复制到剪贴板",
			"Create a branch at the commit and check it out, so HEAD is not detached":       "从该提交创建并检出新分支，避免 HEAD 处于游离状态",
			"Filter by name, remote, author, last commit and state":                         "按名称、远程、作者、最后一次提交和状态筛选",
			"Mark lines that moved within a file in diffs, when there are any":              "在差异中标记文件内移动的行（如果有）",
			"Narrow the list by message, hash, author and branch":                           "按提交信息、哈希、作者和分支筛选列表",
			"Open the chosen branch in the graph":                                           "在图中打开所选分支",
			"Show or hide the bands joining the sides of a side-by-side diff":               "显示或隐藏并排差异两侧之间的连接带",
			"Show the Graph as one-line rows, or as roomy rows with avatars and details":    "以紧凑单行或带头像和详情的宽松布局显示提交图",
			"Show the Graph narrowed to this branch":                                        "显示仅包含此分支的提交图",
			"Switch conflicted files between the resolver and the plain markers editor":     "在解决器与纯标记编辑器之间切换冲突文件",
			"Toggle compact graph rows":                                                     "切换提交图的紧凑行模式",
			"Toggle review mode":                                                            "切换审阅模式",
			"Toggle side-by-side conflict resolver":                                         "切换并排冲突解决器",
		},
		"zh-Hant": {
			"Check out a throwaway worktree beside this repository":                         "在此儲存庫旁簽出一個暫時工作樹",
			"Checkout the chosen commit as a new branch":                                    "將所選提交簽出為新分支",
			"Compare the chosen worktree":                                                   "比較所選工作樹",
			"Compare the current worktree with this one, including its uncommitted changes": "將目前工作樹與此工作樹比較，包含其未提交的變更",
			"Copy the chosen worktree's path":                                               "複製所選工作樹的路徑",
			"Copy the worktree's folder path to the clipboard":                              "將工作樹的資料夾路徑複製到剪貼簿",
			"Create a branch at the commit and check it out, so HEAD is not detached":       "在該提交處建立分支並簽出，使 HEAD 不處於分離狀態",
			"Filter by name, remote, author, last commit and state":                         "依名稱、遠端、作者、最後一次提交和狀態篩選",
			"Mark lines that moved within a file in diffs, when there are any":              "在差異中標記檔案內移動的行（如果有）",
			"Narrow the list by message, hash, author and branch":                           "依提交訊息、雜湊、作者和分支篩選清單",
			"Open the chosen branch in the graph":                                           "在圖中開啟所選分支",
			"Show or hide the bands joining the sides of a side-by-side diff":               "顯示或隱藏並排差異兩側之間的連接帶",
			"Show the Graph as one-line rows, or as roomy rows with avatars and details":    "以精簡單行或含頭像與詳細資料的寬鬆列顯示提交圖",
			"Show the Graph narrowed to this branch":                                        "顯示僅包含此分支的提交圖",
			"Switch conflicted files between the resolver and the plain markers editor":     "在解決器與純標記編輯器之間切換衝突檔案",
			"Toggle compact graph rows":                                                     "切換提交圖的精簡列模式",
			"Toggle review mode":                                                            "切換審閱模式",
			"Toggle side-by-side conflict resolver":                                         "切換並排衝突解決器",
		},
		"ja": {
			"Check out a throwaway worktree beside this repository":                         "このリポジトリの隣に一時的なワークツリーをチェックアウトします",
			"Checkout the chosen commit as a new branch":                                    "選択したコミットを新しいブランチとしてチェックアウト",
			"Compare the chosen worktree":                                                   "選択したワークツリーを比較",
			"Compare the current worktree with this one, including its uncommitted changes": "現在のワークツリーとこのワークツリーを、未コミットの変更を含めて比較します",
			"Copy the chosen worktree's path":                                               "選択したワークツリーのパスをコピー",
			"Copy the worktree's folder path to the clipboard":                              "ワークツリーのフォルダーパスをクリップボードにコピーします",
			"Create a branch at the commit and check it out, so HEAD is not detached":       "そのコミットからブランチを作成して切り替え、HEAD が分離した状態になるのを防ぎます",
			"Filter by name, remote, author, last commit and state":                         "名前、リモート、作者、最後のコミット、状態で絞り込みます",
			"Mark lines that moved within a file in diffs, when there are any":              "差分で、ファイル内で移動した行を示します（ある場合）",
			"Narrow the list by message, hash, author and branch":                           "メッセージ、ハッシュ、作者、ブランチで一覧を絞り込みます",
			"Open the chosen branch in the graph":                                           "選択したブランチをグラフで開く",
			"Show or hide the bands joining the sides of a side-by-side diff":               "並べて表示した差分の両側をつなぐ帯を表示または非表示にします",
			"Show the Graph as one-line rows, or as roomy rows with avatars and details":    "グラフでコミットを 1 件 1 行で表示するか、アバターと詳細を含めてゆったり表示するかを選択します",
			"Show the Graph narrowed to this branch":                                        "このブランチに絞ったグラフを表示します",
			"Switch conflicted files between the resolver and the plain markers editor":     "競合ファイルをリゾルバーとマーカーのみのエディターで切り替えます",
			"Toggle compact graph rows":                                                     "グラフのコンパクト行を切り替える",
			"Toggle review mode":                                                            "レビューモードを切り替える",
			"Toggle side-by-side conflict resolver":                                         "並べて表示する競合リゾルバーを切り替える",
		},
		"es": {
			"Check out a throwaway worktree beside this repository":                         "Hace checkout de un worktree temporal junto a este repositorio",
			"Checkout the chosen commit as a new branch":                                    "Hacer checkout del commit elegido como rama nueva",
			"Compare the chosen worktree":                                                   "Comparar el worktree elegido",
			"Compare the current worktree with this one, including its uncommitted changes": "Compara el worktree actual con este, incluidos sus cambios sin commit",
			"Copy the chosen worktree's path":                                               "Copiar la ruta del worktree elegido",
			"Copy the worktree's folder path to the clipboard":                              "Copia la ruta de la carpeta del worktree al portapapeles",
			"Create a branch at the commit and check it out, so HEAD is not detached":       "Crea una rama en el commit y la activa, para que HEAD no quede desacoplado",
			"Filter by name, remote, author, last commit and state":                         "Filtra por nombre, remoto, autor, último commit y estado",
			"Mark lines that moved within a file in diffs, when there are any":              "Marca en los diffs las líneas que se movieron dentro de un archivo, si las hay",
			"Narrow the list by message, hash, author and branch":                           "Filtrar la lista por mensaje, hash, autor y rama",
			"Open the chosen branch in the graph":                                           "Abrir la rama seleccionada en el grafo",
			"Show or hide the bands joining the sides of a side-by-side diff":               "Muestra u oculta las bandas que unen los lados de un diff en paralelo",
			"Show the Graph as one-line rows, or as roomy rows with avatars and details":    "Mostrar el grafo con una línea por commit o con filas amplias que incluyan avatares y detalles",
			"Show the Graph narrowed to this branch":                                        "Mostrar solo esta rama en el grafo",
			"Switch conflicted files between the resolver and the plain markers editor":     "Cambia los archivos en conflicto entre el resolutor y el editor de marcadores simples",
			"Toggle compact graph rows":                                                     "Alternar las filas compactas del grafo",
			"Toggle review mode":                                                            "Alternar el modo de revisión",
			"Toggle side-by-side conflict resolver":                                         "Alternar el resolutor de conflictos en paralelo",
		},
		"fr": {
			"Check out a throwaway worktree beside this repository":                         "Extrait un worktree temporaire à côté de ce dépôt",
			"Checkout the chosen commit as a new branch":                                    "Créer une branche à partir du commit sélectionné et basculer dessus",
			"Compare the chosen worktree":                                                   "Comparer le worktree choisi",
			"Compare the current worktree with this one, including its uncommitted changes": "Compare le worktree actuel à celui-ci, y compris ses modifications non validées",
			"Copy the chosen worktree's path":                                               "Copier le chemin du worktree choisi",
			"Copy the worktree's folder path to the clipboard":                              "Copie le chemin du dossier du worktree dans le presse-papiers",
			"Create a branch at the commit and check it out, so HEAD is not detached":       "Créer une branche à partir de ce commit et basculer dessus pour éviter de détacher HEAD",
			"Filter by name, remote, author, last commit and state":                         "Filtre par nom, dépôt distant, auteur, dernier commit et état",
			"Mark lines that moved within a file in diffs, when there are any":              "Signale dans les diffs les lignes déplacées dans un fichier, s’il y en a",
			"Narrow the list by message, hash, author and branch":                           "Filtrer la liste par message, hash, auteur et branche",
			"Open the chosen branch in the graph":                                           "Ouvrir la branche choisie dans le graphe",
			"Show or hide the bands joining the sides of a side-by-side diff":               "Affiche ou masque les bandes qui relient les deux côtés d’un diff côte à côte",
			"Show the Graph as one-line rows, or as roomy rows with avatars and details":    "Afficher le graphe en mode compact avec un commit par ligne ou en mode aéré avec avatars et détails",
			"Show the Graph narrowed to this branch":                                        "Affiche le graphe limité à cette branche",
			"Switch conflicted files between the resolver and the plain markers editor":     "Bascule les fichiers en conflit entre le résolveur et l’éditeur de marqueurs simples",
			"Toggle compact graph rows":                                                     "Basculer les lignes compactes du graphe",
			"Toggle review mode":                                                            "Basculer le mode de revue",
			"Toggle side-by-side conflict resolver":                                         "Basculer le résolveur de conflits côte à côte",
		},
	}
}

func addPaletteMoreWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range paletteMoreTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addPaletteMoreWords) }
