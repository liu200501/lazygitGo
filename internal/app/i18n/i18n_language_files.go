package i18n

// The dialog that explores the source by language, folder and file. Each row is
// Simplified Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func languageFilesTranslations() map[string][6]string {
	return map[string][6]string{
		"File count":                                {"文件数", "檔案數", "ファイル数", "파일 수", "Número de archivos", "Nombre de fichiers"},
		"Explore folders and files by language":     {"按语言查看文件夹和文件", "依語言查看資料夾和檔案", "言語ごとにフォルダーとファイルを見る", "언어별로 폴더와 파일 살펴보기", "Explorar carpetas y archivos por lenguaje", "Explorer les dossiers et fichiers par langage"},
		"Close the languages":                       {"关闭语言统计", "關閉語言統計", "言語の内訳を閉じる", "언어 통계 닫기", "Cerrar los lenguajes", "Fermer les langages"},
		"Search folders and files":                  {"搜索文件夹和文件", "搜尋資料夾和檔案", "フォルダーとファイルを検索", "폴더와 파일 검색", "Buscar carpetas y archivos", "Rechercher des dossiers et fichiers"},
		"Search folders and files, such as src/app": {"搜索文件夹和文件，例如 src/app", "搜尋資料夾和檔案，例如 src/app", "フォルダーとファイルを検索（例：src/app）", "폴더와 파일 검색(예: src/app)", "Buscar carpetas y archivos, por ejemplo src/app", "Rechercher des dossiers et fichiers, par exemple src/app"},
		"What is listed":                            {"列出的内容", "列出的內容", "一覧の内容", "목록 내용", "Qué se muestra", "Contenu de la liste"},
		"Folders":                                   {"文件夹", "資料夾", "フォルダー", "폴더", "Carpetas", "Dossiers"},
		"Files":                                     {"文件", "檔案", "ファイル", "파일", "Archivos", "Fichiers"},
		"Tests":                                     {"测试", "測試", "テスト", "테스트", "Pruebas", "Tests"},
		"All code":                                  {"全部代码", "全部程式碼", "すべてのコード", "모든 코드", "Todo el código", "Tout le code"},
		"Without tests":                             {"不含测试", "不含測試", "テストを除く", "테스트 제외", "Sin pruebas", "Sans les tests"},
		"Only tests":                                {"只看测试", "只看測試", "テストのみ", "테스트만", "Solo pruebas", "Tests seulement"},
		"Count in":                                  {"统计方式", "統計方式", "集計の単位", "집계 단위", "Contar en", "Compter en"},
		"Lines":                                     {"行数", "行數", "行数", "줄 수", "Líneas", "Lignes"},
		"Size":                                      {"大小", "大小", "サイズ", "크기", "Tamaño", "Taille"},
		"%s files":                                  {"%s 个文件", "%s 個檔案", "%s ファイル", "파일 %s개", "%s archivos", "%s fichiers"},
		"%s lines":                                  {"%s 行", "%s 行", "%s 行", "%s줄", "%s líneas", "%s lignes"},
		"Filter by language":                        {"按语言筛选", "依語言篩選", "言語で絞り込む", "언어로 필터링", "Filtrar por lenguaje", "Filtrer par langage"},
		"Show all languages":                        {"显示所有语言", "顯示所有語言", "すべての言語を表示", "모든 언어 표시", "Mostrar todos los lenguajes", "Afficher tous les langages"},
		"Folders and files":                         {"文件夹和文件", "資料夾和檔案", "フォルダーとファイル", "폴더와 파일", "Carpetas y archivos", "Dossiers et fichiers"},
		"The lines could not be counted, so sizes are shown.":                                                          {"无法统计行数，因此显示大小。", "無法統計行數，因此顯示大小。", "行数を数えられなかったため、サイズを表示しています。", "줄 수를 셀 수 없어 크기를 표시합니다.", "No se pudieron contar las líneas, así que se muestran los tamaños.", "Les lignes n’ont pas pu être comptées ; les tailles sont affichées."},
		"Counts the last commit, with comments and blank lines. Folders such as vendor and node_modules are left out.": {"统计的是最近一次提交，包含注释和空行；vendor、node_modules 等文件夹不计入。", "統計的是最近一次提交，包含註解和空行；vendor、node_modules 等資料夾不計入。", "最新のコミットを対象に、コメントと空行も数えます。vendor や node_modules などのフォルダーは除きます。", "마지막 커밋을 기준으로 주석과 빈 줄까지 셉니다. vendor, node_modules 같은 폴더는 제외합니다.", "Cuenta el último commit, con comentarios y líneas en blanco. Se excluyen carpetas como vendor y node_modules.", "Compte le dernier commit, commentaires et lignes vides compris. Les dossiers comme vendor et node_modules sont exclus."},
	}
}

func init() {
	register(func(all catalogSet) {
		for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
			for english, translated := range languageFilesTranslations() {
				// Words other pages have too keep what they say there.
				if all[language][english] == "" {
					all[language][english] = translated[i]
				}
			}
		}
	})
}
