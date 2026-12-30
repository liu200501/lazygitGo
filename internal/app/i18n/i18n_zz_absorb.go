package i18n

// The words of the absorb preview and the other history tools. Ones the catalogs already have are kept.
var absorbTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Korean, Spanish, French string
}{
	{"Absorb staged changes", "吸收暂存的修改", "吸收暫存的修改", "ステージした変更を取り込む", "스테이지한 변경 흡수", "Absorber los cambios preparados", "Absorber les modifications indexées"},
	{"Put each staged change into the commit that last touched those lines, after a preview", "预览后，把每处暂存修改放进最后改过这些行的提交", "預覽後，把每處暫存修改放進最後改過這些行的提交", "プレビュー後、ステージした各変更をその行を最後に変更したコミットに入れます", "미리 본 뒤, 스테이지한 각 변경을 해당 줄을 마지막으로 바꾼 커밋에 넣습니다", "Tras una vista previa, pone cada cambio preparado en el commit que tocó esas líneas por última vez", "Après un aperçu, place chaque modification indexée dans le commit qui a touché ces lignes en dernier"},
	{"Stage the changes to absorb first.", "请先暂存要吸收的修改。", "請先暫存要吸收的修改。", "先に取り込む変更をステージしてください。", "먼저 흡수할 변경을 스테이지하세요.", "Primero prepara los cambios que quieras absorber.", "Indexez d’abord les modifications à absorber."},
	{"No commit here can take the changes. Commits already pushed are left out unless you include them.", "没有可接收这些修改的提交。已推送的提交默认不包含，需要时请勾选。", "沒有可接收這些修改的提交。已推送的提交預設不包含，需要時請勾選。", "変更を取り込めるコミットがありません。プッシュ済みのコミットは、含める指定をしない限り対象外です。", "변경을 넣을 수 있는 커밋이 없습니다. 이미 푸시한 커밋은 포함하도록 선택해야 대상이 됩니다.", "Ningún commit puede recibir los cambios. Los ya enviados se excluyen salvo que los incluyas.", "Aucun commit ne peut recevoir les modifications. Les commits déjà poussés sont exclus sauf si vous les incluez."},
	{"Keep staged", "保留在暂存区", "保留在暫存區", "ステージに残す", "스테이지에 남기기", "Dejar preparado", "Laisser indexé"},
	{"Absorbed %d changes", "已吸收 %d 处修改", "已吸收 %d 處修改", "%d 件の変更を取り込みました", "변경 %d개를 흡수했습니다", "Se absorbieron %d cambios", "%d modifications absorbées"},
	{"Each change goes into the commit that last touched those lines. Files on disk are not changed, and Undo takes it back.", "每处修改会并入最后改过这些行的提交。磁盘上的文件不会改变，可以撤销此操作。", "每處修改會併入最後改過這些行的提交。磁碟上的檔案不會改變，可以復原此操作。", "各変更は、その行を最後に変更したコミットに入ります。ディスク上のファイルは変わらず、元に戻せます。", "각 변경은 해당 줄을 마지막으로 바꾼 커밋에 들어갑니다. 디스크의 파일은 바뀌지 않으며 실행 취소할 수 있습니다.", "Cada cambio va al commit que tocó esas líneas por última vez. Los archivos en disco no cambian y puedes deshacerlo.", "Chaque modification va dans le commit qui a touché ces lignes en dernier. Les fichiers sur disque ne changent pas et vous pouvez annuler."},
	{"Include pushed commits (needs a force push)", "包含已推送的提交（之后需要强制推送）", "包含已推送的提交（之後需要強制推送）", "プッシュ済みのコミットも含める（強制プッシュが必要）", "푸시한 커밋 포함(강제 푸시 필요)", "Incluir commits enviados (requiere push forzado)", "Inclure les commits poussés (nécessite un push forcé)"},
	{"These branches keep pointing at the old commits: %s", "这些分支仍指向旧提交：%s", "這些分支仍指向舊提交：%s", "これらのブランチは古いコミットを指したままになります：%s", "이 브랜치들은 계속 이전 커밋을 가리킵니다: %s", "Estas ramas seguirán apuntando a los commits antiguos: %s", "Ces branches continueront de pointer sur les anciens commits : %s"},
	{"Stay staged (new, deleted, renamed or binary files): %s", "保留在暂存区（新增、删除、重命名或二进制文件）：%s", "保留在暫存區（新增、刪除、重新命名或二進位檔案）：%s", "ステージに残ります（新規・削除・名前変更・バイナリ）：%s", "스테이지에 남습니다(새 파일, 삭제, 이름 변경, 바이너리): %s", "Quedan preparados (archivos nuevos, borrados, renombrados o binarios): %s", "Restent indexés (fichiers nouveaux, supprimés, renommés ou binaires) : %s"},
	{"%d of %d changes go into %d commits", "%[2]d 处修改中的 %[1]d 处将放进 %[3]d 个提交", "%[2]d 處修改中的 %[1]d 處將放進 %[3]d 個提交", "%[2]d 件中 %[1]d 件の変更を %[3]d 個のコミットに入れます", "변경 %[2]d개 중 %[1]d개를 커밋 %[3]d개에 넣습니다", "%d de %d cambios van a %d commits", "%d modifications sur %d vont dans %d commits"},
	{"Absorb", "吸收", "吸收", "取り込む", "흡수", "Absorber", "Absorber"},
	{"Where %s goes", "%s 放到哪里", "%s 放到哪裡", "%s の移動先", "%s을(를) 넣을 곳", "Destino de %s", "Destination de %s"},
	{"Function history", "函数历史", "函式歷史", "関数の履歴", "함수 기록", "Historial de la función", "Historique de la fonction"},
	{"No function found here. Put the cursor inside a function, or on its name.", "这里没有找到函数。请把光标放在函数内部或函数名上。", "這裡沒有找到函式。請把游標放在函式內部或函式名稱上。", "ここに関数が見つかりません。カーソルを関数の中か名前の上に置いてください。", "여기서 함수를 찾지 못했습니다. 커서를 함수 안이나 이름 위에 두세요.", "No se encontró ninguna función aquí. Pon el cursor dentro de una función o sobre su nombre.", "Aucune fonction trouvée ici. Placez le curseur dans une fonction ou sur son nom."},
	{"Compare old and new versions", "对比新旧版本", "比較新舊版本", "新旧の版を比較", "이전 버전과 새 버전 비교", "Comparar versiones antigua y nueva", "Comparer les anciennes et nouvelles versions"},
	{"What a force push does to each commit on the remote.", "强制推送会对远程的每个提交做什么。", "強制推送會對遠端的每個提交做什麼。", "強制プッシュでリモートの各コミットがどうなるか。", "강제 푸시가 원격의 각 커밋에 하는 일입니다.", "Qué hace un push forzado con cada commit del remoto.", "Ce qu’un push forcé fait à chaque commit du dépôt distant."},
	{"There are too many commits to compare one by one.", "提交太多，无法逐个对比。", "提交太多，無法逐一比較。", "コミットが多すぎて一つずつ比較できません。", "커밋이 너무 많아 하나씩 비교할 수 없습니다.", "Hay demasiados commits para compararlos uno a uno.", "Trop de commits pour les comparer un par un."},
	{"Close comparison", "关闭对比", "關閉比較", "比較を閉じる", "비교 닫기", "Cerrar la comparación", "Fermer la comparaison"},
	{"Changed", "已修改", "已修改", "変更", "변경됨", "Modificado", "Modifié"},
	{"Removed from remote", "将从远程移除", "將從遠端移除", "リモートから削除", "원격에서 제거", "Se elimina del remoto", "Retiré du dépôt distant"},
	{"New", "新增", "新增", "新規", "새 커밋", "Nuevo", "Nouveau"},
	{"Unchanged", "未改动", "未變更", "変更なし", "변경 없음", "Sin cambios", "Inchangé"},
	{"Show difference", "查看差异", "檢視差異", "差分を表示", "차이 보기", "Mostrar diferencia", "Afficher la différence"},
	{"Remember conflict resolutions", "记住冲突解决方式", "記住衝突解決方式", "競合の解決を記憶", "충돌 해결 기억", "Recordar resoluciones de conflictos", "Mémoriser les résolutions de conflits"},
	{"Remember conflict resolutions…", "记住冲突解决方式…", "記住衝突解決方式…", "競合の解決を記憶…", "충돌 해결 기억…", "Recordar resoluciones de conflictos…", "Mémoriser les résolutions de conflits…"},
	{"Turn Git's memory of resolved conflicts on or off for this repository", "为此仓库开启或关闭 Git 的冲突解决记忆", "為此儲存庫開啟或關閉 Git 的衝突解決記憶", "このリポジトリで Git の競合解決の記憶を切り替えます", "이 저장소에서 Git의 충돌 해결 기억을 켜거나 끕니다", "Activar o desactivar la memoria de conflictos de Git en este repositorio", "Activer ou désactiver la mémoire des conflits de Git pour ce dépôt"},
	{"Remembering conflict resolutions is off. Turn it on for this repository?", "冲突解决记忆目前关闭。要为此仓库开启吗？", "衝突解決記憶目前關閉。要為此儲存庫開啟嗎？", "競合解決の記憶はオフです。このリポジトリで有効にしますか？", "충돌 해결 기억이 꺼져 있습니다. 이 저장소에서 켤까요?", "La memoria de conflictos está desactivada. ¿Activarla en este repositorio?", "La mémorisation des conflits est désactivée. L’activer pour ce dépôt ?"},
	{"Remembering conflict resolutions is on. Turn it off for this repository?", "冲突解决记忆目前开启。要为此仓库关闭吗？", "衝突解決記憶目前開啟。要為此儲存庫關閉嗎？", "競合解決の記憶はオンです。このリポジトリで無効にしますか？", "충돌 해결 기억이 켜져 있습니다. 이 저장소에서 끌까요?", "La memoria de conflictos está activada. ¿Desactivarla en este repositorio?", "La mémorisation des conflits est activée. La désactiver pour ce dépôt ?"},
	{"Git records how you resolve a conflict and writes the same resolution when that conflict comes back, as in a repeated rebase. The file is left for you to check and mark resolved. This is Git's rerere.", "Git 会记录你如何解决冲突，当同样的冲突再次出现（例如反复变基）时写入相同的结果。文件仍需你检查并标记为已解决。这就是 Git 的 rerere。", "Git 會記錄你如何解決衝突，當同樣的衝突再次出現（例如反覆 rebase）時寫入相同的結果。檔案仍需你檢查並標記為已解決。這就是 Git 的 rerere。", "Git は競合の解決方法を記録し、リベースの繰り返しなどで同じ競合が起きると同じ解決を書き込みます。ファイルは確認して解決済みにする必要があります。これは Git の rerere です。", "Git은 충돌 해결 방법을 기록해 두었다가 반복 리베이스처럼 같은 충돌이 다시 생기면 같은 결과를 씁니다. 파일은 확인한 뒤 해결됨으로 표시해야 합니다. Git의 rerere 기능입니다.", "Git registra cómo resuelves un conflicto y escribe la misma resolución cuando vuelve, como en un rebase repetido. El archivo queda para que lo revises y lo marques como resuelto. Es rerere de Git.", "Git enregistre votre résolution d’un conflit et l’écrit à nouveau quand il revient, comme lors d’un rebase répété. Le fichier reste à vérifier et à marquer comme résolu. C’est rerere de Git."},
	{"Turn on", "开启", "開啟", "有効にする", "켜기", "Activar", "Activer"},
	{"Turn off", "关闭", "關閉", "無効にする", "끄기", "Desactivar", "Désactiver"},
	{"Turned on conflict memory", "已开启冲突记忆", "已開啟衝突記憶", "競合の記憶を有効にしました", "충돌 기억을 켰습니다", "Memoria de conflictos activada", "Mémoire des conflits activée"},
	{"Turned off conflict memory", "已关闭冲突记忆", "已關閉衝突記憶", "競合の記憶を無効にしました", "충돌 기억을 껐습니다", "Memoria de conflictos desactivada", "Mémoire des conflits désactivée"},
	{"Show the conflict again", "重新显示冲突", "重新顯示衝突", "競合を再表示", "충돌 다시 표시", "Volver a mostrar el conflicto", "Réafficher le conflit"},
	{"Write the conflict back into %s?", "要把冲突重新写回 %s 吗？", "要把衝突重新寫回 %s 嗎？", "%s に競合を書き戻しますか？", "%s에 충돌을 다시 쓸까요?", "¿Volver a escribir el conflicto en %s?", "Réécrire le conflit dans %s ?"},
	{"The remembered resolution is forgotten, and any change made to the file since the conflict is replaced.", "记住的解决方式会被遗忘，冲突发生后对该文件所做的修改会被覆盖。", "記住的解決方式會被遺忘，衝突發生後對該檔案所做的修改會被覆蓋。", "記憶した解決は破棄され、競合後にファイルへ加えた変更は置き換えられます。", "기억한 해결 방법은 삭제되며, 충돌 이후 파일에 한 변경은 덮어씁니다.", "Se olvida la resolución recordada y se reemplazan los cambios hechos al archivo desde el conflicto.", "La résolution mémorisée est oubliée et les modifications faites au fichier depuis le conflit sont remplacées."},
	{"Wrote the conflict back", "已重新写回冲突", "已重新寫回衝突", "競合を書き戻しました", "충돌을 다시 썼습니다", "Conflicto reescrito", "Conflit réécrit"},
	{"Not what you want this time? You can resolve it afresh.", "这次不想沿用？可以重新解决。", "這次不想沿用？可以重新解決。", "今回は違う解決にしますか？改めて解決できます。", "이번에는 다르게 하시겠어요? 새로 해결할 수 있습니다.", "¿Esta vez quieres otra cosa? Puedes resolverlo de nuevo.", "Pas cette fois ? Vous pouvez le résoudre à nouveau."},
	{"Git wrote the resolution you used before. Check the file, then mark it resolved.", "Git 已按上次的方式写入解决结果。请检查文件后标记为已解决。", "Git 已按上次的方式寫入解決結果。請檢查檔案後標記為已解決。", "Git が以前の解決を書き込みました。ファイルを確認して解決済みにしてください。", "Git이 이전에 사용한 해결 결과를 썼습니다. 파일을 확인한 뒤 해결됨으로 표시하세요.", "Git escribió la resolución que usaste antes. Revisa el archivo y márcalo como resuelto.", "Git a écrit la résolution utilisée précédemment. Vérifiez le fichier puis marquez-le comme résolu."},
	{"Changed by the merge", "合并时改动", "合併時變更", "マージで変更", "병합에서 변경", "Cambiado en la fusión", "Modifié par la fusion"},
	{"This merge did not keep what merging its parents gives. The difference from its first parent may not show it.", "这个合并的结果与自动合并两个父提交的结果不同。与第一个父提交的差异里不一定看得到。", "這個合併的結果與自動合併兩個父提交的結果不同。與第一個父提交的差異裡不一定看得到。", "このマージは、親を自動マージした結果と異なります。最初の親との差分には表示されない場合があります。", "이 병합 결과는 두 부모를 자동 병합한 것과 다릅니다. 첫 번째 부모와의 차이에는 보이지 않을 수 있습니다.", "Esta fusión no conserva el resultado de fusionar sus padres. La diferencia con el primer padre puede no mostrarlo.", "Cette fusion ne conserve pas le résultat de la fusion de ses parents. La différence avec le premier parent peut ne pas le montrer."},
	{"Ignore whitespace", "忽略空白", "忽略空白", "空白を無視", "공백 무시", "Ignorar espacios", "Ignorer les espaces"},
	{"Find the commits that added, changed or removed a piece of code.", "查找新增、修改或删除过某段代码的提交。", "尋找新增、修改或刪除過某段程式碼的提交。", "コードを追加・変更・削除したコミットを探します。", "코드를 추가, 변경, 삭제한 커밋을 찾습니다.", "Encuentra los commits que añadieron, cambiaron o quitaron un fragmento de código.", "Trouvez les commits qui ont ajouté, modifié ou supprimé un morceau de code."},
	{"Every commit that added or removed a line holding the text, including edits to that line.", "所有新增或删除过含该文本的行的提交，包括对这一行的修改。", "所有新增或刪除過含該文字的行的提交，包括對這一行的修改。", "テキストを含む行を追加・削除したすべてのコミット。その行の編集も含みます。", "텍스트가 있는 줄을 추가하거나 삭제한 모든 커밋이며, 그 줄의 수정도 포함합니다.", "Todos los commits que añadieron o quitaron una línea con el texto, incluidas sus ediciones.", "Tous les commits qui ont ajouté ou supprimé une ligne contenant le texte, y compris ses modifications."},
	{"Only commits where the text became more or less frequent, such as where it first appeared. Takes several lines.", "只列出该文本出现次数增减的提交，例如它第一次出现时。支持多行文本。", "只列出該文字出現次數增減的提交，例如它第一次出現時。支援多行文字。", "テキストの出現回数が増減したコミットのみ（最初に現れた場所など）。複数行も指定できます。", "텍스트의 출현 횟수가 늘거나 준 커밋만 표시합니다(처음 나타난 곳 등). 여러 줄도 가능합니다.", "Solo los commits donde el texto pasó a aparecer más o menos veces, como cuando apareció por primera vez. Admite varias líneas.", "Seulement les commits où le texte est devenu plus ou moins fréquent, comme sa première apparition. Accepte plusieurs lignes."},
	{"The text is matched exactly: spaces, tabs, case and line breaks count.", "按原文精确匹配：空格、Tab、大小写和换行都算数。", "按原文精確比對：空格、Tab、大小寫和換行都算數。", "テキストは完全一致です。空白、タブ、大文字小文字、改行も区別します。", "텍스트를 그대로 일치시킵니다. 공백, 탭, 대소문자, 줄 바꿈을 모두 구분합니다.", "El texto se busca tal cual: cuentan espacios, tabuladores, mayúsculas y saltos de línea.", "Le texte est cherché tel quel : espaces, tabulations, casse et sauts de ligne comptent."},
	{"The text is read as a regular expression.", "输入内容按正则表达式处理。", "輸入內容按正規表示式處理。", "入力は正規表現として扱われます。", "입력한 텍스트를 정규식으로 읽습니다.", "El texto se interpreta como una expresión regular.", "Le texte est lu comme une expression régulière."},
	{"Spacing is ignored: a = 1 also finds a=1 and code wrapped over lines. Case still counts.", "忽略空白：a = 1 也能找到 a=1 和换行书写的代码。仍区分大小写。", "忽略空白：a = 1 也能找到 a=1 和換行書寫的程式碼。仍區分大小寫。", "空白を無視：a = 1 で a=1 や改行されたコードも見つかります。大文字小文字は区別します。", "공백 무시: a = 1로 a=1과 여러 줄에 걸친 코드도 찾습니다. 대소문자는 구분합니다.", "Se ignoran los espacios: a = 1 también encuentra a=1 y código partido en líneas. Las mayúsculas cuentan.", "Espaces ignorés : a = 1 trouve aussi a=1 et le code réparti sur plusieurs lignes. La casse compte."},
	{"Select code in the editor and right-click to search for it.", "在编辑器里选中代码后右键，可直接搜索它。", "在編輯器裡選取程式碼後按右鍵，可直接搜尋它。", "エディターでコードを選択して右クリックすると検索できます。", "편집기에서 코드를 선택하고 오른쪽 클릭하면 바로 검색합니다.", "Selecciona código en el editor y haz clic derecho para buscarlo.", "Sélectionnez du code dans l’éditeur et faites un clic droit pour le chercher."},
	{"Use the filters to search one file or folder, another branch or a date range.", "用筛选器可限定文件或文件夹、其他分支或时间范围。", "用篩選器可限定檔案或資料夾、其他分支或時間範圍。", "フィルターでファイルやフォルダー、別のブランチ、期間に絞れます。", "필터로 파일이나 폴더, 다른 브랜치, 기간을 지정할 수 있습니다.", "Usa los filtros para buscar en un archivo o carpeta, otra rama o un intervalo de fechas.", "Utilisez les filtres pour un fichier ou dossier, une autre branche ou une période."},
	{"This is too much text to search for. Search a part of it, or turn Ignore whitespace off.", "要搜索的文本太长。请只搜其中一部分，或关闭“忽略空白”。", "要搜尋的文字太長。請只搜其中一部分，或關閉「忽略空白」。", "検索するテキストが長すぎます。一部だけを検索するか、「空白を無視」をオフにしてください。", "검색할 텍스트가 너무 깁니다. 일부만 검색하거나 ‘공백 무시’를 끄세요.", "Es demasiado texto para buscar. Busca una parte o desactiva Ignorar espacios.", "Trop de texte à chercher. Cherchez-en une partie ou désactivez « Ignorer les espaces »."},
	{"Text to find in changes. You can paste several lines", "要在改动中查找的文本，可粘贴多行", "要在變更中尋找的文字，可貼上多行", "変更内を検索するテキスト（複数行の貼り付け可）", "변경에서 찾을 텍스트 (여러 줄 붙여넣기 가능)", "Texto a buscar en los cambios. Puedes pegar varias líneas", "Texte à chercher dans les changements. Plusieurs lignes possibles"},
	{"You can paste several lines of code at once. Line breaks and indentation are kept.", "可以一次粘贴多行代码，换行和缩进都会保留。", "可以一次貼上多行程式碼，換行和縮排都會保留。", "複数行のコードをまとめて貼り付けられます。改行とインデントは保持されます。", "여러 줄의 코드를 한 번에 붙여넣을 수 있습니다. 줄 바꿈과 들여쓰기는 유지됩니다.", "Puedes pegar varias líneas de código a la vez. Se conservan los saltos de línea y la sangría.", "Vous pouvez coller plusieurs lignes de code d’un coup. Les sauts de ligne et l’indentation sont conservés."},
	{"Open in a larger editor", "在大编辑框中打开", "在大型編輯框中開啟", "大きなエディターで開く", "큰 편집기에서 열기", "Abrir en un editor más grande", "Ouvrir dans un éditeur plus grand"},
	{"Back to the search", "返回搜索", "返回搜尋", "検索に戻る", "검색으로 돌아가기", "Volver a la búsqueda", "Revenir à la recherche"},
	{"%d lines", "%d 行", "%d 行", "%d 行", "%d줄", "%d líneas", "%d lignes"},
	{"This repository has no remote yet. Click to add one.", "此仓库还没有远程仓库，点击添加。", "此儲存庫還沒有遠端，點擊新增。", "このリポジトリにはリモートがありません。クリックして追加します。", "이 저장소에는 아직 원격이 없습니다. 클릭하여 추가하세요.", "Este repositorio aún no tiene remoto. Haz clic para añadir uno.", "Ce dépôt n’a pas encore de dépôt distant. Cliquez pour en ajouter un."},
	{"Patches and downloads", "补丁与下载", "修補檔與下載", "パッチとダウンロード", "패치 및 다운로드", "Parches y descargas", "Patchs et téléchargements"},
	{"Clean up and discard", "清理与丢弃", "清理與捨棄", "整理と破棄", "정리 및 버리기", "Limpiar y descartar", "Nettoyer et abandonner"},
	{"Sections and files", "分组与文件", "分組與檔案", "セクションとファイル", "섹션 및 파일", "Secciones y archivos", "Sections et fichiers"},
}

func addAbsorbWords(all catalogSet) {
	for _, entry := range absorbTranslations {
		if _, ok := all["zh-Hans"][entry.English]; !ok {
			all["zh-Hans"][entry.English] = entry.ZhHans
		}
		if _, ok := all["zh-Hant"][entry.English]; !ok {
			all["zh-Hant"][entry.English] = entry.ZhHant
		}
		if _, ok := all["ja"][entry.English]; !ok {
			all["ja"][entry.English] = entry.Japanese
		}
		if _, ok := all["ko"][entry.English]; !ok {
			all["ko"][entry.English] = entry.Korean
		}
		if _, ok := all["es"][entry.English]; !ok {
			all["es"][entry.English] = entry.Spanish
		}
		if _, ok := all["fr"][entry.English]; !ok {
			all["fr"][entry.English] = entry.French
		}
	}
}

func init() { register(addAbsorbWords) }
