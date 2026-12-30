package i18n

// The words of the filter dialog of the issues.
func addIssueFilterWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Which state to list. Apply switches to its tab.": {
			"要列出哪种状态。应用后会切换到对应的标签页。",
			"要列出哪種狀態。套用後會切換到對應的分頁。",
			"一覧に表示する状態です。適用するとそのタブに切り替わります。",
			"Qué estado mostrar. Al aplicar se cambia a su pestaña.",
			"L’état à afficher. Appliquer passe à son onglet.",
			"표시할 상태입니다. 적용하면 해당 탭으로 전환됩니다.",
		},
		"Filter issues": {
			"筛选议题",
			"篩選議題",
			"課題を絞り込み",
			"Filtrar incidencias",
			"Filtrer les tickets",
			"이슈 필터",
		},
		"Filter by author, assignee, label, milestone or date": {
			"按作者、经办人、标签、里程碑或日期筛选",
			"依作者、受指派者、標籤、里程碑或日期篩選",
			"作成者、担当者、ラベル、マイルストーン、日付で絞り込み",
			"Filtrar por autor, asignado, etiqueta, hito o fecha",
			"Filtrer par auteur, personne assignée, étiquette, jalon ou date",
			"작성자, 담당자, 라벨, 마일스톤 또는 날짜로 필터링",
		},
		"The title of one milestone": {
			"一个里程碑的标题",
			"一個里程碑的標題",
			"マイルストーンのタイトルを 1 つ",
			"El título de un hito",
			"Le titre d’un jalon",
			"마일스톤 제목 하나",
		},
		"Type or pick a milestone": {
			"输入或选择里程碑",
			"輸入或選擇里程碑",
			"マイルストーンを入力するか、候補から選択",
			"Escribe o elige un hito",
			"Saisir ou choisir un jalon",
			"마일스톤을 입력하거나 선택하세요",
		},
		"Number of comments": {
			"评论数",
			"留言數",
			"コメント数",
			"Número de comentarios",
			"Nombre de commentaires",
			"댓글 수",
		},
		"Only issues updated on or after this date. Leave unset for no limit.": {
			"只显示在此日期或之后更新的议题。留空则不限制。",
			"只顯示在此日期或之後更新的議題。留空則不限制。",
			"この日付以降に更新された課題だけを表示します。未設定なら制限しません。",
			"Muestra solo las incidencias actualizadas en esta fecha o después. Déjalo sin definir para no aplicar ningún límite.",
			"Affiche seulement les tickets mis à jour à cette date ou après. Laissez vide pour ne pas limiter.",
			"이 날짜 이후에 업데이트된 이슈만. 비워 두면 제한이 없습니다.",
		},
		"Only issues updated on or before this date. Leave unset for no limit.": {
			"只显示在此日期或之前更新的议题。留空则不限制。",
			"只顯示在此日期或之前更新的議題。留空則不限制。",
			"この日付以前に更新された課題だけを表示します。未設定なら制限しません。",
			"Muestra solo las incidencias actualizadas en esta fecha o antes. Déjalo sin definir para no aplicar ningún límite.",
			"Affiche seulement les tickets mis à jour à cette date ou avant. Laissez vide pour ne pas limiter.",
			"이 날짜 이전에 업데이트된 이슈만. 비워 두면 제한이 없습니다.",
		},
		"Try another state or search, or clear the filters.": {
			"换一个状态或搜索词，或清除筛选条件。",
			"換一個狀態或搜尋詞，或清除篩選條件。",
			"別の状態や検索語を試すか、絞り込みを解除してください。",
			"Prueba otro estado o búsqueda, o borra los filtros.",
			"Essayez un autre état ou une autre recherche, ou effacez les filtres.",
			"다른 상태나 검색어를 사용하거나 필터를 지워 보세요.",
		},
	})
}

func init() { register(addIssueFilterWords) }
