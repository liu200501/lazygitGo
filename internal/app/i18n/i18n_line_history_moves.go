package i18n

// The badges on the commits of a line history that moved code brought in.
var lineHistoryMoveTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Korean, Spanish, French string
}{
	{"Before move", "搬移前", "搬移前", "移動前", "이동 전", "Antes de moverse", "Avant déplacement"},
	{"Possibly related", "可能相关", "可能相關", "関連の可能性", "관련 가능성", "Quizá relacionado", "Peut-être lié"},
	{"This changed the code before it was moved or copied here.", "这次提交修改的是搬移或复制到这里之前的代码。", "這次提交修改的是搬移或複製到這裡之前的程式碼。", "ここへ移動またはコピーされる前のコードを変更したコミットです。", "이 코드가 여기로 이동 또는 복사되기 전에 변경한 커밋입니다.", "Cambió el código antes de que se moviera o copiara aquí.", "A modifié le code avant qu’il soit déplacé ou copié ici."},
	{"The code was in %s then, and was moved or copied here later.", "当时这段代码在 %s，后来才搬移或复制到这里。", "當時這段程式碼在 %s，後來才搬移或複製到這裡。", "当時このコードは %s にあり、後でここへ移動またはコピーされました。", "당시 이 코드는 %s에 있었고, 나중에 여기로 이동 또는 복사되었습니다.", "El código estaba entonces en %s y después se movió o copió aquí.", "Le code se trouvait alors dans %s, puis a été déplacé ou copié ici."},
	{"Git blame names this commit for only a line or two, which may just look alike.", "git blame 只凭一两行指向这次提交，可能只是内容相似。", "git blame 只憑一兩行指向這次提交，可能只是內容相似。", "git blame がこのコミットを示すのは 1、2 行だけで、似ているだけの可能性があります。", "git blame이 한두 줄만으로 이 커밋을 지목하므로, 단지 비슷한 내용일 수 있습니다.", "Git blame señala este commit solo por una o dos líneas, que quizá solo se parezcan.", "Git blame ne désigne ce commit que pour une ou deux lignes, peut-être simplement ressemblantes."},
}

func addLineHistoryMovesWords(all catalogSet) {
	for _, entry := range lineHistoryMoveTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["ko"][entry.English] = entry.Korean
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addLineHistoryMovesWords) }
