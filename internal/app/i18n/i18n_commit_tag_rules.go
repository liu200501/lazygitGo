package i18n

// What the app says about the user's own rules for commit tags. Each row is
// Simplified Chinese, Traditional Chinese, Japanese, Korean, Spanish, French.
func commitTagRuleTranslations() map[string][6]string {
	return map[string][6]string{
		"Custom commit tags": {"自定义提交标签", "自訂提交標籤", "独自のコミットタグ", "사용자 지정 커밋 태그", "Etiquetas de commit propias", "Étiquettes de commit personnalisées"},
		"These tags show again when “Show commit types as tags” is on.": {"开启“用标签显示提交类型”后，这些标签会重新显示。", "開啟「以標籤顯示提交類型」後，這些標籤會重新顯示。", "「コミットの種類をタグで表示」をオンにすると、これらのタグが再び表示されます。", "‘커밋 유형을 태그로 표시’를 켜면 이 태그가 다시 표시됩니다.", "Estas etiquetas vuelven a mostrarse al activar «Mostrar los tipos de commit como etiquetas».", "Ces étiquettes réapparaissent lorsque « Afficher les types de commit en étiquettes » est activé."},
		"Please enter the text that the commit titles start with.":      {"请输入提交标题开头的文字。", "請輸入提交標題開頭的文字。", "コミットタイトルの先頭の文字を入力してください。", "커밋 제목이 시작하는 글자를 입력해 주세요.", "Introduce el texto con el que empiezan los títulos de commit.", "Veuillez saisir le texte par lequel commencent les titres de commit."},
		"The start of a title has at most %d characters.":               {"标题开头最多 %d 个字符。", "標題開頭最多 %d 個字元。", "タイトルの先頭は %d 文字までです。", "제목의 시작 부분은 최대 %d자입니다.", "El comienzo del título admite como máximo %d caracteres.", "Le début du titre compte au plus %d caractères."},
		"A tag has at most %d characters.":                              {"标签文字最多 %d 个字符。", "標籤文字最多 %d 個字元。", "タグは %d 文字までです。", "태그는 최대 %d자입니다.", "Una etiqueta admite como máximo %d caracteres.", "Une étiquette compte au plus %d caractères."},
		"Commit tags of your own":                                       {"自定义您的提交标签", "自訂您的提交標籤", "コミットタグを自分流に", "나만의 커밋 태그", "Tus propias etiquetas de commit", "Vos propres étiquettes de commit"},
		"No tags of your own yet.":                                      {"暂无自定义标签。", "尚無自訂標籤。", "独自のタグはまだありません。", "아직 추가한 태그가 없습니다.", "Todavía no has añadido etiquetas.", "Aucune étiquette personnalisée pour le moment."},
		"Tag color":                                                     {"标签颜色", "標籤顏色", "タグの色", "태그 색상", "Color de la etiqueta", "Couleur de l’étiquette"},
		"Custom tag color":                                              {"自定义标签颜色", "自訂標籤顏色", "タグのカスタム色", "사용자 지정 태그 색상", "Color personalizado de la etiqueta", "Couleur personnalisée de l’étiquette"},
		"Choose any color for the tag":                                  {"为标签选择任意颜色", "為標籤選擇任意顏色", "タグに好きな色を選びます", "태그에 원하는 색상을 선택합니다", "Elige cualquier color para la etiqueta", "Choisissez n’importe quelle couleur pour l’étiquette"},
		"Please enter the text of the tag.":                             {"请输入标签文字。", "請輸入標籤文字。", "タグの文字を入力してください。", "태그 글자를 입력해 주세요.", "Introduce el texto de la etiqueta.", "Veuillez saisir le texte de l’étiquette."},
		"Please choose a color for the tag.":                            {"请选择标签颜色。", "請選擇標籤顏色。", "タグの色を選んでください。", "태그 색상을 선택해 주세요.", "Elige un color para la etiqueta.", "Veuillez choisir une couleur pour l’étiquette."},
		"Manage commit tags":                                            {"管理提交标签", "管理提交標籤", "コミットタグを管理", "커밋 태그 관리", "Gestionar etiquetas de commit", "Gérer les étiquettes de commit"},
		"Add commit tag":                                                {"添加提交标签", "新增提交標籤", "コミットタグを追加", "커밋 태그 추가", "Añadir etiqueta de commit", "Ajouter une étiquette de commit"},
		"Edit commit tag":                                               {"编辑提交标签", "編輯提交標籤", "コミットタグを編集", "커밋 태그 편집", "Editar etiqueta de commit", "Modifier l’étiquette de commit"},
		"Save commit tag":                                               {"保存提交标签", "儲存提交標籤", "コミットタグを保存", "커밋 태그 저장", "Guardar etiqueta de commit", "Enregistrer l’étiquette de commit"},
		"Edit commit tag %s":                                            {"编辑提交标签 %s", "編輯提交標籤 %s", "コミットタグ %s を編集", "커밋 태그 %s 편집", "Editar la etiqueta de commit %s", "Modifier l’étiquette de commit %s"},
		"Delete commit tag %s":                                          {"删除提交标签 %s", "刪除提交標籤 %s", "コミットタグ %s を削除", "커밋 태그 %s 삭제", "Eliminar la etiqueta de commit %s", "Supprimer l’étiquette de commit %s"},
		"Restore commit tag %s":                                         {"还原提交标签 %s", "還原提交標籤 %s", "コミットタグ %s を元に戻す", "커밋 태그 %s 되돌리기", "Restablecer la etiqueta de commit %s", "Rétablir l’étiquette de commit %s"},
		"Restore the original":                                          {"恢复原始设置", "恢復原始設定", "元の設定に戻す", "원래 설정으로 되돌리기", "Restablecer el original", "Rétablir l’original"},
		"Your own tags":                                                 {"您添加的标签", "您新增的標籤", "追加したタグ", "직접 추가한 태그", "Tus etiquetas", "Vos étiquettes"},
		"Recognized types":                                              {"自动识别的类型", "自動辨識的類型", "自動認識される種類", "자동으로 인식하는 유형", "Tipos reconocidos", "Types reconnus"},
		"The start of a commit title decides its tag. Add tags of your own, or change which titles a recognized type is for, its text and its color.": {"提交标题的开头决定显示哪个标签。您可以添加自己的标签，也可以修改自动识别类型所对应的开头、标签文字和颜色。", "提交標題的開頭決定顯示哪個標籤。您可以新增自己的標籤，也可以修改自動辨識類型所對應的開頭、標籤文字和顏色。", "コミットタイトルの先頭の文字でタグが決まります。独自のタグを追加できるほか、自動認識される種類の対象となる文字、タグの文字、色も変更できます。", "커밋 제목의 시작 부분에 따라 태그가 정해집니다. 나만의 태그를 추가하거나, 자동으로 인식하는 유형의 시작 글자와 태그 글자, 색상을 바꿀 수 있습니다.", "El comienzo del título de un commit decide su etiqueta. Añade las tuyas o cambia los comienzos, el texto y el color de los tipos reconocidos.", "Le début du titre d’un commit détermine son étiquette. Ajoutez les vôtres ou modifiez les débuts, le texte et la couleur des types reconnus."},
		"The original color of the type": {"该类型的原始颜色", "該類型的原始顏色", "この種類の元の色", "이 유형의 원래 색상", "El color original del tipo", "La couleur d’origine du type"},
		"“%s” already belongs to the tag “%s”. Please remove it there first, or enter another start.":                                                                     {"“%s”已属于标签“%s”。请先从该标签中移除，或输入其他开头文字。", "「%s」已屬於標籤「%s」。請先從該標籤中移除，或輸入其他開頭文字。", "「%s」はすでにタグ「%s」に含まれています。先にそのタグから削除するか、別の文字を入力してください。", "‘%s’은(는) 이미 ‘%s’ 태그에 속해 있습니다. 먼저 그 태그에서 제거하거나 다른 글자를 입력해 주세요.", "«%s» ya pertenece a la etiqueta «%s». Quítalo primero de ella o introduce otro comienzo.", "« %s » appartient déjà à l’étiquette « %s ». Veuillez d’abord l’y retirer ou saisir un autre début."},
		"Tags by the start of a commit title: your own, and those of feat, fix and the like":                                                                              {"按提交标题开头显示的标签：您自己的标签，以及 feat、fix 等类型的标签", "依提交標題開頭顯示的標籤：您自己的標籤，以及 feat、fix 等類型的標籤", "コミットタイトルの先頭で決まるタグ。独自のタグと、feat や fix などのタグ", "커밋 제목의 시작 부분에 따른 태그: 직접 추가한 태그와 feat, fix 등의 태그", "Etiquetas según el comienzo del título: las tuyas y las de feat, fix y similares", "Étiquettes selon le début du titre : les vôtres et celles de feat, fix, etc."},
		"Give commit titles that start with MR!, or any other text, a tag with your own words and color. The tags of feat, fix, merge and the others can be changed too.": {"为以 MR! 或其他文字开头的提交显示标签，文字和颜色由您决定。feat、fix、merge 等类型的标签也可以修改。", "為以 MR! 或其他文字開頭的提交顯示標籤，文字和顏色由您決定。feat、fix、merge 等類型的標籤也可以修改。", "MR! など好きな文字で始まるコミットに、自分で決めた文字と色のタグを付けられます。feat、fix、merge などのタグも変更できます。", "MR! 등 원하는 글자로 시작하는 커밋에 직접 정한 글자와 색상의 태그를 표시합니다. feat, fix, merge 등의 태그도 바꿀 수 있습니다.", "Los títulos de commit que empiezan con MR!, o con cualquier otro texto, pueden llevar una etiqueta con tus palabras y tu color. También puedes cambiar las de feat, fix, merge y las demás.", "Donnez aux titres de commit qui commencent par MR!, ou par tout autre texte, une étiquette avec vos mots et votre couleur. Celles de feat, fix, merge et des autres se modifient aussi."},
		"When a commit title starts with": {"当提交标题以这些文字开头", "當提交標題以這些文字開頭", "コミットタイトルがこの文字で始まるとき", "커밋 제목이 이 글자로 시작하면", "Cuando el título de un commit empieza con", "Quand un titre de commit commence par"},
		"Separate several with commas, such as MR!, Merge request. Upper and lower case are the same.": {"可以填写多个，用逗号分隔，例如 MR!, 合并请求。不区分大小写。", "可以填寫多個，以逗號分隔，例如 MR!, 合併請求。不區分大小寫。", "複数ある場合はコンマで区切ります（例: MR!, Merge request）。大文字と小文字は区別しません。", "여러 개는 쉼표로 구분합니다(예: MR!, Merge request). 대소문자를 구분하지 않습니다.", "Separa varios con comas, como MR!, Merge request. No se distinguen mayúsculas y minúsculas.", "Séparez-les par des virgules, par exemple MR!, Merge request. Les majuscules et les minuscules sont équivalentes."},
		"Show this tag": {"就显示这个标签", "就顯示這個標籤", "このタグを表示する", "이 태그를 표시합니다", "Mostrar esta etiqueta", "Afficher cette étiquette"},
		"Optional. Without it, the tag shows the word that the commit uses.": {"可以不填。不填时，提交里写的是哪个词，标签就显示哪个词。", "可以不填。不填時，提交裡寫的是哪個詞，標籤就顯示哪個詞。", "省略できます。省略すると、コミットに書かれている単語がタグになります。", "비워 두어도 됩니다. 비워 두면 커밋에 적힌 단어가 태그로 표시됩니다.", "Opcional. Si lo dejas vacío, la etiqueta muestra la palabra que usa el commit.", "Facultatif. Sans texte, l’étiquette affiche le mot utilisé dans le commit."},
		"In this color":           {"使用这个颜色", "使用這個顏色", "この色で", "이 색상으로", "Con este color", "Dans cette couleur"},
		"In the commit list":      {"在提交列表中的效果", "在提交列表中的效果", "コミット一覧での表示", "커밋 목록에서의 모습", "En la lista de commits", "Dans la liste des commits"},
		"Add the login page":      {"添加登录页", "新增登入頁", "ログインページを追加", "로그인 페이지 추가", "Añadir la página de inicio de sesión", "Ajouter la page de connexion"},
		"Enable commit tag %s":    {"启用提交标签 %s", "啟用提交標籤 %s", "コミットタグ %s を有効にする", "커밋 태그 %s 사용", "Activar la etiqueta de commit %s", "Activer l’étiquette de commit %s"},
		"Turn this tag on or off": {"启用或停用此标签", "啟用或停用此標籤", "このタグのオンとオフを切り替えます", "이 태그를 켜거나 끕니다", "Activar o desactivar esta etiqueta", "Activer ou désactiver cette étiquette"},
	}
}

func addCommitTagRulesWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range commitTagRuleTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addCommitTagRulesWords) }
