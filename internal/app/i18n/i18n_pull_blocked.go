package i18n

// A pull stopped by uncommitted work, files with nothing to stage, and how many
// recent repositories are kept.
var pullBlockedTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French, Korean string
}{
	{"Details below the list", "详情显示在列表下方", "詳細資料顯示在清單下方", "詳細を一覧の下に表示", "Detalles debajo de la lista", "Détails sous la liste", "세부 정보를 목록 아래에 표시"},
	{"Show the commit details beside the list", "把提交详情显示在列表旁边", "把提交詳細資料顯示在清單旁邊", "コミットの詳細を一覧の横に表示します", "Mostrar los detalles del commit junto a la lista", "Afficher les détails du commit à côté de la liste", "커밋 세부 정보를 목록 옆에 표시합니다"},
	{"Show the commit details below the list", "把提交详情显示在列表下方", "把提交詳細資料顯示在清單下方", "コミットの詳細を一覧の下に表示します", "Mostrar los detalles del commit debajo de la lista", "Afficher les détails du commit sous la liste", "커밋 세부 정보를 목록 아래에 표시합니다"},
	{"Toggle commit details below the list", "切换提交详情在列表下方显示", "切換提交詳細資料在清單下方顯示", "コミットの詳細を一覧の下に表示するか切り替え", "Alternar los detalles del commit debajo de la lista", "Basculer les détails du commit sous la liste", "커밋 세부 정보를 목록 아래에 표시 전환"},
	{"Show commit details below the commit list, or beside it", "把提交详情显示在提交列表下方，或显示在旁边", "把提交詳細資料顯示在提交清單下方，或顯示在旁邊", "コミットの詳細をコミット一覧の下、または横に表示します", "Mostrar los detalles del commit debajo de la lista de commits o junto a ella", "Afficher les détails du commit sous la liste des commits ou à côté", "커밋 세부 정보를 커밋 목록 아래 또는 옆에 표시합니다"},
	{"Highlight author", "高亮这位作者", "醒目顯示此作者", "この作者をハイライト", "Resaltar autor", "Mettre l’auteur en évidence", "작성자 강조"},
	{"No highlight", "取消高亮", "取消醒目顯示", "ハイライトなし", "Sin resaltar", "Sans mise en évidence", "강조 안 함"},
	{"Recent repositories in view", "最近仓库的显示个数", "最近儲存庫的顯示個數", "最近使ったリポジトリの表示数", "Repositorios recientes a la vista", "Dépôts récents visibles", "표시할 최근 저장소 수"},
	{"How many recent repositories Home shows before the list scrolls. Auto shows as many as the window has room for.", "主页一次显示几个最近仓库，其余的滚动查看。“自动”会按窗口空间尽量多显示。", "首頁一次顯示幾個最近儲存庫，其餘的捲動查看。「自動」會依視窗空間盡量多顯示。", "ホームに一度に表示する最近使ったリポジトリの数です。残りはスクロールして表示します。「自動」ではウィンドウに収まるだけ表示します。", "Cuántos repositorios recientes muestra Inicio antes de que haya que desplazar la lista. Auto muestra todos los que caben en la ventana.", "Nombre de dépôts récents affichés sur l’accueil avant de devoir faire défiler la liste. Auto en affiche autant que la fenêtre le permet.", "홈에서 스크롤하지 않고 볼 수 있는 최근 저장소 수입니다. 자동은 창에 들어가는 만큼 표시합니다."},
	{"Recent repositories at most", "最近仓库的保留上限", "最近儲存庫的保留上限", "最近使ったリポジトリの上限", "Máximo de repositorios recientes", "Nombre maximal de dépôts récents", "최근 저장소 최대 개수"},
	{"How many recent repositories are remembered. Pinned ones and those under More always stay. With a lower number, the oldest leave the list the next time you open a repository.", "最多记住多少个最近的仓库。已置顶的和「更多」中的始终保留。调低后，最旧的会在下次打开仓库时移出列表。", "最多記住多少個最近的儲存庫。已釘選的和「更多」中的一律保留。調低後，最舊的會在下次開啟儲存庫時移出清單。", "記憶する最近のリポジトリの数です。ピン留めしたものと「その他」にあるものは常に残ります。減らすと、次にリポジトリを開いたときに古いものから一覧を離れます。", "Cuántos repositorios recientes se recuerdan. Los fijados y los que están en Más se conservan siempre. Con un número menor, los más antiguos salen de la lista la próxima vez que abras un repositorio.", "Nombre de dépôts récents mémorisés. Les dépôts épinglés et ceux placés sous Plus restent toujours. Avec un nombre plus bas, les plus anciens quittent la liste à la prochaine ouverture d’un dépôt.", "기억할 최근 저장소 수입니다. 고정한 저장소와 더 보기에 있는 저장소는 항상 남습니다. 수를 줄이면 다음에 저장소를 열 때 가장 오래된 것부터 목록에서 빠집니다."},
	{"Staged %d files; %d had nothing to stage", "已暂存 %d 个文件；%d 个没有可暂存的内容", "已暫存 %d 個檔案；%d 個沒有可暫存的內容", "%d 件をステージしました。%d 件はステージする内容がありません", "%d archivos preparados; %d no tenían nada que preparar", "%d fichiers indexés ; %d n’avaient rien à indexer", "파일 %d개를 스테이지했습니다. %d개는 스테이지할 내용이 없습니다"},
	{"Git listed them as changed, but they match the last commit once their line endings are converted.", "Git 曾把它们列为已更改，但转换换行符后，它们与上次提交的内容相同。", "Git 曾把它們列為已變更，但轉換換行符後，它們與上次提交的內容相同。", "Git は変更ありと表示していましたが、改行コードを変換すると最後のコミットと同じ内容です。", "Git los mostraba como modificados, pero coinciden con el último commit una vez convertidos los finales de línea.", "Git les signalait comme modifiés, mais ils sont identiques au dernier commit une fois les fins de ligne converties.", "Git이 변경된 것으로 표시했지만, 줄 끝을 변환하면 마지막 커밋과 내용이 같습니다."},
	{"Uncommitted changes stopped the pull", "未提交的更改阻止了拉取", "未提交的變更阻止了拉取", "未コミットの変更によりプルが止まりました", "Los cambios sin confirmar detuvieron el pull", "Des modifications non validées ont bloqué le pull", "커밋하지 않은 변경 때문에 풀이 중단되었습니다"},
	{"The pull has to write these files, which hold work that is not committed. Nothing was changed.", "拉取需要写入以下文件，但其中有尚未提交的内容。没有改动任何文件。", "拉取需要寫入以下檔案，但其中有尚未提交的內容。沒有變更任何檔案。", "プルは次のファイルに書き込む必要がありますが、未コミットの内容があります。ファイルは何も変更されていません。", "El pull tiene que escribir en estos archivos, que contienen trabajo sin confirmar. No se ha modificado nada.", "Le pull doit écrire dans ces fichiers, qui contiennent un travail non validé. Rien n’a été modifié.", "풀이 이 파일들에 써야 하지만, 커밋하지 않은 작업이 들어 있습니다. 아무것도 변경되지 않았습니다."},
	{"Commit, move or delete them, then pull again.", "请先提交、移走或删除它们，再重新拉取。", "請先提交、移走或刪除它們，再重新拉取。", "コミット、移動、または削除してから、もう一度プルしてください。", "Confírmalos, muévelos o elimínalos y vuelve a hacer pull.", "Validez-les, déplacez-les ou supprimez-les, puis relancez le pull.", "커밋하거나 옮기거나 삭제한 다음 다시 풀하세요."},
	{"A pull with rebase needs a working tree without uncommitted changes. Nothing was changed.", "使用变基方式拉取时，工作区不能有未提交的更改。没有改动任何文件。", "使用變基方式拉取時，工作區不能有未提交的變更。沒有變更任何檔案。", "リベースでのプルには、未コミットの変更がない作業ツリーが必要です。ファイルは何も変更されていません。", "Un pull con rebase necesita un árbol de trabajo sin cambios sin confirmar. No se ha modificado nada.", "Un pull avec rebase exige un répertoire de travail sans modification non validée. Rien n’a été modifié.", "리베이스 방식의 풀은 커밋하지 않은 변경이 없는 작업 트리가 필요합니다. 아무것도 변경되지 않았습니다."},
	{"Stash and pull sets your changes aside, pulls, and puts them back. If they conflict with what was pulled, they also stay in the stash.", "「储藏并拉取」会先收起你的更改，拉取后再恢复。如果与拉取的内容冲突，更改还会保留在储藏中。", "「儲藏並拉取」會先收起你的變更，拉取後再還原。如果與拉取的內容衝突，變更還會保留在儲藏中。", "「スタッシュしてプル」は変更をいったん退避し、プルしてから元に戻します。プルした内容と競合した場合は、スタッシュにも残ります。", "Guardar en stash y hacer pull aparta tus cambios, hace el pull y los restaura. Si entran en conflicto con lo recibido, también se quedan en el stash.", "Remiser et faire le pull met vos modifications de côté, fait le pull, puis les remet en place. En cas de conflit, elles restent aussi dans le stash.", "스태시하고 풀은 변경을 잠시 치워 두고 풀한 다음 되돌려 놓습니다. 풀한 내용과 충돌하면 스태시에도 남습니다."},
	{"Stash and pull", "储藏并拉取", "儲藏並拉取", "スタッシュしてプル", "Guardar en stash y hacer pull", "Remiser et faire le pull", "스태시하고 풀"},
	{"Commit first", "先提交", "先提交", "先にコミット", "Confirmar primero", "Valider d’abord", "먼저 커밋"},
	{"Pulled, and your changes are back", "已拉取，你的更改已恢复", "已拉取，你的變更已還原", "プルし、変更を元に戻しました", "Pull hecho; tus cambios están de vuelta", "Pull effectué, vos modifications sont de retour", "풀했고 변경을 되돌려 놓았습니다"},
	{"Pulled, but your changes conflict", "已拉取，但你的更改有冲突", "已拉取，但你的變更有衝突", "プルしましたが、変更が競合しています", "Pull hecho, pero tus cambios tienen conflictos", "Pull effectué, mais vos modifications sont en conflit", "풀했지만 변경이 충돌합니다"},
	{"Resolve the conflicted files in Changes. Your changes are also still in the stash; drop that entry once you are done.", "请在「更改」中解决冲突的文件。你的更改仍保留在储藏中，处理完后可以删除该条目。", "請在「變更」中解決衝突的檔案。你的變更仍保留在儲藏中，處理完後可以刪除該項目。", "「変更」で競合ファイルを解決してください。変更はスタッシュにも残っています。終わったらその項目を削除してください。", "Resuelve los archivos en conflicto en Cambios. Tus cambios siguen también en el stash; elimina esa entrada cuando termines.", "Résolvez les fichiers en conflit dans Modifications. Vos modifications sont aussi conservées dans le stash ; supprimez cette entrée une fois terminé.", "변경에서 충돌한 파일을 해결하세요. 변경은 스태시에도 남아 있으니, 끝나면 그 항목을 삭제하세요."},
}

func init() {
	register(func(all catalogSet) {
		for _, t := range pullBlockedTranslations {
			for language, text := range map[string]string{"zh-Hans": t.ZhHans, "zh-Hant": t.ZhHant, "ja": t.Japanese, "es": t.Spanish, "fr": t.French, "ko": t.Korean} {
				all[language][t.English] = text
			}
		}
	})
}
