package i18n

// The colors of terminals in the theme editor. Each row is Simplified Chinese,
// Traditional Chinese, Japanese, Korean, Spanish, French.
func themeTerminalTranslations() map[string][6]string {
	return map[string][6]string{
		"Terminal colors": {"终端颜色", "終端機顏色", "ターミナルの色", "터미널 색상", "Colores del terminal", "Couleurs du terminal"},
		"Text, background and the 16 colors that programs in terminals use": {"文字、背景，以及终端程序使用的 16 种颜色", "文字、背景，以及終端機程式使用的 16 種顏色", "文字、背景と、ターミナルのプログラムが使う 16 色", "글자, 배경 및 터미널 프로그램이 사용하는 16가지 색상", "Texto, fondo y los 16 colores que usan los programas del terminal", "Texte, fond et les 16 couleurs qu’utilisent les programmes du terminal"},
		"Unknown terminal color %q.":                                        {"未知的终端颜色 %q。", "未知的終端機顏色 %q。", "不明なターミナルの色 %q です。", "알 수 없는 터미널 색상 %q입니다.", "Color de terminal desconocido %q.", "Couleur de terminal inconnue %q."},
		"Text that programs give no color":                                  {"程序未指定颜色的文字", "程式未指定顏色的文字", "プログラムが色を指定しない文字", "프로그램이 색상을 지정하지 않은 글자", "Texto al que los programas no dan color", "Texte auquel les programmes ne donnent pas de couleur"},
		"Terminal background":                                               {"终端背景", "終端機背景", "ターミナルの背景", "터미널 배경", "Fondo del terminal", "Fond du terminal"},
		"The page behind the text":                                          {"文字后面的底色", "文字後方的底色", "文字の後ろの地の色", "글자 뒤의 바탕색", "El fondo detrás del texto", "Le fond derrière le texte"},
		"Terminal cursor":                                                   {"终端光标", "終端機游標", "ターミナルのカーソル", "터미널 커서", "Cursor del terminal", "Curseur du terminal"},
		"Where you type":                                                    {"输入位置的标记", "輸入位置的標記", "入力位置の印", "입력 위치 표시", "Donde escribes", "L’endroit où vous écrivez"},
		"Terminal selection":                                                {"终端选区", "終端機選取範圍", "ターミナルの選択範囲", "터미널 선택 영역", "Selección del terminal", "Sélection du terminal"},
		"Behind selected text":                                              {"选中文字的底色", "選取文字的底色", "選択した文字の背景", "선택한 글자의 배경", "Detrás del texto seleccionado", "Derrière le texte sélectionné"},
		"ANSI black":                                                        {"ANSI 黑色", "ANSI 黑色", "ANSI 黒", "ANSI 검정", "ANSI negro", "ANSI noir"},
		"Dark blocks and borders":                                           {"深色色块和边框", "深色色塊和邊框", "暗いブロックと枠線", "어두운 블록과 테두리", "Bloques oscuros y bordes", "Blocs sombres et bordures"},
		"Errors and deleted lines":                                          {"错误和删除的行", "錯誤和刪除的行", "エラーと削除された行", "오류 및 삭제된 줄", "Errores y líneas eliminadas", "Erreurs et lignes supprimées"},
		"Success, added lines and programs":                                 {"成功、新增的行和可执行程序", "成功、新增的行和可執行程式", "成功、追加された行、実行ファイル", "성공, 추가된 줄 및 실행 파일", "Éxito, líneas añadidas y programas", "Réussites, lignes ajoutées et programmes"},
		"Warnings and changed files":                                        {"警告和已更改的文件", "警告和已變更的檔案", "警告と変更されたファイル", "경고 및 변경된 파일", "Avisos y archivos modificados", "Avertissements et fichiers modifiés"},
		"Folders in file lists":                                             {"文件列表中的文件夹", "檔案列表中的資料夾", "ファイル一覧のフォルダー", "파일 목록의 폴더", "Carpetas en las listas de archivos", "Dossiers dans les listes de fichiers"},
		"Images and special files":                                          {"图片和特殊文件", "圖片和特殊檔案", "画像と特殊なファイル", "이미지 및 특수 파일", "Imágenes y archivos especiales", "Images et fichiers spéciaux"},
		"Links and paths in prompts":                                        {"链接和提示符中的路径", "連結和提示字元中的路徑", "リンクとプロンプトのパス", "링크 및 프롬프트의 경로", "Enlaces y rutas en los prompts", "Liens et chemins dans les invites"},
		"ANSI white":                                                        {"ANSI 白色", "ANSI 白色", "ANSI 白", "ANSI 흰색", "ANSI blanco", "ANSI blanc"},
		"Plain text of some programs":                                       {"部分程序的普通文字", "部分程式的一般文字", "一部のプログラムの通常の文字", "일부 프로그램의 일반 글자", "Texto normal de algunos programas", "Texte ordinaire de certains programmes"},
		"Bright black":                                                      {"亮黑色", "亮黑色", "明るい黒", "밝은 검정", "Negro brillante", "Noir vif"},
		"Suggestions and comments":                                          {"输入建议和注释", "輸入建議和註解", "入力候補とコメント", "입력 제안 및 주석", "Sugerencias y comentarios", "Suggestions et commentaires"},
		"Bright white":                                                      {"亮白色", "亮白色", "明るい白", "밝은 흰색", "Blanco brillante", "Blanc vif"},
		"Text that should stand out":                                        {"需要突出的文字", "需要突顯的文字", "目立たせたい文字", "강조할 글자", "Texto que debe destacar", "Texte à mettre en valeur"},
		"Please turn on “Terminal follows the app theme” in the Terminal settings to use these colors.": {"如需使用这些颜色，请在“终端”设置中开启“终端跟随应用主题”。", "如需使用這些顏色，請在「終端機」設定中開啟「終端機跟隨應用程式主題」。", "これらの色を使うには、ターミナル設定で「ターミナルをアプリのテーマに合わせる」をオンにしてください。", "이 색상을 사용하려면 터미널 설정에서 터미널이 앱 테마를 따르도록 켜 주세요.", "Para usar estos colores, activa en los ajustes del terminal que este siga el tema de la aplicación.", "Pour utiliser ces couleurs, activez dans les réglages du terminal le suivi du thème de l’application."},
		"ANSI red":           {"ANSI 红色", "ANSI 紅色", "ANSI 赤", "ANSI 빨강", "ANSI rojo", "ANSI rouge"},
		"Bright red":         {"亮红色", "亮紅色", "明るい赤", "밝은 빨강", "Rojo brillante", "Rouge vif"},
		"A stronger red":     {"更亮的红色", "更亮的紅色", "より鮮やかな赤", "더 선명한 빨강", "Un rojo más intenso", "Un rouge plus soutenu"},
		"ANSI green":         {"ANSI 绿色", "ANSI 綠色", "ANSI 緑", "ANSI 초록", "ANSI verde", "ANSI vert"},
		"Bright green":       {"亮绿色", "亮綠色", "明るい緑", "밝은 초록", "Verde brillante", "Vert vif"},
		"A stronger green":   {"更亮的绿色", "更亮的綠色", "より鮮やかな緑", "더 선명한 초록", "Un verde más intenso", "Un vert plus soutenu"},
		"ANSI yellow":        {"ANSI 黄色", "ANSI 黃色", "ANSI 黄", "ANSI 노랑", "ANSI amarillo", "ANSI jaune"},
		"Bright yellow":      {"亮黄色", "亮黃色", "明るい黄", "밝은 노랑", "Amarillo brillante", "Jaune vif"},
		"A stronger yellow":  {"更亮的黄色", "更亮的黃色", "より鮮やかな黄", "더 선명한 노랑", "Un amarillo más intenso", "Un jaune plus soutenu"},
		"ANSI blue":          {"ANSI 蓝色", "ANSI 藍色", "ANSI 青", "ANSI 파랑", "ANSI azul", "ANSI bleu"},
		"Bright blue":        {"亮蓝色", "亮藍色", "明るい青", "밝은 파랑", "Azul brillante", "Bleu vif"},
		"A stronger blue":    {"更亮的蓝色", "更亮的藍色", "より鮮やかな青", "더 선명한 파랑", "Un azul más intenso", "Un bleu plus soutenu"},
		"ANSI magenta":       {"ANSI 洋红", "ANSI 洋紅", "ANSI マゼンタ", "ANSI 마젠타", "ANSI magenta", "ANSI magenta"},
		"Bright magenta":     {"亮洋红", "亮洋紅", "明るいマゼンタ", "밝은 마젠타", "Magenta brillante", "Magenta vif"},
		"A stronger magenta": {"更亮的洋红", "更亮的洋紅", "より鮮やかなマゼンタ", "더 선명한 마젠타", "Un magenta más intenso", "Un magenta plus soutenu"},
		"ANSI cyan":          {"ANSI 青色", "ANSI 青色", "ANSI シアン", "ANSI 시안", "ANSI cian", "ANSI cyan"},
		"Bright cyan":        {"亮青色", "亮青色", "明るいシアン", "밝은 시안", "Cian brillante", "Cyan vif"},
		"A stronger cyan":    {"更亮的青色", "更亮的青色", "より鮮やかなシアン", "더 선명한 시안", "Un cian más intenso", "Un cyan plus soutenu"},
	}
}

func addThemeTerminalWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range themeTerminalTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addThemeTerminalWords) }
