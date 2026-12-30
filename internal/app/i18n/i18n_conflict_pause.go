package i18n

// Wording for the toast shown when an operation stops on a conflict.
func conflictPauseTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Git is locked": "Git 已被锁定",
			"Another Git process is running, or one stopped and left a .lock file in the .git folder. Wait for it to finish; if none is running, delete the lock file named in the log.": "另一个 Git 进程正在运行，或有进程中断并在 .git 文件夹中留下了 .lock 文件。请等待其完成；若没有进程在运行，请删除日志中提到的锁文件。",
			"Paused on a conflict": "已在冲突处暂停",
			"Resolve the conflicted files in Changes, then Continue, or Abort to go back.": "请在“更改”中解决冲突文件，然后继续；或中止以返回。",
			"Open Changes": "打开更改",
		},
		"zh-Hant": {
			"Git is locked": "Git 已被鎖定",
			"Another Git process is running, or one stopped and left a .lock file in the .git folder. Wait for it to finish; if none is running, delete the lock file named in the log.": "另一個 Git 處理程序正在執行，或有處理程序中斷並在 .git 資料夾中留下了 .lock 檔案。請等待其完成；若沒有處理程序在執行，請刪除記錄中提到的鎖定檔。",
			"Paused on a conflict": "已在衝突處暫停",
			"Resolve the conflicted files in Changes, then Continue, or Abort to go back.": "請在「變更」中解決衝突檔案，然後繼續；或中止以返回。",
			"Open Changes": "開啟變更",
		},
		"ja": {
			"Git is locked": "Git がロックされています",
			"Another Git process is running, or one stopped and left a .lock file in the .git folder. Wait for it to finish; if none is running, delete the lock file named in the log.": "別の Git プロセスが実行中か、中断したプロセスが .git フォルダーに .lock ファイルを残しています。終了を待ち、実行中のものがなければログに示されたロックファイルを削除してください。",
			"Paused on a conflict": "競合で一時停止しました",
			"Resolve the conflicted files in Changes, then Continue, or Abort to go back.": "「変更」で競合ファイルを解決して続行するか、中止して戻ってください。",
			"Open Changes": "変更を開く",
		},
		"es": {
			"Git is locked": "Git está bloqueado",
			"Another Git process is running, or one stopped and left a .lock file in the .git folder. Wait for it to finish; if none is running, delete the lock file named in the log.": "Otro proceso de Git está en ejecución, o uno se detuvo y dejó un archivo .lock en la carpeta .git. Espera a que termine; si no hay ninguno, elimina el archivo de bloqueo indicado en el registro.",
			"Paused on a conflict": "Pausado por un conflicto",
			"Resolve the conflicted files in Changes, then Continue, or Abort to go back.": "Resuelve los archivos en conflicto en Cambios y continúa, o aborta para volver atrás.",
			"Open Changes": "Abrir Cambios",
		},
		"fr": {
			"Git is locked": "Git est verrouillé",
			"Another Git process is running, or one stopped and left a .lock file in the .git folder. Wait for it to finish; if none is running, delete the lock file named in the log.": "Un autre processus Git est en cours, ou l’un d’eux s’est arrêté en laissant un fichier .lock dans le dossier .git. Attendez sa fin ; s’il n’y en a aucun, supprimez le fichier de verrou indiqué dans le journal.",
			"Paused on a conflict": "Pause sur un conflit",
			"Resolve the conflicted files in Changes, then Continue, or Abort to go back.": "Résolvez les fichiers en conflit dans Modifications, puis continuez, ou abandonnez pour revenir en arrière.",
			"Open Changes": "Ouvrir Modifications",
		},
	}
}

func addConflictPauseWords(all catalogSet) {
	for language, additions := range conflictPauseTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addConflictPauseWords) }
