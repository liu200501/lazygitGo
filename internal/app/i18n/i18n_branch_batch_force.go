package i18n

// A batch delete keeps the unmerged branches and asks about them next.
var branchBatchForceTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Branches that are not fully merged are not deleted yet: you are asked about them next. The others are deleted.",
		"尚未完全合并的分支暂不删除，稍后会单独询问你；其余分支会被删除。",
		"尚未完全合併的分支暫不刪除，稍後會單獨詢問你；其餘分支會被刪除。",
		"完全にマージされていないブランチはまだ削除されず、次に確認します。それ以外は削除されます。",
		"Las ramas que no están totalmente fusionadas aún no se eliminan: se te preguntará por ellas a continuación. Las demás se eliminan.",
		"Les branches qui ne sont pas entièrement fusionnées ne sont pas encore supprimées : la question vous sera posée ensuite. Les autres sont supprimées."},
	{"Deleted the merged branches", "已删除已合并的分支", "已刪除已合併的分支", "マージ済みのブランチを削除しました", "Se eliminaron las ramas fusionadas", "Branches fusionnées supprimées"},
	{"These branches are not fully merged, so they were not deleted yet.",
		"这些分支尚未完全合并，所以还没有被删除。",
		"這些分支尚未完全合併，所以還沒有被刪除。",
		"これらのブランチは完全にマージされていないため、まだ削除されていません。",
		"Estas ramas no están totalmente fusionadas, así que aún no se eliminaron.",
		"Ces branches ne sont pas entièrement fusionnées : elles n’ont donc pas encore été supprimées."},
}

func addBranchBatchForceWords(all catalogSet) {
	for _, entry := range branchBatchForceTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addBranchBatchForceWords) }
