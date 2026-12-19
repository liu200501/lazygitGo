package i18n

// Downloading the uncommitted changes as patch files.
var downloadPatchTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Korean, Spanish, French string
}{
	{"Download as patch", "下载为补丁", "下載為修補程式", "パッチとしてダウンロード", "패치로 다운로드",
		"Descargar como parche", "Télécharger en patch"},
	{"Staged changes as patch", "已暂存的更改（补丁）", "已暫存的變更（修補程式）", "ステージ済みの変更をパッチで", "스테이징된 변경을 패치로",
		"Cambios preparados como parche", "Changements indexés en patch"},
	{"Unstaged changes as patch", "未暂存的更改（补丁）", "未暫存的變更（修補程式）", "未ステージの変更をパッチで", "스테이징되지 않은 변경을 패치로",
		"Cambios sin preparar como parche", "Changements non indexés en patch"},
	{"All staged and unstaged changes as patch", "全部已暂存和未暂存的更改（补丁）", "全部已暫存和未暫存的變更（修補程式）",
		"ステージ済みと未ステージのすべてをパッチで", "스테이징 여부와 관계없이 모든 변경을 패치로",
		"Todos los cambios, preparados y sin preparar, como parche", "Tous les changements, indexés ou non, en patch"},
}

func init() {
	for _, entry := range downloadPatchTranslations {
		Translations["zh-Hans"][entry.English] = entry.ZhHans
		Translations["zh-Hant"][entry.English] = entry.ZhHant
		Translations["ja"][entry.English] = entry.Japanese
		Translations["ko"][entry.English] = entry.Korean
		Translations["es"][entry.English] = entry.Spanish
		Translations["fr"][entry.English] = entry.French
	}
}
