package i18n

// Formatting and import sorting on save, and code actions that are commands.
func addEditorSaveWords(all catalogSet) {
	const (
		format       = "Format on save"
		formatHint   = "Formats a file you save with the shortcut, with its formatter command or language server. Auto-save does not format."
		organize     = "Organize imports on save"
		organizeHint = "Sorts the imports of a file you save with the shortcut and removes unused ones, when its language server can."
		failed       = "The language server could not run this action"
	)
	for language, words := range map[string]map[string]string{
		"zh-Hans": {
			format: "保存时格式化", formatHint: "用快捷键保存文件时，用它的格式化命令或语言服务器格式化。自动保存不会格式化。",
			organize: "保存时整理 import", organizeHint: "用快捷键保存文件时，由语言服务器排序 import 并删除未使用的（需要语言服务器支持）。",
			failed: "语言服务器无法执行此操作",
		},
		"zh-Hant": {
			format: "儲存時格式化", formatHint: "用快速鍵儲存檔案時，用它的格式化命令或語言伺服器格式化。自動儲存不會格式化。",
			organize: "儲存時整理 import", organizeHint: "用快速鍵儲存檔案時，由語言伺服器排序 import 並刪除未使用的（需要語言伺服器支援）。",
			failed: "語言伺服器無法執行此操作",
		},
		"ja": {
			format: "保存時にフォーマット", formatHint: "ショートカットで保存したファイルを、フォーマッターコマンドまたは言語サーバーで整形します。自動保存では整形しません。",
			organize: "保存時に import を整理", organizeHint: "ショートカットで保存したファイルの import を並べ替え、未使用のものを削除します（言語サーバーが対応している場合）。",
			failed: "言語サーバーはこの操作を実行できませんでした",
		},
		"ko": {
			format: "저장 시 서식 지정", formatHint: "단축키로 저장한 파일을 서식 지정 명령이나 언어 서버로 정리합니다. 자동 저장은 서식을 지정하지 않습니다.",
			organize: "저장 시 import 정리", organizeHint: "단축키로 저장한 파일의 import를 정렬하고 사용하지 않는 것을 제거합니다(언어 서버가 지원하는 경우).",
			failed: "언어 서버가 이 작업을 실행할 수 없습니다",
		},
		"es": {
			format: "Dar formato al guardar", formatHint: "Da formato al archivo que guardas con el atajo, con su comando de formato o su servidor de lenguaje. El guardado automático no da formato.",
			organize: "Organizar los imports al guardar", organizeHint: "Ordena los imports del archivo que guardas con el atajo y quita los que no se usan, si su servidor de lenguaje puede hacerlo.",
			failed: "El servidor de lenguaje no pudo ejecutar esta acción",
		},
		"fr": {
			format: "Formater à l’enregistrement", formatHint: "Formate le fichier que vous enregistrez avec le raccourci, avec sa commande de formatage ou son serveur de langage. L’enregistrement automatique ne formate pas.",
			organize: "Organiser les imports à l’enregistrement", organizeHint: "Trie les imports du fichier que vous enregistrez avec le raccourci et retire ceux qui ne servent pas, si son serveur de langage le permet.",
			failed: "Le serveur de langage n’a pas pu exécuter cette action",
		},
	} {
		for source, translated := range words {
			all[language][source] = translated
		}
	}
}

func init() { register(addEditorSaveWords) }
