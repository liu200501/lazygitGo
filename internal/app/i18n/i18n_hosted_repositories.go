package i18n

// Commit signatures, the repositories of a hosting account, and automatic
// merges. Each row is Simplified Chinese, Traditional Chinese, Japanese,
// Korean, Spanish, French.
func hostedRepositoryTranslations() map[string][6]string {
	return map[string][6]string{
		"Verified":          {"已验证", "已驗證", "検証済み", "검증됨", "Verificada", "Vérifiée"},
		"Unknown signer":    {"签名者未知", "簽署者不明", "署名者不明", "알 수 없는 서명자", "Firmante desconocido", "Signataire inconnu"},
		"Signature expired": {"签名已过期", "簽章已過期", "署名の期限切れ", "서명 만료됨", "Firma caducada", "Signature expirée"},
		"Key expired":       {"密钥已过期", "金鑰已過期", "鍵の期限切れ", "키 만료됨", "Clave caducada", "Clé expirée"},
		"Key revoked":       {"密钥已吊销", "金鑰已撤銷", "鍵は失効済み", "키 폐기됨", "Clave revocada", "Clé révoquée"},
		"Bad signature":     {"签名无效", "簽章無效", "不正な署名", "잘못된 서명", "Firma no válida", "Signature invalide"},
		"Signed":            {"已签名", "已簽署", "署名あり", "서명됨", "Firmado", "Signé"},
		"%s signature":      {"%s 签名", "%s 簽章", "%s 署名", "%s 서명", "Firma %s", "Signature %s"},
		"The signature is valid and its key is trusted on this computer.":                                {"签名有效，这台电脑信任它的密钥。", "簽章有效，這台電腦信任它的金鑰。", "署名は有効で、その鍵はこのコンピューターで信頼されています。", "서명이 유효하며 이 컴퓨터에서 해당 키를 신뢰합니다.", "La firma es válida y este equipo confía en su clave.", "La signature est valide et cet ordinateur fait confiance à sa clé."},
		"The signature is valid, but nothing on this computer says whose key it is.":                     {"签名有效，但这台电脑上没有信息能说明密钥属于谁。", "簽章有效，但這台電腦上沒有資訊能說明金鑰屬於誰。", "署名は有効ですが、誰の鍵なのかをこのコンピューターでは確認できません。", "서명은 유효하지만 누구의 키인지 이 컴퓨터에서 확인할 수 없습니다.", "La firma es válida, pero nada en este equipo indica de quién es la clave.", "La signature est valide, mais rien sur cet ordinateur n’indique à qui appartient la clé."},
		"The signature is valid, but has passed its expiry date.":                                        {"签名有效，但已过有效期。", "簽章有效，但已過有效期限。", "署名は有効ですが、有効期限を過ぎています。", "서명은 유효하지만 만료일이 지났습니다.", "La firma es válida, pero ha pasado su fecha de caducidad.", "La signature est valide, mais sa date d’expiration est passée."},
		"The signature is valid, but the key has expired since.":                                         {"签名有效，但密钥后来已过期。", "簽章有效，但金鑰後來已過期。", "署名は有効ですが、その後鍵の期限が切れました。", "서명은 유효하지만 이후 키가 만료되었습니다.", "La firma es válida, pero la clave ha caducado desde entonces.", "La signature est valide, mais la clé a expiré depuis."},
		"The signature is valid, but the owner has revoked the key.":                                     {"签名有效，但密钥已被持有者吊销。", "簽章有效，但金鑰已被持有者撤銷。", "署名は有効ですが、所有者が鍵を失効させています。", "서명은 유효하지만 소유자가 키를 폐기했습니다.", "La firma es válida, pero el propietario ha revocado la clave.", "La signature est valide, mais son propriétaire a révoqué la clé."},
		"The signature does not match the commit. It may have been changed after it was signed.":         {"签名与提交内容不符，提交可能在签名后被改动过。", "簽章與提交內容不符，提交可能在簽署後被改動過。", "署名がコミットの内容と一致しません。署名後に変更された可能性があります。", "서명이 커밋 내용과 일치하지 않습니다. 서명 후 변경되었을 수 있습니다.", "La firma no coincide con el commit. Puede que se haya modificado después de firmarlo.", "La signature ne correspond pas au commit. Il a peut-être été modifié après avoir été signé."},
		"Git cannot check SSH signatures until gpg.ssh.allowedSignersFile names a file of trusted keys.": {"Git 还无法核对 SSH 签名：需要先在 gpg.ssh.allowedSignersFile 里指定一个可信公钥文件。", "Git 還無法核對 SSH 簽章：需要先在 gpg.ssh.allowedSignersFile 裡指定一個受信任公鑰檔案。", "SSH 署名を確認するには、信頼する鍵のファイルを gpg.ssh.allowedSignersFile に指定してください。", "SSH 서명을 확인하려면 gpg.ssh.allowedSignersFile에 신뢰하는 키 파일을 지정해야 합니다.", "Git no puede comprobar firmas SSH hasta que gpg.ssh.allowedSignersFile indique un archivo de claves de confianza.", "Git ne peut pas vérifier les signatures SSH tant que gpg.ssh.allowedSignersFile n’indique pas un fichier de clés de confiance."},
		"It could not be checked on this computer. Usually the signer's public key is missing.":          {"这台电脑无法核对它，通常是因为缺少签名者的公钥。", "這台電腦無法核對它，通常是因為缺少簽署者的公鑰。", "このコンピューターでは確認できませんでした。多くの場合、署名者の公開鍵がないためです。", "이 컴퓨터에서 확인할 수 없습니다. 보통 서명자의 공개 키가 없기 때문입니다.", "No se pudo comprobar en este equipo. Normalmente falta la clave pública del firmante.", "Impossible de la vérifier sur cet ordinateur. En général, la clé publique du signataire manque."},
		"Choose from your account…":                                                                      {"从我的账号中选择…", "從我的帳號中選擇…", "アカウントから選ぶ…", "내 계정에서 선택…", "Elegir de tu cuenta…", "Choisir depuis votre compte…"},
		"List the repositories of your GitHub, GitLab or Gitea account":                                  {"列出你在 GitHub、GitLab 或 Gitea 上的仓库", "列出你在 GitHub、GitLab 或 Gitea 上的儲存庫", "GitHub、GitLab、Gitea アカウントのリポジトリを一覧表示", "GitHub, GitLab 또는 Gitea 계정의 저장소 목록 보기", "Lista los repositorios de tu cuenta de GitHub, GitLab o Gitea", "Liste les dépôts de votre compte GitHub, GitLab ou Gitea"},
		"Choose a repository":                {"选择仓库", "選擇儲存庫", "リポジトリを選択", "저장소 선택", "Elegir un repositorio", "Choisir un dépôt"},
		"Close and return to the clone form": {"关闭并返回克隆窗口", "關閉並返回複製視窗", "閉じてクローン画面に戻る", "닫고 클론 창으로 돌아가기", "Cerrar y volver al formulario de clonación", "Fermer et revenir au formulaire de clonage"},
		"Read the list again":                {"重新读取列表", "重新讀取清單", "一覧を再読み込み", "목록 다시 읽기", "Volver a leer la lista", "Relire la liste"},
		"Search by name or description":      {"按名称或描述搜索", "依名稱或描述搜尋", "名前または説明で検索", "이름 또는 설명으로 검색", "Buscar por nombre o descripción", "Rechercher par nom ou description"},
		"Search repositories":                {"搜索仓库", "搜尋儲存庫", "リポジトリを検索", "저장소 검색", "Buscar repositorios", "Rechercher des dépôts"},
		"The %d most recent repositories are listed. For another one, enter its address in the clone form.": {"这里只列出最近的 %d 个仓库。要克隆其他仓库，请在克隆窗口里输入地址。", "這裡只列出最近的 %d 個儲存庫。要複製其他儲存庫，請在複製視窗裡輸入位址。", "最近の %d 件のリポジトリを表示しています。それ以外は、クローン画面にアドレスを入力してください。", "최근 저장소 %d개만 표시됩니다. 다른 저장소는 클론 창에 주소를 입력하세요.", "Se muestran los %d repositorios más recientes. Para otro, escribe su dirección en el formulario de clonación.", "Les %d dépôts les plus récents sont affichés. Pour un autre, saisissez son adresse dans le formulaire de clonage."},
		"This account has no repositories": {"这个账号下没有仓库", "這個帳號下沒有儲存庫", "このアカウントにリポジトリはありません", "이 계정에 저장소가 없습니다", "Esta cuenta no tiene repositorios", "Ce compte n’a aucun dépôt"},
		"No matching repositories":         {"没有匹配的仓库", "沒有符合的儲存庫", "一致するリポジトリはありません", "일치하는 저장소가 없습니다", "No hay repositorios que coincidan", "Aucun dépôt correspondant"},
		"Choose %s":                        {"选择 %s", "選擇 %s", "%s を選択", "%s 선택", "Elegir %s", "Choisir %s"},
		"Private":                          {"私有", "私人", "非公開", "비공개", "Privado", "Privé"},
		"Fork":                             {"Fork", "Fork", "フォーク", "포크", "Fork", "Fork"},
		"Archived":                         {"已归档", "已封存", "アーカイブ済み", "보관됨", "Archivado", "Archivé"},
		"Account":                          {"账号", "帳號", "アカウント", "계정", "Cuenta", "Compte"},
		"Address type":                     {"地址类型", "位址類型", "アドレスの種類", "주소 유형", "Tipo de dirección", "Type d’adresse"},
		"HTTPS uses your credential helper, SSH your key": {"HTTPS 使用你的凭据助手，SSH 使用你的密钥", "HTTPS 使用你的認證輔助程式，SSH 使用你的金鑰", "HTTPS は認証情報ヘルパーを、SSH は鍵を使います", "HTTPS는 자격 증명 도우미를, SSH는 키를 사용합니다", "HTTPS usa tu gestor de credenciales; SSH, tu clave", "HTTPS utilise votre assistant d’identification, SSH votre clé"},
		"Create online…": {"在线创建…", "線上建立…", "オンラインで作成…", "온라인에서 만들기…", "Crear en línea…", "Créer en ligne…"},
		"Create a repository on GitHub, GitLab or Gitea and add it here":   {"在 GitHub、GitLab 或 Gitea 上创建仓库，并添加到这里", "在 GitHub、GitLab 或 Gitea 上建立儲存庫，並新增到這裡", "GitHub、GitLab、Gitea にリポジトリを作成して、ここに追加します", "GitHub, GitLab 또는 Gitea에 저장소를 만들고 여기에 추가합니다", "Crea un repositorio en GitHub, GitLab o Gitea y lo añade aquí", "Crée un dépôt sur GitHub, GitLab ou Gitea et l’ajoute ici"},
		"Create a repository online":                                       {"在线创建仓库", "線上建立儲存庫", "オンラインにリポジトリを作成", "온라인에 저장소 만들기", "Crear un repositorio en línea", "Créer un dépôt en ligne"},
		"Close Create a repository online":                                 {"关闭“在线创建仓库”窗口", "關閉「線上建立儲存庫」視窗", "「オンラインにリポジトリを作成」を閉じる", "‘온라인에 저장소 만들기’ 닫기", "Cerrar «Crear un repositorio en línea»", "Fermer « Créer un dépôt en ligne »"},
		"Creates it on your hosting service and adds it here as a remote.": {"在托管平台上创建，并作为远程添加到当前仓库。", "在代管平台上建立，並作為遠端新增到目前的儲存庫。", "ホスティングサービスに作成し、このリポジトリのリモートとして追加します。", "호스팅 서비스에 만들고 이 저장소의 원격으로 추가합니다.", "Lo crea en tu servicio de alojamiento y lo añade aquí como remoto.", "Le crée sur votre service d’hébergement et l’ajoute ici comme dépôt distant."},
		"Owner":                  {"所有者", "擁有者", "所有者", "소유자", "Propietario", "Propriétaire"},
		"Description (optional)": {"描述（可选）", "描述（選填）", "説明（任意）", "설명(선택 사항)", "Descripción (opcional)", "Description (facultatif)"},
		"Visibility":             {"可见范围", "可見範圍", "公開範囲", "공개 범위", "Visibilidad", "Visibilité"},
		"Internal: anyone signed in to the server": {"内部：登录该服务器的人都能看到", "內部：登入該伺服器的人都能看到", "内部: サーバーにサインインしている人なら誰でも", "내부: 서버에 로그인한 모든 사람", "Interno: cualquiera con sesión en el servidor", "Interne : toute personne connectée au serveur"},
		"Public: anyone can see it":                {"公开：所有人都能看到", "公開：所有人都能看到", "公開: 誰でも閲覧できます", "공개: 누구나 볼 수 있음", "Público: cualquiera puede verlo", "Public : tout le monde peut le voir"},
		"Create and push":                          {"创建并推送", "建立並推送", "作成してプッシュ", "만들고 푸시", "Crear y hacer push", "Créer et pousser"},
		"Creating the repository…":                 {"正在创建仓库…", "正在建立儲存庫…", "リポジトリを作成中…", "저장소를 만드는 중…", "Creando el repositorio…", "Création du dépôt…"},
		"Reading the account…":                     {"正在读取账号…", "正在讀取帳號…", "アカウントを読み込み中…", "계정을 읽는 중…", "Leyendo la cuenta…", "Lecture du compte…"},
		"Created the repository":                   {"已创建仓库", "已建立儲存庫", "リポジトリを作成しました", "저장소를 만들었습니다", "Repositorio creado", "Dépôt créé"},
		"Your account or token is not allowed to list or create repositories here. The token needs repo access on GitHub, api on GitLab, or write:user and write:repository on Gitea.": {"你的账号或令牌无权在这里列出或创建仓库。令牌需要的权限：GitHub 为 repo，GitLab 为 api，Gitea 为 write:user 和 write:repository。", "你的帳號或權杖無權在這裡列出或建立儲存庫。權杖需要的權限：GitHub 為 repo，GitLab 為 api，Gitea 為 write:user 和 write:repository。", "このアカウントまたはトークンには、ここでリポジトリを一覧表示・作成する権限がありません。トークンには GitHub では repo、GitLab では api、Gitea では write:user と write:repository が必要です。", "이 계정이나 토큰으로는 여기에서 저장소를 나열하거나 만들 수 없습니다. 토큰에 GitHub는 repo, GitLab은 api, Gitea는 write:user와 write:repository 권한이 필요합니다.", "Tu cuenta o token no puede listar ni crear repositorios aquí. El token necesita acceso repo en GitHub, api en GitLab, o write:user y write:repository en Gitea.", "Votre compte ou jeton n’est pas autorisé à lister ou créer des dépôts ici. Le jeton nécessite l’accès repo sur GitHub, api sur GitLab, ou write:user et write:repository sur Gitea."},
		"Auto-merge…":       {"自动合并…", "自動合併…", "自動マージ…", "자동 병합…", "Fusión automática…", "Fusion automatique…"},
		"Auto-merge":        {"自动合并", "自動合併", "自動マージ", "자동 병합", "Fusionar automáticamente", "Fusionner automatiquement"},
		"Auto-merge %s":     {"自动合并 %s", "自動合併 %s", "%s を自動マージ", "%s 자동 병합", "Fusionar automáticamente %s", "Fusionner automatiquement %s"},
		"Cancel auto-merge": {"取消自动合并", "取消自動合併", "自動マージを取り消す", "자동 병합 취소", "Cancelar fusión automática", "Annuler la fusion automatique"},
		"Have the server merge it once the required checks pass":                                     {"必需的检查通过后，由服务器自动合并", "必要的檢查通過後，由伺服器自動合併", "必須チェックが通ったら、サーバーが自動でマージします", "필수 검사가 통과하면 서버가 자동으로 병합합니다", "El servidor la fusiona cuando pasen las comprobaciones obligatorias", "Le serveur la fusionne dès que les vérifications requises réussissent"},
		"Keep the server from merging the chosen request by itself":                                  {"不再让服务器自动合并选中的请求", "不再讓伺服器自動合併選取的請求", "選択したリクエストをサーバーが自動でマージしないようにします", "선택한 요청을 서버가 자동으로 병합하지 않게 합니다", "Evita que el servidor fusione por su cuenta la solicitud elegida", "Empêche le serveur de fusionner lui-même la requête choisie"},
		"The request will not merge by itself any more":                                              {"已取消自动合并", "已取消自動合併", "自動マージを取り消しました", "자동 병합을 취소했습니다", "La solicitud ya no se fusionará automáticamente", "La requête ne sera plus fusionnée automatiquement"},
		"The server will merge the request by itself":                                                {"已设为自动合并", "已設為自動合併", "自動マージを設定しました", "자동 병합을 설정했습니다", "El servidor fusionará la solicitud automáticamente", "Le serveur fusionnera la requête automatiquement"},
		"The server merges it as soon as the required checks pass. You can cancel until then.":       {"必需的检查一通过，服务器就会合并。在那之前随时可以取消。", "必要的檢查一通過，伺服器就會合併。在那之前隨時可以取消。", "必須チェックが通りしだい、サーバーがマージします。それまでは取り消せます。", "필수 검사가 통과하는 즉시 서버가 병합합니다. 그전까지는 취소할 수 있습니다.", "El servidor la fusiona en cuanto pasen las comprobaciones obligatorias. Hasta entonces puedes cancelarlo.", "Le serveur la fusionne dès que les vérifications requises réussissent. Vous pouvez annuler jusque-là."},
		"The server merges this by itself once the required checks pass.":                            {"必需的检查通过后，服务器会自动合并。", "必要的檢查通過後，伺服器會自動合併。", "必須チェックが通ると、サーバーが自動でマージします。", "필수 검사가 통과하면 서버가 자동으로 병합합니다.", "El servidor la fusionará automáticamente cuando pasen las comprobaciones obligatorias.", "Le serveur la fusionnera automatiquement dès que les vérifications requises réussiront."},
		"The checks have finished meanwhile. Look at the result, then merge":                         {"检查刚刚已经结束，请先看结果再合并", "檢查剛剛已經結束，請先看結果再合併", "その間にチェックが終わりました。結果を確認してからマージしてください", "그사이 검사가 끝났습니다. 결과를 확인한 뒤 병합하세요", "Las comprobaciones han terminado mientras tanto. Mira el resultado y después fusiona", "Les vérifications se sont terminées entre-temps. Consultez le résultat, puis fusionnez"},
		"Merge pull request automatically":                                                           {"自动合并拉取请求", "自動合併拉取請求", "プルリクエストを自動マージ", "풀 리퀘스트 자동 병합", "Fusionar pull request automáticamente", "Fusionner automatiquement la pull request"},
		"Have the server merge the chosen request once its checks pass":                              {"检查通过后，由服务器自动合并选中的请求", "檢查通過後，由伺服器自動合併選取的請求", "チェックが通ったら、選択したリクエストをサーバーが自動でマージします", "검사가 통과하면 선택한 요청을 서버가 자동으로 병합합니다", "El servidor fusiona la solicitud elegida cuando pasen sus comprobaciones", "Le serveur fusionne la requête choisie dès que ses vérifications réussissent"},
		"Cancel automatic merge":                                                                     {"取消自动合并", "取消自動合併", "自動マージを取り消す", "자동 병합 취소", "Cancelar la fusión automática", "Annuler la fusion automatique"},
		"Clone from your account":                                                                    {"从我的账号克隆", "從我的帳號複製", "アカウントからクローン", "내 계정에서 클론", "Clonar desde tu cuenta", "Cloner depuis votre compte"},
		"Choose one of your GitHub, GitLab or Gitea repositories":                                    {"选择你在 GitHub、GitLab 或 Gitea 上的仓库", "選擇你在 GitHub、GitLab 或 Gitea 上的儲存庫", "GitHub、GitLab、Gitea にある自分のリポジトリから選びます", "GitHub, GitLab 또는 Gitea의 내 저장소 중에서 선택합니다", "Elige uno de tus repositorios de GitHub, GitLab o Gitea", "Choisissez un de vos dépôts GitHub, GitLab ou Gitea"},
		"Create it on GitHub, GitLab or Gitea for this one, and push to it":                          {"为当前仓库在 GitHub、GitLab 或 Gitea 上创建对应仓库并推送", "為目前的儲存庫在 GitHub、GitLab 或 Gitea 上建立對應儲存庫並推送", "このリポジトリ用に GitHub、GitLab、Gitea へ作成し、プッシュします", "이 저장소용으로 GitHub, GitLab 또는 Gitea에 만들고 푸시합니다", "Lo crea en GitHub, GitLab o Gitea para este repositorio y hace push", "Le crée sur GitHub, GitLab ou Gitea pour ce dépôt et y pousse"},
		"This repository cannot be changed here":                                                     {"无法在这里更改这个仓库", "無法在這裡變更這個儲存庫", "ここではこのリポジトリを変更できません", "여기에서는 이 저장소를 변경할 수 없습니다", "Este repositorio no se puede modificar aquí", "Ce dépôt ne peut pas être modifié ici"},
		"Your online repositories, in the app":                                                       {"在应用里管理在线仓库", "在應用程式裡管理線上儲存庫", "オンラインのリポジトリをアプリから", "온라인 저장소를 앱에서", "Tus repositorios en línea, en la app", "Vos dépôts en ligne, dans l’app"},
		"Clone from a list of your GitHub, GitLab or Gitea repositories, or put a local one online.": {"从 GitHub、GitLab 或 Gitea 的仓库列表里直接克隆，也能把本地仓库发布上去。", "從 GitHub、GitLab 或 Gitea 的儲存庫清單裡直接複製，也能把本機儲存庫發布上去。", "GitHub、GitLab、Gitea の一覧から選んでクローン。ローカルのリポジトリの公開もできます。", "GitHub, GitLab, Gitea 저장소 목록에서 골라 클론하거나 로컬 저장소를 온라인에 올리세요.", "Clona desde la lista de tus repositorios de GitHub, GitLab o Gitea, o sube uno local.", "Clonez depuis la liste de vos dépôts GitHub, GitLab ou Gitea, ou mettez-en un local en ligne."},
		"Commit signatures": {"提交签名", "提交簽章", "コミットの署名", "커밋 서명", "Firmas de commits", "Signatures des commits"},
		"A signed commit says whether its GPG or SSH signature holds, and whose it is.": {"已签名的提交会显示 GPG 或 SSH 签名是否有效，以及是谁签的。", "已簽署的提交會顯示 GPG 或 SSH 簽章是否有效，以及是誰簽的。", "署名付きコミットに、GPG・SSH 署名が有効か、誰の署名かを表示します。", "서명된 커밋에 GPG 또는 SSH 서명이 유효한지, 누구의 서명인지 표시합니다.", "Un commit firmado indica si su firma GPG o SSH es válida y de quién es.", "Un commit signé indique si sa signature GPG ou SSH est valide et à qui elle est."},
		"The issue was not created":                {"议题未创建", "議題未建立", "課題を作成できませんでした", "이슈를 만들지 못했습니다", "La incidencia no se creó", "Le ticket n’a pas été créé"},
		"The filter suggestions could not be read": {"无法读取筛选建议", "無法讀取篩選建議", "フィルターの候補を読み込めませんでした", "필터 제안을 읽지 못했습니다", "No se pudieron leer las sugerencias del filtro", "Impossible de lire les suggestions de filtre"},
		"Your organizations could not be read":     {"无法读取你的组织列表", "無法讀取你的組織清單", "所属する組織を読み込めませんでした", "조직 목록을 읽지 못했습니다", "No se pudieron leer tus organizaciones", "Impossible de lire vos organisations"},
		"Part of the request could not be read":    {"请求的部分内容无法读取", "請求的部分內容無法讀取", "リクエストの一部を読み込めませんでした", "요청의 일부를 읽지 못했습니다", "No se pudo leer parte de la solicitud", "Une partie de la requête n’a pas pu être lue"},
		"Part of this request could not be read.":  {"此请求有部分内容无法读取。", "此請求有部分內容無法讀取。", "このリクエストの一部を読み込めませんでした。", "이 요청의 일부를 읽지 못했습니다.", "No se pudo leer parte de esta solicitud.", "Une partie de cette requête n’a pas pu être lue."},
	}
}

func addHostedRepositoriesWords(all catalogSet) {
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range hostedRepositoryTranslations() {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addHostedRepositoriesWords) }
