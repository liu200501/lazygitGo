package i18n

// Going from a symbol to what implements it, its type and its callers, and
// finding one in the whole workspace.
func addCodeNavigationWords(all catalogSet) {
	languages := [6]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"}
	for _, row := range [][7]string{
		{"Go to Implementation", "转到实现", "前往實作", "実装へ移動", "구현으로 이동", "Ir a la implementación", "Aller à l’implémentation"},
		{"Go to Type Definition", "转到类型定义", "前往型別定義", "型定義へ移動", "타입 정의로 이동", "Ir a la definición del tipo", "Aller à la définition du type"},
		{"Show Call Hierarchy", "显示调用层级", "顯示呼叫階層", "呼び出し階層を表示", "호출 계층 보기", "Mostrar la jerarquía de llamadas", "Afficher la hiérarchie des appels"},
		{"Call Hierarchy", "调用层级", "呼叫階層", "呼び出し階層", "호출 계층", "Jerarquía de llamadas", "Hiérarchie des appels"},
		{"Implementations", "实现", "實作", "実装", "구현", "Implementaciones", "Implémentations"},
		{"Type Definitions", "类型定义", "型別定義", "型定義", "타입 정의", "Definiciones de tipo", "Définitions de type"},
		{"No implementations found", "未找到实现", "找不到實作", "実装が見つかりません", "구현을 찾을 수 없습니다", "No se encontraron implementaciones", "Aucune implémentation trouvée"},
		{"No type definition found", "未找到类型定义", "找不到型別定義", "型定義が見つかりません", "타입 정의를 찾을 수 없습니다", "No se encontró la definición del tipo", "Aucune définition de type trouvée"},
		{"No language server is running for this file", "这个文件没有正在运行的语言服务器", "這個檔案沒有正在執行的語言伺服器", "このファイルの言語サーバーは起動していません", "이 파일에 실행 중인 언어 서버가 없습니다", "No hay ningún servidor de lenguaje en marcha para este archivo", "Aucun serveur de langage n’est lancé pour ce fichier"},
		{"The language server of this file does not support this", "这个文件的语言服务器不支持此操作", "這個檔案的語言伺服器不支援此操作", "このファイルの言語サーバーはこの操作に対応していません", "이 파일의 언어 서버는 이 작업을 지원하지 않습니다", "El servidor de lenguaje de este archivo no admite esta acción", "Le serveur de langage de ce fichier ne prend pas en charge cette action"},
		{"The language server could not answer", "语言服务器无法回答", "語言伺服器無法回應", "言語サーバーが応答できませんでした", "언어 서버가 응답하지 못했습니다", "El servidor de lenguaje no pudo responder", "Le serveur de langage n’a pas pu répondre"},
		{"Workspace Symbols", "工作区符号", "工作區符號", "ワークスペースのシンボル", "작업 공간 심볼", "Símbolos del espacio de trabajo", "Symboles de l’espace de travail"},
		{"Functions, types and other symbols of every file", "所有文件中的函数、类型和其他符号", "所有檔案中的函式、型別與其他符號", "すべてのファイルの関数、型、その他のシンボル", "모든 파일의 함수, 타입 및 기타 심볼", "Funciones, tipos y otros símbolos de todos los archivos", "Fonctions, types et autres symboles de tous les fichiers"},
		{"Search workspace symbols", "搜索工作区符号", "搜尋工作區符號", "ワークスペースのシンボルを検索", "작업 공간 심볼 검색", "Buscar símbolos del espacio de trabajo", "Rechercher des symboles de l’espace de travail"},
		{"Type part of a name", "输入名称的一部分", "輸入名稱的一部分", "名前の一部を入力してください", "이름의 일부를 입력하세요", "Escribe parte de un nombre", "Saisissez une partie du nom"},
		{"Open a source file first, so that its language server starts", "请先打开一个源文件，让它的语言服务器启动", "請先開啟一個原始檔，讓它的語言伺服器啟動", "先にソースファイルを開いて、言語サーバーを起動してください", "먼저 소스 파일을 열어 언어 서버를 시작하세요", "Abre antes un archivo de código para que se inicie su servidor de lenguaje", "Ouvrez d’abord un fichier source pour lancer son serveur de langage"},
		{"The running language servers cannot search the workspace", "正在运行的语言服务器无法搜索工作区", "正在執行的語言伺服器無法搜尋工作區", "起動中の言語サーバーはワークスペースを検索できません", "실행 중인 언어 서버는 작업 공간을 검색할 수 없습니다", "Los servidores de lenguaje en marcha no pueden buscar en el espacio de trabajo", "Les serveurs de langage lancés ne peuvent pas chercher dans l’espace de travail"},
		{"Go to %s, %s", "转到 %s，%s", "前往 %s，%s", "%s（%s）へ移動", "%s(%s)(으)로 이동", "Ir a %s, %s", "Aller à %s, %s"},
		{"Who calls a function, and what it calls", "谁调用了函数，以及它调用了什么", "誰呼叫了函式，以及它呼叫了什麼", "関数の呼び出し元と、関数が呼び出すもの", "함수를 호출하는 곳과 함수가 호출하는 것", "Quién llama a una función y a qué llama", "Qui appelle une fonction, et ce qu’elle appelle"},
		{"Callers", "调用者", "呼叫者", "呼び出し元", "호출하는 곳", "Quién la llama", "Appelants"},
		{"Calls made", "它调用的", "它呼叫的", "呼び出し先", "호출 대상", "A quién llama", "Appels effectués"},
		{"No callers found", "未找到调用者", "找不到呼叫者", "呼び出し元が見つかりません", "호출하는 곳을 찾을 수 없습니다", "No se encontraron llamadas", "Aucun appelant trouvé"},
		{"It calls nothing", "它没有调用其他函数", "它沒有呼叫其他函式", "何も呼び出していません", "아무것도 호출하지 않습니다", "No llama a nada", "Elle n’appelle rien"},
		{"No function at the cursor", "光标处没有函数", "游標處沒有函式", "カーソル位置に関数がありません", "커서 위치에 함수가 없습니다", "No hay ninguna función en el cursor", "Aucune fonction sous le curseur"},
		{"Go to symbol in the workspace", "跳转到工作区中的符号", "跳至工作區中的符號", "ワークスペースのシンボルへ移動", "작업 공간의 심볼로 이동", "Ir a un símbolo del espacio de trabajo", "Aller à un symbole de l’espace de travail"},
		{"Find a function, type or other symbol of any file by name", "按名称查找任意文件中的函数、类型或其他符号", "依名稱尋找任意檔案中的函式、型別或其他符號", "任意のファイルの関数、型、その他のシンボルを名前で探す", "모든 파일의 함수, 타입 또는 기타 심볼을 이름으로 찾기", "Busca por nombre una función, un tipo u otro símbolo de cualquier archivo", "Trouve par son nom une fonction, un type ou un autre symbole de n’importe quel fichier"},
		{"Open the Editor first", "请先打开编辑器", "請先開啟編輯器", "先にエディターを開いてください", "먼저 편집기를 여세요", "Abre antes el editor", "Ouvrez d’abord l’éditeur"},
	} {
		for i, language := range languages {
			all[language][row[0]] = row[i+1]
		}
	}
}

func init() { register(addCodeNavigationWords) }
