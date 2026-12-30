package i18n

// The licenses of the work of others, shown from Settings.
func addLicensesWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Open source licenses": {
			"开源许可",
			"開放原始碼授權",
			"オープンソースライセンス",
			"Licencias de código abierto",
			"Licences open source",
			"오픈 소스 라이선스",
		},
		"Great thanks to": {
			"非常感谢",
			"非常感謝",
			"感謝を込めて",
			"Muchas gracias a",
			"Un grand merci à",
			"감사드립니다",
		},
		"The open source projects lazygitGo is made with": {
			"lazygitGo 用到的开源项目",
			"lazygitGo 用到的開放原始碼專案",
			"lazygitGo を支えるオープンソースプロジェクト",
			"Los proyectos de código abierto con los que se hace lazygitGo",
			"Les projets open source avec lesquels lazygitGo est fait",
			"lazygitGo를 만드는 데 쓰인 오픈 소스 프로젝트",
		},
		"The interface is built with it": {
			"整个界面基于它构建",
			"整個介面以它建構",
			"画面全体がこれで作られています",
			"La interfaz está hecha con él",
			"L’interface est construite avec lui",
			"인터페이스 전체를 이것으로 만들었습니다",
		},
		"Runs some of the Git operations, such as staging, rebasing and stashing": {
			"执行部分 Git 操作，例如暂存、变基和储藏",
			"執行部分 Git 操作，例如暫存、變基和儲藏",
			"ステージ、リベース、スタッシュなど、一部の Git 操作を実行します",
			"Ejecuta parte de las operaciones de Git, como preparar cambios, rebase y stash",
			"Exécute une partie des opérations Git, comme l’indexation, le rebase et le stash",
			"스테이징, 리베이스, 스태시 등 일부 Git 작업을 실행합니다",
		},
		"MyGo's terminal component uses its libghostty": {
			"MyGo 的终端组件使用它的 libghostty",
			"MyGo 的終端機元件使用它的 libghostty",
			"MyGo のターミナル部品がその libghostty を使っています",
			"El componente de terminal de MyGo usa su libghostty",
			"Le composant de terminal de MyGo utilise sa bibliothèque libghostty",
			"MyGo의 터미널 구성 요소가 이 프로젝트의 libghostty를 사용합니다",
		},
		"Its design inspired the terminals, and its rules recognize coding agents": {
			"终端借鉴了它的设计，并用它的规则识别编程 Agent",
			"終端機借鑑了它的設計，並用它的規則辨識程式設計 Agent",
			"ターミナルの設計の参考にし、そのルールでコーディングエージェントを認識しています",
			"Su diseño inspiró los terminales y sus reglas reconocen los agentes de programación",
			"Son design a inspiré les terminaux et ses règles reconnaissent les agents de code",
			"터미널은 이 디자인을 참고했으며, 이 프로젝트의 규칙으로 코딩 에이전트를 인식합니다",
		},
		"View licenses": {
			"查看许可",
			"檢視授權",
			"ライセンスを表示",
			"Ver licencias",
			"Voir les licences",
			"라이선스 보기",
		},
		"The work of others in lazygitGo, with its licenses": {
			"lazygitGo 中用到的他人作品及其许可证",
			"lazygitGo 中用到的他人作品及其授權條款",
			"lazygitGo に含まれる他の作者の成果物とそのライセンス",
			"El trabajo de otros incluido en lazygitGo, con sus licencias",
			"Le travail d’autrui inclus dans lazygitGo, avec ses licences",
			"lazygitGo에 포함된 다른 이들의 저작물과 라이선스",
		},
	})
}

func init() { register(addLicensesWords) }
