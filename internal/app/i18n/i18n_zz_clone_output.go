package i18n

// The words of a clone under way, and of what a cancelled one leaves.
func addCloneOutputWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Elapsed: %s": {
			"已用时 %s",
			"已用時 %s",
			"経過時間：%s",
			"Tiempo transcurrido: %s",
			"Temps écoulé : %s",
			"경과 시간: %s",
		},
		"Show Git output": {
			"显示 Git 输出",
			"顯示 Git 輸出",
			"Git の出力を表示",
			"Mostrar la salida de Git",
			"Afficher la sortie de Git",
			"Git 출력 보기",
		},
		"Hide Git output": {
			"隐藏 Git 输出",
			"隱藏 Git 輸出",
			"Git の出力を隠す",
			"Ocultar la salida de Git",
			"Masquer la sortie de Git",
			"Git 출력 숨기기",
		},
		"Git output": {
			"Git 输出",
			"Git 輸出",
			"Git の出力",
			"Salida de Git",
			"Sortie de Git",
			"Git 출력",
		},
		"Clone cancelled": {
			"已取消克隆",
			"已取消複製",
			"クローンをキャンセルしました",
			"Clonación cancelada",
			"Clonage annulé",
			"클론을 취소했습니다",
		},
		"An unfinished folder is left at %s. Remove it before you clone there again.": {
			"没下载完的文件夹还留在 %s。再次克隆到这里之前，需要先移走它。",
			"未下載完的資料夾還留在 %s。再次複製到這裡之前，需要先移走它。",
			"未完了のフォルダーが %s に残っています。同じ場所にもう一度クローンする前に削除してください。",
			"Queda una carpeta incompleta en %s. Quítala antes de volver a clonar ahí.",
			"Un dossier incomplet reste dans %s. Retirez-le avant d’y cloner à nouveau.",
			"완료되지 않은 폴더가 %s에 남아 있습니다. 같은 위치에 다시 클론하기 전에 제거하세요.",
		},
		"Move to Trash": {
			"移到废纸篓",
			"移到垃圾桶",
			"ゴミ箱に入れる",
			"Mover a la papelera",
			"Mettre à la corbeille",
			"휴지통으로 이동",
		},
		"The unfinished folder is already gone": {
			"没下载完的文件夹已经不在了",
			"未下載完的資料夾已經不在了",
			"未完了のフォルダーはすでにありません",
			"La carpeta incompleta ya no existe",
			"Le dossier incomplet n’existe déjà plus",
			"완료되지 않은 폴더가 이미 없습니다",
		},
		"Could not move the folder to the trash": {
			"无法把文件夹移到废纸篓",
			"無法將資料夾移到垃圾桶",
			"フォルダーをゴミ箱に入れられませんでした",
			"No se pudo mover la carpeta a la papelera",
			"Impossible de mettre le dossier à la corbeille",
			"폴더를 휴지통으로 옮기지 못했습니다",
		},
		"The folder was not moved to the trash": {
			"文件夹没有移到废纸篓",
			"資料夾沒有移到垃圾桶",
			"フォルダーはゴミ箱に入れられていません",
			"La carpeta no se movió a la papelera",
			"Le dossier n’a pas été mis à la corbeille",
			"폴더를 휴지통으로 옮기지 않았습니다",
		},
		"It has changed since the clone was cancelled. Check it and remove it yourself.": {
			"取消克隆之后它又有变化。请检查后自行删除。",
			"取消複製之後它又有變化。請檢查後自行刪除。",
			"クローンのキャンセル後に変更されています。確認してからご自身で削除してください。",
			"Ha cambiado desde que se canceló la clonación. Revísala y elimínala tú.",
			"Il a changé depuis l’annulation du clonage. Vérifiez-le et supprimez-le vous-même.",
			"클론을 취소한 뒤 변경되었습니다. 확인한 후 직접 삭제하세요.",
		},
		"Moved the unfinished folder to the trash": {
			"已把没下载完的文件夹移到废纸篓",
			"已將未下載完的資料夾移到垃圾桶",
			"未完了のフォルダーをゴミ箱に入れました",
			"Carpeta incompleta movida a la papelera",
			"Dossier incomplet mis à la corbeille",
			"완료되지 않은 폴더를 휴지통으로 옮겼습니다",
		},
	})
}

func init() { register(addCloneOutputWords) }
