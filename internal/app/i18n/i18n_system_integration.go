package i18n

// The global shortcut, opening at login, and what is said of a connection the
// computer's sleep ended. Each row is Simplified Chinese, Traditional Chinese,
// Japanese, Korean, Spanish, French.
func systemIntegrationTranslations() map[string][6]string {
	return map[string][6]string{
		"%s could not be registered. The system or another program may already use it.":                     {"无法注册 %s。它可能已被系统或其他程序占用。", "無法註冊 %s。它可能已被系統或其他程式使用。", "%s を登録できませんでした。システムまたは他のプログラムが使用している可能性があります。", "%s을(를) 등록할 수 없습니다. 시스템이나 다른 프로그램에서 이미 사용 중일 수 있습니다.", "No se pudo registrar %s. Puede que ya lo use el sistema u otro programa.", "Impossible d’enregistrer %s. Le système ou un autre programme l’utilise peut-être déjà."},
		"%s is used in almost every program. Choose another shortcut.":                                      {"几乎所有程序都会用到 %s。请选择其他快捷键。", "幾乎所有程式都會用到 %s。請選擇其他快速鍵。", "%s はほとんどのプログラムで使われています。別のショートカットを選んでください。", "%s은(는) 거의 모든 프로그램에서 사용됩니다. 다른 단축키를 선택하세요.", "%s se usa en casi todos los programas. Elige otro atajo.", "%s est utilisé dans presque tous les programmes. Choisissez un autre raccourci."},
		"Hold Ctrl, Alt or the Command or Windows key with it: the shortcut works in every program.":        {"请同时按住 Ctrl、Alt、Command 或 Windows 键：此快捷键在所有程序中都有效。", "請同時按住 Ctrl、Alt、Command 或 Windows 鍵：此快速鍵在所有程式中都有效。", "Ctrl、Alt、Command または Windows キーと組み合わせてください。このショートカットはすべてのプログラムで働きます。", "Ctrl, Alt, Command 또는 Windows 키와 함께 누르세요. 이 단축키는 모든 프로그램에서 작동합니다.", "Combínalo con Ctrl, Alt, Comando o la tecla Windows: el atajo funciona en todos los programas.", "Combinez-la avec Ctrl, Alt, Commande ou la touche Windows : le raccourci fonctionne dans tous les programmes."},
		"It starts hidden in the tray and does not take the focus.":                                         {"启动后隐藏在托盘中，不会抢占焦点。", "啟動後隱藏在系統匣中，不會搶走焦點。", "トレイに隠れた状態で起動し、フォーカスを奪いません。", "트레이에 숨겨진 상태로 시작하며 포커스를 가져가지 않습니다.", "Se inicia oculto en la bandeja y no toma el foco.", "Il démarre masqué dans la zone de notification et ne prend pas le focus."},
		"Something is still running over the old connection. Reconnect once it has ended.":                  {"旧连接上仍有操作在运行。请在其结束后重新连接。", "舊連線上仍有操作在執行。請在其結束後重新連線。", "以前の接続でまだ処理が実行中です。終了してから再接続してください。", "이전 연결에서 아직 작업이 실행 중입니다. 끝난 뒤 다시 연결하세요.", "Todavía hay algo en ejecución en la conexión anterior. Vuelve a conectar cuando termine.", "Une opération est encore en cours sur l’ancienne connexion. Reconnectez-vous une fois qu’elle est terminée."},
		"Start lazygitGo with the computer, ready in the tray":                                              {"随电脑启动 lazygitGo，并在托盘中待命", "隨電腦啟動 lazygitGo，並在系統匣中待命", "コンピューターとともに lazygitGo を起動し、トレイで待機します", "컴퓨터와 함께 lazygitGo를 시작하고 트레이에서 대기합니다", "Inicia lazygitGo con el equipo, listo en la bandeja", "Démarre lazygitGo avec l’ordinateur, prêt dans la zone de notification"},
		"Open lazygitGo when I log in":                                                                      {"登录时打开 lazygitGo", "登入時開啟 lazygitGo", "ログイン時に lazygitGo を開く", "로그인할 때 lazygitGo 열기", "Abrir lazygitGo al iniciar sesión", "Ouvrir lazygitGo à l’ouverture de session"},
		"Global shortcut":                                                                                   {"全局快捷键", "全域快速鍵", "グローバルショートカット", "전역 단축키", "Atajo global", "Raccourci global"},
		"Show or hide lazygitGo from any program":                                                           {"在任何程序中显示或隐藏 lazygitGo", "在任何程式中顯示或隱藏 lazygitGo", "どのプログラムからでも lazygitGo を表示／非表示", "어느 프로그램에서나 lazygitGo 표시 또는 숨기기", "Mostrar u ocultar lazygitGo desde cualquier programa", "Afficher ou masquer lazygitGo depuis n’importe quel programme"},
		"A global shortcut that brings the window to the front, or hides it":                                {"将窗口置于最前或隐藏的全局快捷键", "將視窗移到最前或隱藏的全域快速鍵", "ウィンドウを前面に出す、または隠すグローバルショートカット", "창을 맨 앞으로 가져오거나 숨기는 전역 단축키", "Un atajo global que trae la ventana al frente o la oculta", "Un raccourci global qui met la fenêtre au premier plan ou la masque"},
		"The connection to the container was lost.":                                                         {"与容器的连接已断开。", "與容器的連線已中斷。", "コンテナーとの接続が切断されました。", "컨테이너와의 연결이 끊어졌습니다.", "Se perdió la conexión con el contenedor.", "La connexion au conteneur a été perdue."},
		"The desktop did not accept this shortcut. Its own keyboard settings may allow it.":                 {"桌面环境未接受此快捷键。可在其键盘设置中尝试允许。", "桌面環境未接受此快速鍵。可在其鍵盤設定中嘗試允許。", "デスクトップ環境がこのショートカットを受け付けませんでした。デスクトップのキーボード設定で許可できる場合があります。", "데스크톱 환경이 이 단축키를 받아들이지 않았습니다. 데스크톱의 키보드 설정에서 허용할 수 있습니다.", "El escritorio no aceptó este atajo. Quizá se pueda permitir en sus ajustes de teclado.", "Le bureau n’a pas accepté ce raccourci. Ses réglages de clavier permettent peut-être de l’autoriser."},
		"The shortcut used before could not be restored either.":                                            {"之前使用的快捷键也无法恢复。", "先前使用的快速鍵也無法還原。", "以前のショートカットも復元できませんでした。", "이전에 쓰던 단축키도 복원할 수 없습니다.", "Tampoco se pudo restaurar el atajo anterior.", "Le raccourci précédent n’a pas pu être rétabli non plus."},
		"The system did not accept this change: %s":                                                         {"系统未接受此更改：%s", "系統未接受此變更：%s", "システムがこの変更を受け付けませんでした：%s", "시스템이 이 변경을 받아들이지 않았습니다: %s", "El sistema no aceptó este cambio: %s", "Le système n’a pas accepté ce changement : %s"},
		"The system did not keep this change.":                                                              {"系统未保留此更改。", "系統未保留此變更。", "システムにこの変更が反映されませんでした。", "시스템이 이 변경을 유지하지 않았습니다.", "El sistema no conservó este cambio.", "Le système n’a pas conservé ce changement."},
		"This desktop does not let programs register global shortcuts.":                                     {"此桌面环境不允许程序注册全局快捷键。", "此桌面環境不允許程式註冊全域快速鍵。", "このデスクトップ環境では、プログラムがグローバルショートカットを登録できません。", "이 데스크톱 환경에서는 프로그램이 전역 단축키를 등록할 수 없습니다.", "Este escritorio no permite que los programas registren atajos globales.", "Ce bureau ne permet pas aux programmes d’enregistrer des raccourcis globaux."},
		"This is a development build, which cannot open at login. The installed app can.":                   {"这是开发版本，无法在登录时打开。安装版可以。", "這是開發版本，無法在登入時開啟。安裝版可以。", "これは開発ビルドのため、ログイン時に開けません。インストール版では利用できます。", "개발 빌드라서 로그인할 때 열 수 없습니다. 설치된 앱에서는 가능합니다.", "Esta es una compilación de desarrollo y no puede abrirse al iniciar sesión. La aplicación instalada sí.", "Cette version de développement ne peut pas s’ouvrir à l’ouverture de session. L’application installée le peut."},
		"This system has no tray, so the window opens at login, behind the one you are using.":              {"此系统没有托盘，因此登录时会打开窗口，但位于您正在使用的窗口之后。", "此系統沒有系統匣，因此登入時會開啟視窗，但位於您正在使用的視窗之後。", "このシステムにはトレイがないため、ログイン時にウィンドウが使用中のウィンドウの後ろに開きます。", "이 시스템에는 트레이가 없어 로그인할 때 사용 중인 창 뒤에 창이 열립니다.", "Este sistema no tiene bandeja, así que la ventana se abre al iniciar sesión, detrás de la que estés usando.", "Ce système n’a pas de zone de notification : la fenêtre s’ouvre à l’ouverture de session, derrière celle que vous utilisez."},
		"Your desktop assigned %s to it.":                                                                   {"桌面环境为其分配了 %s。", "桌面環境為其指派了 %s。", "デスクトップ環境が %s を割り当てました。", "데스크톱 환경이 %s을(를) 할당했습니다.", "El escritorio le asignó %s.", "Le bureau lui a attribué %s."},
		"macOS asks for your permission first: allow lazygitGo in System Settings > General > Login Items.": {"macOS 需要先获得您的许可：请在“系统设置 > 通用 > 登录项”中允许 lazygitGo。", "macOS 需要先取得您的許可：請在「系統設定 > 一般 > 登入項目」中允許 lazygitGo。", "macOS の許可が必要です。「システム設定 > 一般 > ログイン項目」で lazygitGo を許可してください。", "macOS에서 먼저 허용해야 합니다. 시스템 설정 > 일반 > 로그인 항목에서 lazygitGo를 허용하세요.", "macOS pide antes tu permiso: permite lazygitGo en Ajustes del Sistema > General > Ítems de inicio.", "macOS demande d’abord votre autorisation : autorisez lazygitGo dans Réglages Système > Général > Ouverture."},
		"Disconnected":                      {"已断开连接", "已中斷連線", "切断されました", "연결 끊김", "Desconectado", "Déconnecté"},
		"Reconnected":                       {"已重新连接", "已重新連線", "再接続しました", "다시 연결됨", "Conexión restablecida", "Reconnecté"},
		"Reconnecting…":                     {"正在重新连接…", "正在重新連線…", "再接続中…", "다시 연결하는 중…", "Reconectando…", "Reconnexion…"},
		"The global shortcut does not work": {"全局快捷键不可用", "全域快速鍵無法使用", "グローバルショートカットを使用できません", "전역 단축키가 작동하지 않습니다", "El atajo global no funciona", "Le raccourci global ne fonctionne pas"},
		"Remove this global shortcut":       {"移除此全局快捷键", "移除此全域快速鍵", "このグローバルショートカットを削除", "이 전역 단축키 제거", "Quitar este atajo global", "Supprimer ce raccourci global"},
	}
}

func addSystemIntegrationWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range systemIntegrationTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addSystemIntegrationWords) }
