package i18n

// The Compare page's commit view: the commits only one side of a comparison
// has, the merge base, and the Branch changes / Exact difference choice.
var compareCommitsTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"Compare as", "对比方式", "比較方式", "比較方法", "Comparar como", "Mode de comparaison"},
	{"Branch changes", "分支改动", "分支變更", "ブランチの変更", "Cambios de la rama", "Modifications de la branche"},
	{"Exact difference", "精确差异", "精確差異", "2点間の差分", "Diferencia exacta", "Différence exacte"},
	{"Compare the common ancestor with the To ref to see what changed on that side since the refs diverged.",
		"比较共同祖先与目标引用，查看目标引用自分叉以来的改动。",
		"比較共同祖先與目標參照，查看目標參照自分岔以來的變更。",
		"共通の祖先と比較先の参照を比較し、分岐してから比較先で何が変わったかを確認します。",
		"Compara el ancestro común con la referencia de destino para ver qué cambió en ella desde la divergencia.",
		"Compare l’ancêtre commun à la référence de destination pour voir ce qui a changé de ce côté depuis la divergence."},
	{"Compare the current contents of the From and To refs, including changes made on either side.",
		"直接比较起始引用和目标引用的当前内容，两边的改动都会反映在差异中。",
		"直接比較起始參照與目標參照目前的內容，兩邊的變更都會反映在差異中。",
		"比較元と比較先の参照の現在の内容を比較します。両方の変更が差分に反映されます。",
		"Compara el contenido actual de las referencias de origen y de destino, incluidos los cambios de ambos lados.",
		"Compare le contenu actuel des références de départ et de destination, en tenant compte des changements des deux côtés."},
	{"merge base %s", "合并基点 %s", "合併基點 %s", "マージベース %s", "base de fusión %s", "base de fusion %s"},
	{"The latest commit %s and %s have in common", "%[1]s 与 %[2]s 共有的最新提交", "%[1]s 與 %[2]s 共有的最新提交", "%[1]s と %[2]s に共通する最新のコミット", "El último commit que %[1]s y %[2]s tienen en común", "Le dernier commit commun à %[1]s et %[2]s"},
	{"no common history", "没有共同历史", "沒有共同歷史", "共通の履歴なし", "sin historial común", "aucun historique commun"},
	{"These refs share no commits; Branch changes compares them directly.", "这两个引用没有共同的提交；“分支改动”会直接对比它们。", "這兩個參照沒有共同的提交；「分支變更」會直接比較它們。", "これらの参照には共通のコミットがありません。「ブランチの変更」は両者を直接比較します。", "Estas referencias no comparten commits; «Cambios de la rama» las compara directamente.", "Ces références ne partagent aucun commit ; « Modifications de la branche » les compare directement."},
	{"%d files changed", "%d 个文件有改动", "%d 個檔案有變更", "変更されたファイル %d 個", "Archivos modificados: %d", "Fichiers modifiés : %d"},
	{"Only in %s", "仅在 %s", "僅在 %s", "%s のみ", "Solo en %s", "Uniquement dans %s"},
	{"No commits only in %s.", "%s 中没有独有的提交。", "%s 中沒有獨有的提交。", "%s だけにあるコミットはありません。", "No hay commits exclusivos de %s.", "Aucun commit n’est propre à %s."},
	{"Showing the newest %d commits.", "仅显示最新的 %d 个提交。", "僅顯示最新的 %d 個提交。", "最新の %d 件のコミットのみ表示しています。", "Solo los commits más recientes: %d.", "Uniquement les commits les plus récents : %d."},
	{"Swap the From and To refs.\nBranch changes: shows what To added since the refs diverged, so swapping shows the other side's changes.\nExact difference: compares the same two ends, so swapping only reverses additions and deletions.",
		"交换起始引用和目标引用。\n分支改动：显示目标引用自分叉以来的改动，交换后看到的是另一边的改动。\n精确差异：比较的仍是同样两端，交换只会让新增和删除反过来。",
		"交換起始參照與目標參照。\n分支變更：顯示目標參照自分岔以來的變更，交換後會顯示另一邊的變更。\n精確差異：比較的仍是相同的兩端，交換後只會對調新增與刪除。",
		"比較元と比較先の参照を入れ替えます。\nブランチの変更：分岐してから比較先で加わった変更を表示するため、入れ替えると反対側の変更になります。\n2点間の差分：比較する2点は同じで、追加と削除が逆になるだけです。",
		"Intercambia las referencias de origen y de destino.\nCambios de la rama: muestra lo añadido en el destino desde la divergencia; al intercambiar se ven los cambios del otro lado.\nDiferencia exacta: compara los mismos dos extremos; al intercambiar solo se invierten las adiciones y las eliminaciones.",
		"Échange les références de départ et de destination.\nModifications de la branche : montre les ajouts de la destination depuis la divergence ; l’échange affiche les changements de l’autre côté.\nDifférence exacte : compare les deux mêmes extrémités ; l’échange inverse seulement les ajouts et les suppressions."},
	{"The working tree cannot be compared here.", "无法在此比较工作区。", "無法在此比較工作區。", "ここでは作業ツリーを比較できません。", "El árbol de trabajo no se puede comparar aquí.", "L’arbre de travail ne peut pas être comparé ici."},
	{"Working tree, with uncommitted changes", "工作区（含未提交的改动）", "工作區（含未提交的變更）", "作業ツリー（未コミットの変更を含む）", "Árbol de trabajo, con cambios sin confirmar", "Arbre de travail, avec les modifications non validées"},
	{"+%d picked", "另有 %d 个已拣选", "另有 %d 個已揀選", "ほか %d 件は取り込み済み", "+%d ya aplicados", "+%d déjà repris"},
	{"Picked", "已拣选", "已揀選", "取り込み済み", "Ya aplicado", "Déjà repris"},
	{"Narrow these commits by message, hash, author and path.", "按提交信息、哈希、作者和路径筛选这些提交。", "依訊息、雜湊、作者和路徑篩選這些提交。", "メッセージ、ハッシュ、作成者、パスでこれらのコミットを絞り込みます。", "Filtra estos commits por mensaje, hash, autor y ruta.", "Filtrez ces commits par message, hash, auteur et chemin."},
	{"Hide picked", "隐藏已拣选", "隱藏已揀選", "取り込み済みを隠す", "Ocultar ya aplicados", "Masquer les commits repris"},
	{"The other side has a commit with the same change, as a cherry-pick leaves it", "另一边有改动相同的提交，例如经过 cherry-pick", "另一邊有變更相同的提交，例如經過 cherry-pick", "反対側に同じ変更のコミットがあります（チェリーピックなど）", "El otro lado tiene un commit con el mismo cambio, como el que deja un cherry-pick", "L’autre côté a un commit avec la même modification, comme après un cherry-pick"},
	{"Base (merge target)", "基准（合入目标）", "基準（合併目標）", "ベース（マージ先）", "Base (destino de la fusión)", "Base (cible de la fusion)"},
	{"Compare (changes to merge)", "对比（待合入的改动）", "比較（待合併的變更）", "比較（マージする変更）", "Comparar (cambios a fusionar)", "Comparer (changements à fusionner)"},
	{"Shows what merging %[1]s into %[2]s would bring in.", "显示将 %[1]s 合入 %[2]s 会带入的改动。", "顯示將 %[1]s 合併到 %[2]s 會帶入的變更。", "%[1]s を %[2]s にマージすると取り込まれる変更を表示します。", "Muestra lo que aportaría fusionar %[1]s en %[2]s.", "Affiche ce qu’apporterait la fusion de %[1]s dans %[2]s."},
	{"Shows every difference from %[1]s to %[2]s, including changes made on either side.", "显示从 %[1]s 到 %[2]s 的全部差异，包括两边各自的改动。", "顯示從 %[1]s 到 %[2]s 的全部差異，包括兩邊各自的變更。", "%[1]s から %[2]s への差分をすべて表示します。両側の変更が含まれます。", "Muestra todas las diferencias de %[1]s a %[2]s, incluidos los cambios de ambos lados.", "Affiche toutes les différences de %[1]s à %[2]s, y compris les changements des deux côtés."},
}

func addCompareCommitsWords(all catalogSet) {
	for _, entry := range compareCommitsTranslations {
		all["zh-Hans"][entry.English] = entry.ZhHans
		all["zh-Hant"][entry.English] = entry.ZhHant
		all["ja"][entry.English] = entry.Japanese
		all["es"][entry.English] = entry.Spanish
		all["fr"][entry.English] = entry.French
	}
}

func init() { register(addCompareCommitsWords) }
