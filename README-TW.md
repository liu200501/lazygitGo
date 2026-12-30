<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo 圖示">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>極速、功能豐富的原生 Git 與 Jujutsu 用戶端，內建為程式開發 Agent 打造的終端機</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="docs/release.svg"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>下載</b></a> ·
  <a href="#安裝">安裝</a> ·
  <a href="#功能">功能</a> ·
  <a href="README.md">English</a> ·
  <a href="README-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/demo/terminals.gif" alt="在分割的終端機窗格裡執行程式開發 Agent，旁邊就是儲存庫">
</p>

<p align="center">
  <img src="docs/demo/demo.gif" alt="lazygitGo 使用示範">
</p>

## lazygitGo 是什麼？

Git 和 [Jujutsu（jj）](https://github.com/jj-vcs/jj) 的原生桌面用戶端，在超大儲存庫上依然輕快、省記憶體：開啟 Linux 核心（150 萬個提交）macOS 上只要 25 ms，Windows 上約 120 ms，使用不到 100 MB。

提交圖、按行暫存、在差異旁解決衝突、審查 PR，程式碼編輯器和終端機都在同一個視窗裡。SSH 主機、Docker 或 Podman 容器以及 WSL 裡的儲存庫也能開啟。

它還能變成你喜歡的樣子，讓每天的工作和開發多一點樂趣：30 多套主題，從飄雪到水墨山水的 14 種動態背景，也可以把自己的圖片放在面板後面。顏色、字型、圓角和間距都能調，還能[自己做主題和特效](#按你的習慣)。

## 介面截圖

點一下圖片可以查看原圖。圖中的飄雪、天燈、水墨山水、中世紀領地、櫻花和落葉是 14 種[背景特效](#按你的習慣)中的六種。

<table>
  <tr>
    <td colspan="2" valign="top"><a href="docs/screenshots/Terminals.png"><img src="docs/screenshots/Terminals.png" alt="終端機：程式開發 Agent 在分割窗格裡執行，旁邊就是儲存庫的改動"></a><br><sub><b>終端機</b>：程式開發 Agent 在分割窗格裡執行，旁邊就是儲存庫的改動</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Changes.png"><img src="docs/screenshots/Changes.png" alt="改動：在差異旁按檔案、程式碼區塊或行暫存"></a><br><sub><b>改動</b>：在差異旁按檔案、程式碼區塊或行暫存</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Graph.png"><img src="docs/screenshots/Graph.png" alt="提交圖：沿著一條分支線看歷史，旁邊就是提交的差異"></a><br><sub><b>提交圖</b>：沿著一條分支線看歷史，旁邊就是提交的差異</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Code.png"><img src="docs/screenshots/Code.png" alt="編輯器：檔案分割顯示、行內追溯，側邊是終端機"></a><br><sub><b>編輯器</b>：檔案分割顯示、行內追溯，側邊是終端機</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/PR.png"><img src="docs/screenshots/PR.png" alt="拉取請求：描述、提交、改動和檢查"></a><br><sub><b>拉取請求</b>：描述、提交、改動和檢查</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Issue.png"><img src="docs/screenshots/Issue.png" alt="議題：在程式碼旁搜尋、閱讀和留言"></a><br><sub><b>議題</b>：在程式碼旁搜尋、閱讀和留言</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Homepage.png"><img src="docs/screenshots/Homepage.png" alt="首頁：開啟資料夾、SSH 主機、容器或 WSL"></a><br><sub><b>首頁</b>：開啟資料夾、SSH 主機、容器或 WSL</sub></td>
  </tr>
  <tr>
    <td colspan="2" valign="top"><a href="docs/screenshots/Light_theme.png"><img src="docs/screenshots/Light_theme.png" alt="淺色主題：每個頁面都支援，圖中是拉取請求的改動"></a><br><sub><b>淺色主題</b>：每個頁面都支援，圖中是拉取請求的改動</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Light_ink.png"><img src="docs/screenshots/Light_ink.png" alt="水墨山水·日：淺色主題下的背景特效"></a><br><sub><b>水墨山水·日</b>：淺色主題下的背景特效</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Dark_ink.png"><img src="docs/screenshots/Dark_ink.png" alt="水墨山水·夜：同一特效在深色主題下的樣子"></a><br><sub><b>水墨山水·夜</b>：同一特效在深色主題下的樣子</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Snow.png"><img src="docs/screenshots/Snow.png" alt="飄雪：審查拉取請求時，雪在視窗裡落下、積起來"></a><br><sub><b>飄雪</b>：審查拉取請求時，雪在視窗裡落下、積起來</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Medieval.png"><img src="docs/screenshots/Medieval.png" alt="中世紀領地：村莊、城堡，還有住在那裡的人"></a><br><sub><b>中世紀領地</b>：村莊、城堡，還有住在那裡的人</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/cherry_blossom_1.png"><img src="docs/screenshots/cherry_blossom_1.png" alt="櫻花·仰望：站在樹下抬頭，看花瓣飄落"></a><br><sub><b>櫻花·仰望</b>：站在樹下抬頭，看花瓣飄落</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/cherry_blossom_2.png"><img src="docs/screenshots/cherry_blossom_2.png" alt="櫻花·平視：花瓣從眼前飄過，鋪滿地面"></a><br><sub><b>櫻花·平視</b>：花瓣從眼前飄過，鋪滿地面</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/leaves_1.png"><img src="docs/screenshots/leaves_1.png" alt="落葉·仰望：頭頂是楓樹枝葉，背後是天空"></a><br><sub><b>落葉·仰望</b>：頭頂是楓樹枝葉，背後是天空</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/leaves_2.png"><img src="docs/screenshots/leaves_2.png" alt="落葉·平視：秋天的樹林，地上積著厚厚的落葉"></a><br><sub><b>落葉·平視</b>：秋天的樹林，地上積著厚厚的落葉</sub></td>
  </tr>
</table>

## lazygitGo 與 Lazygit

**[Lazygit](https://github.com/jesseduffield/lazygit) 負責許多核心 Git 操作，lazygitGo 在此之上做成了一個完整的桌面用戶端。** Lazygit 是一款很受歡迎的 Git 終端機介面工具；我們把它久經考驗的命令程式碼作為 Go 函式庫編譯進應用程式，你不需要另外安裝。

**在 Lazygit 的操作之上**

| | Lazygit 負責執行 | lazygitGo 增加了 |
| --- | --- | --- |
| **提交** | 暫存、取消暫存、捨棄、修訂、fixup、revert，以及按行暫存背後的修補檔處理 | 在視覺化差異裡跨程式碼區塊選行、直接改程式碼，提交前提醒金鑰和大檔案 |
| **歷史** | 互動式變基、改說明、壓縮、捨棄、重排、cherry-pick | 改寫前預覽影響、視覺化變基計畫、吸收、透過安全日誌找回 |
| **分支** | 簽出、合併、快轉、擷取、拉取 | 合併前預測衝突、在提交圖裡拖曳合併或變基、推送前審查、分支堆疊同步、批次操作 |
| **儲藏、標籤、工作樹、子模組** | 基礎命令 | 各自的頁面、搜尋和篩選，新建工作樹時帶上改動和 `.env` |

**lazygitGo 還提供**

- **審查與議題：** 在應用程式裡處理拉取請求、CI 日誌和議題。
- **寫程式碼：** 帶語言伺服器的編輯器、Markdown 編輯器，以及自研的 Flit 搜尋引擎。
- **看懂歷史：** 提交圖、逐行追溯、行與函式的歷史，還能搜尋改動過的程式碼。
- **同時管理多個儲存庫：** 工作台和概覽。
- **在哪裡都能工作：** 終端機、SSH 主機、Docker 和 Podman 容器、WSL。
- **提前把關：** 鉤子在提交或推送之前先做檢查。
- **超大儲存庫：** 載入過程專門為上百萬提交的歷史最佳化。
- **Jujutsu：** 支援 jj 儲存庫，由 `jj` 本身執行。
- **自己的外觀：** 主題、動態背景特效，還能把自己的圖片放在面板後面。
- **7 種介面語言：** 简体中文、繁體中文、English、日本語、한국어等。

## Git 用戶端比較

下表是我們對常見工作流的主觀評價。我們尚未對六款用戶端進行同條件實測，具體功能可能因版本和方案而異。

🟢 強項 · 🟡 部分覆蓋或有限制 · ⚪ 非主要能力 · — 未確認原生支援 · ? 待評估

| 能力 | lazygitGo | GitKraken | Fork | Tower | GitHub Desktop | Lazygit |
| --- | :---: | :---: | :---: | :---: | :---: | :---: |
| Git 基礎操作 | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 | 🟢 |
| 高階歷史改寫 | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 | 🟢 |
| 按行暫存 | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 |
| 操作恢復 | 🟢 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| PR 與議題管理 | 🟢 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| 多儲存庫管理 | 🟢 | 🟢 | 🟡 | 🟡 | 🟡 | 🟡 |
| 遠端開發環境 | 🟢 | 🟡 | ⚪ | ⚪ | ⚪ | 🟡 |
| Jujutsu 支援 | 🟢 | — | — | — | — | — |
| 內建程式碼編輯器 | 🟢 | 🟡 | 🟡 | 🟡 | ⚪ | ⚪ |
| 鍵盤操作 | 🟢 | 🟡 | 🟢 | 🟢 | 🟡 | 🟢 |
| 新手友好度 | ? | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 |
| 企業生態 | 🟡 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| 免費開源 | 🟢 | 🟡 | ⚪ | ⚪ | 🟢 | 🟢 |

## 平台支援

應用程式在各平台上支援的拉取請求（PR）和議題（Issue）功能，均包含自行架設的伺服器。

| | GitHub | GitLab | Gitea / Forgejo | Bitbucket | Gerrit |
| --- | :---: | :---: | :---: | :---: | :---: |
| **拉取請求**：查看、留言、核准、合併 | ✓ | ✓ | ✓ | ✓ | ✓ |
| 新建請求 | ✓ | ✓ | ✓ | ✓ | 推送以供審查 |
| 查看 CI 日誌、重跑檢查 | ✓ | ✓ | ✓ | 僅 Cloud | — |
| 檢查通過後自動合併 | ✓ | ✓ | ✓ | 僅 Data Center | — |
| 跨儲存庫收件匣 | ✓ | ✓ | ✓ | — | — |
| **議題**：列出、搜尋、閱讀、留言、新建、關閉、重開 | ✓ | ✓ | ✓ | — | — |
| 設定議題的標籤、負責人和里程碑 | ✓ | ✓ | ✓ | — | — |

儲存庫還可以指定別的議題平台，例如讓提交裡的 `ABC-123` 連結到 Jira。點一下就能在新工作樹裡開啟請求的程式碼。

## 功能

### 改動與歷史

- **精確提交。** 按行、按程式碼區塊暫存、捨棄或儲藏，直接在差異裡改程式碼，看過的檔案逐個標記為已審閱。提交前發現金鑰、`.env` 或 10 MB 以上的檔案會提醒。
- **差異。** 並排或統一顯示，可以標出移動過的行、隱藏空白改動，圖片顯示改動前後。
- **提交圖。** 按說明、作者、路徑或時間篩選。把一個分支拖到另一個分支上就能合併或變基。任選兩個提交或參照比較。
- **程式碼的來歷。** 逐行追溯（blame）、所選行或某個函式的歷史、跨越重新命名的檔案歷史，找出哪些提交改過某段程式碼，二分搜尋還能自動執行你的測試命令。
- **整理歷史。** 改說明、squash、fixup、捨棄、重排、吸收、cherry-pick、revert，單一或批次；支援互動式變基和 `rebase --onto`。
- **衝突。** 在差異旁對照 Base、Current、Incoming 解決，需要時有分步引導。同樣的衝突再出現時可以沿用上次的解決方式。
- **找回。** 復原、重做、參照日誌，以及**安全日誌**：捨棄的行、硬重設之前的狀態都能找回。

### 拉取請求與議題

- **一個收件匣。** 等你審查的、你發起的和指派給你的請求，所有儲存庫的都在一個清單裡。
- **一次審完。** 先寫好各行的留言和修改建議，再連同結論一起提交。
- **一路到合併。** 新建請求、查看 CI 日誌、重跑失敗的檢查，立即合併或等檢查通過後自動合併。
- **一鍵開啟程式碼。** 在單獨的工作樹裡開啟請求的程式碼，來自復刻（fork）的也行，手邊的工作不受影響。
- **議題。** 在程式碼旁邊閱讀、新建和留言，還能設定標籤、負責人和里程碑。

各平台支援的功能見[平台支援](#平台支援)。

### 分支、工作樹與遠端

- **分支。** 合併前就知道能否快轉、哪些檔案會衝突。可以固定和分組，推送或同步整個分支堆疊，找出已壓縮合併的分支一起刪除。
- **工作樹。** 新建時可以帶上未提交的改動、複製 `.env` 這類被忽略的檔案，並執行一條準備命令。
- **推送前審查。** 先看清提交、檔案和警告，也可以只推送到選定的提交為止。
- **複製與新建。** 從你的 GitHub、GitLab 或 Gitea / Forgejo 帳號裡挑選儲存庫，或把本機儲存庫放到線上。支援完整、blobless、treeless 和淺層複製。
- **無需終端機即可設定。** 首頁會尋找或安裝 Git、詢問你的名字、登入 GitHub，並建立 SSH 金鑰。
- **身分與簽章。** 為資料夾或伺服器單獨設定姓名、電子郵件和簽署金鑰，並驗證 GPG 或 SSH 簽章。
- **Git LFS。** 追蹤、拉取和推送大檔案，預覽後清理舊版本，還能鎖定無法合併的檔案（[詳情（英文）](docs/guide.md#git-lfs)）。

### 程式碼、終端機與遠端主機

- **工作台。** 一個頁面看到本機所有儲存庫及其工作樹和分支，可以搜尋、篩選和比較。
- **編輯器。** 支援 30 多種語言伺服器，大多可以由應用程式下載，提供自動完成、重新命名、快速修正和問題清單。語言伺服器可以用最新版，也可以指定版本；可以插入自己的程式碼片段，用 Prettier、Ruff 或任何命令格式化。Markdown 可以用所見即所得的方式編輯。
- **Markdown。** 輸入 `[[` 自動完成檔案連結，輸入 `@` 自動完成人名或日期；用系統字典檢查拼字，依欄位排序表格，還能把文件連同本機圖片匯出為一個 HTML 檔案。README 的徽章、GIF 和影片顯示得和 GitHub 一樣（[詳情（英文）](docs/guide.md#writing-markdown)）。
- **[Flit 程式碼搜尋](#flit-程式碼搜尋)。** 用文字或正規表示式搜尋本機、SSH 和容器裡的程式碼。你或 AI 助手改檔案時索引隨之更新。
- **終端機。** 基於 [Ghostty](https://github.com/ghostty-org/ghostty) 的核心 libghostty，效能出色。可停靠在視窗任意一邊，支援分頁和分割窗格，分割窗格可以拖到任意位置。關閉應用程式後，終端機可以繼續在背景執行；一個頁面就能管理所有儲存庫的終端機，以及在其中執行的程式開發 Agent。終端機的設計參考了 [herdr](https://github.com/herdrdev/herdr)，它的操作方式很貼合日常開發習慣。判斷 Agent 在做什麼，用的也是 herdr 的識別規則，這些規則採用 Apache 2.0 授權條款（[第三方聲明](THIRD_PARTY_NOTICES.md)）。
- **終端機會回來。** 重啟電腦後，分頁、分割窗格和所在資料夾都會還原，程式開發 Agent 也會接著原來的對話。SSH 主機上只要有 Python 3，斷線後終端機會繼續執行，重連後還能看到斷線期間的輸出。誤關了也不怕，最多保留 48 份之前的版面配置。
- **手不離鍵盤。** 複製模式的按鍵和 vi 一樣；喜歡 tmux 的話，還可以開啟前綴鍵，後面跟的按鍵也能自訂。
- **SSH 與容器。** 在遠端 Linux 主機或執行中的 Docker、Podman 容器裡的資料夾中工作，不用在那邊額外安裝服務（[詳情（英文）](docs/guide.md#repositories-in-containers)）。
- **Windows 上的 WSL。** Git 在發行版內執行，使用它自己的身分、金鑰和鉤子（[詳情（英文）](docs/guide.md#repositories-inside-wsl)）。
- **Jujutsu。** 開啟 `.jj` 儲存庫和共存儲存庫：編輯描述、提交、變基、squash、拆分、吸收和推送書籤（[SSH 限制（英文）](docs/guide.md#jj-repositories)）。

### 融入你的桌面

- **系統通知。** 耗時操作結束、有人請你審查或檢查有了結果時會通知你。操作進行時，Dock 或工作列顯示進度，電腦也不會休眠。
- **連結。** 點一下網頁或聊天裡的 `lazygitgo://` 連結，就能在應用程式裡開啟儲存庫、分支、提交、拉取請求或議題（[格式（英文）](docs/guide.md#open-a-repository-from-a-link)）。
- **隨時喚出。** 用全域快速鍵顯示或隱藏視窗，也可以在登入時自動開啟應用程式。
- **休眠之後。** 斷開的 SSH 和容器連線會重新接上，草稿不會遺失。
- **帶走設定。** 把偏好匯出成檔案，不含密碼和權杖。匯入前能看到會改動什麼，之後也能復原。

### 按你的習慣

- **命令面板與按鍵。** 所有操作、分支、提交、檔案和設定，都能從同一個輸入框找到；按鍵可以修改，也可以加入自己的命令。
- **主題。** 30 多套淺色和深色主題，也可以自己做一套。強調色、字型、圓角、陰影和面板間距都能調。
- **背景特效。** 視窗背後有 14 種動態場景：星星、下雨、會積起來的雪、櫻花、落葉、氣泡、螢火蟲、天燈、極光、隨時段和天氣變化的天空、水墨山水、中世紀領地、電力和花火大會。
- **圖片背景。** 把 PNG、JPEG、GIF、WebP 或 BMP 圖片放在首頁背後，也可以讓開啟的儲存庫同樣顯示。
- **背景穿透面板。** 圖片的濃淡和首頁面板的不透明度都能調，面板可以調到完全透明。點一個按鈕就能只留下背景。
- **自訂特效。** 在內建編輯器裡寫一小段著色器，邊寫邊預覽；也可以複製提示詞讓 AI 來寫。執行前會檢查它是否拖慢顯示卡、是否快速閃爍；特效不能讀取檔案，也不能連上網路（[詳情（英文）](docs/guide.md#your-own-background-effects)）。
- **清爽的首頁。** 不想展示的儲存庫可以移到「更多」裡，它摺疊在最近清單的末尾。
- **7 種語言。** English、简体中文、繁體中文、日本語、한국어、Español 和 Français。

各個工作流的詳細說明見[指南](docs/guide.md)（英文）。

## 為 AI 協作而生

當 AI 寫了你的一部分程式碼，Git 用戶端就是你檢查它、整理它、並在出錯時收回它的地方。lazygitGo 沒有內建模型，也不會把你的程式碼傳給任何 AI 服務。

- **給它空間。** 讓 Agent 在單獨的工作樹裡工作，`.env` 會複製過去，準備命令也會執行。
- **接著聊。** 重啟後，Claude Code、Codex、OpenCode、Pi 和 Grok 會回到原來的對話。Copilot、Cursor、Droid、Qwen Code 等在設定裡裝一個小鉤子後也可以（[詳情（英文）](docs/guide.md#conversations-of-other-agents)）。
- **讓 Agent 互相協作。** 透過 `lazygitgo` 命令，Agent 或腳本可以分割窗格、啟動另一個 Agent、給它派任務並讀取回答。裝上附帶的 skill，Agent 就知道怎麼用（[命令（英文）](docs/guide.md#let-scripts-and-agents-use-the-terminals)）。
- **檢查它。** 看過的檔案標記為已審閱，內容再變就會自動取消標記。還可以只搜尋新增或刪除的行。
- **和它溝通。** 複製 `src/app.go:12-20` 這樣的行位置，或者選中內容、某個函式、一個檔案的改動，直接貼給助手。
- **收回它。** 捨棄單行、程式碼區塊或整個檔案。安全日誌會保留捨棄的行；設為**完整**級別時，整個檔案也會保留。

| 鉤子 | |
| --- | --- |
| **時機** | 推送、提交或刪除分支之前：只通知、先詢問，或直接阻止 |
| **內建檢查** | 約二十項：金鑰和金鑰檔案、衝突標記、大檔案、`wip` 提交、提交訊息格式、受保護分支等 |
| **自訂規則** | 正規表示式、萬用字元、關鍵字、運算式（`total > 20 && !newBranch`）或你自己的命令，例如 linter 或測試 |
| **讓 AI 來寫** | *複製 AI 提示詞*，把傳回的 JSON 貼到 *匯入鉤子*，再用**測試鉤子**在目前分支上試跑 |
| **應用程式之外** | 安裝為 Git 鉤子，腳本和 Agent 的操作也會被檢查。`--no-verify` 仍可跳過，重要分支請在伺服器端保護 |

## 效能

在擁有 153 萬次提交的 Linux 核心儲存庫中，Windows 首次讀取提交圖前 300 條記錄耗時從 1.09 秒降至 **306 ms**，縮短了 **72%**。MyGo 介面測試中，概覽頁的提交清單從 581 ms 提前到 **471 ms** 就緒（3 次中位數，不含應用程式冷啟動）。

以下資料來自 Apple M3 Pro 和 AMD Ryzen 7 9800X3D。Windows 耗時取 `e1f12a2a` 兩輪複測的第二輪，首次讀取另外列出，其餘耗時為熱快取下 5 次的中位數。提交圖加速需要 Git 2.41 及以上版本和 commit-graph 檔案。

| | macOS | Windows |
| --- | ---: | ---: |
| 開啟儲存庫 | 25 ms | 119 ms |
| 載入前 300 條提交 | 31 ms | 56 ms |
| 捲動載入後 300 條提交 | 31 ms | 57 ms |
| 讀取最新提交、檔案清單及首個檔案的差異 | 165 ms | 234 ms |
| 首次讀取提交圖前 300 條記錄 | 726 ms | **306 ms** |
| 開啟儲存庫後的記憶體 | 96 MB | 79 MB |
| 捲動瀏覽 851,200 條提交後的記憶體 | 142 MB | 118 MB |

表中耗時計算到資料可以顯示為止，不含視窗繪製。記憶體為 lazygitGo 行程自身的使用量，不含它啟動的 `git` 行程。兩台機器的應用程式版本和核心提交不同，所以兩列不能單純當作系統之間的比較。[測試方法與其他測量結果（英文）](docs/performance.md#opening-a-very-large-repository)

### Flit 程式碼搜尋

**Flit** 是 lazygitGo 自己的程式碼搜尋引擎，用 Go 編寫，有[獨立的儲存庫](https://github.com/FleetingEcho/flit)。[Flit 是如何工作的](docs/flit-CN.md)

| 在同一個核心儲存庫中返回全部結果 | macOS | Windows |
| --- | ---: | ---: |
| `spin_lock_irqsave`（1.6 萬處符合） | 71 ms | 207 ms |
| `properties`，忽略大小寫（3.9 萬處符合） | 249 ms | 456 ms |
| `内存管理` | 12 ms | 18 ms |
| `static .*_probe\(`，正規表示式 | 259 ms | 462 ms |
| 在 2 GiB 日誌中尋找一個詞 | 25 ms | 36 ms |
| 建立核心索引（約 120 MB） | 12.7 秒 | 19.3 秒 |

[全部查詢、大檔案與測試方法（英文）](docs/performance.md#flit-code-search)

## 安裝

從[發布頁](https://github.com/FleetingEcho/lazygitGo/releases)下載適合你系統的安裝檔。電腦上沒有 [Git](https://git-scm.com/) 也沒關係，首頁會幫你安裝、填寫名字和電子郵件並連接帳號（[說明](docs/guide.md#set-up-git)）。要使用 Jujutsu 儲存庫，還需安裝 [jj](https://github.com/jj-vcs/jj)。

| 系統 | 要求 | 安裝檔 |
| --- | --- | --- |
| macOS | macOS 13 或更高版本 | `.dmg`：Apple 晶片選 `-arm64`，Intel 選 `-amd64`，不帶後綴的兩種都能用（體積約大一倍） |
| Windows（AMD64、ARM64） | Windows 10 或 11 | 安裝程式 |
| Linux（AMD64、ARM64） | GTK 4.14 或更高版本，如 Ubuntu 24.04、Debian 13 或 Fedora 40 | `.deb`（`sudo apt install ./lazygitgo_*.deb`）或壓縮檔 |

**從終端機安裝。** 也可以用腳本完成。它會驗證下載的檔案，只為目前使用者安裝，不需要系統管理員權限。在 macOS 上用這種方式安裝，開啟時不會出現下面說的提示。

```sh
# macOS 和 Linux
curl -fsSL https://github.com/FleetingEcho/lazygitGo/releases/latest/download/install.sh | sh
```

```powershell
# Windows
irm https://github.com/FleetingEcho/lazygitGo/releases/latest/download/install.ps1 | iex
```

**macOS 首次開啟。** 應用程式目前還沒有經過 Apple 公證，macOS 可能提示無法驗證或已損壞，實際並沒有損壞。把它拖進「應用程式」後，到 **系統設定 → 隱私權與安全性** 點一下 **強制打開**，或在終端機執行一次 `xattr -cr /Applications/lazygitGo.app`。自己編譯的應用程式不會彈出提示，見[從原始碼建置](#從原始碼建置)。

然後開啟本機儲存庫，點一下 **SSH 或 Docker** 操作遠端 Linux 主機或 Docker、Podman 容器裡的儲存庫（[詳情（英文）](docs/guide.md#repositories-in-containers)），或在首頁點一下 **複製**。在 Windows 上，WSL 裡的儲存庫用它的 `\\wsl.localhost\...` 路徑像本機資料夾一樣開啟（[詳情（英文）](docs/guide.md#repositories-inside-wsl)）。在終端機裡用 `lazygitgo .` 可以在已執行的視窗中開啟目錄（[詳情（英文）](docs/guide.md#open-a-repository-from-the-terminal)）。首頁和 `lazygitgo` 也接受 `ssh://user@host/path`、`docker://container/path`、`wsl://Ubuntu/path` 這樣的位址。

**更新。** 應用程式會檢查新版本，經你同意後下載並安裝帶簽章的更新。用 `.deb` 安裝的版本會在核對總和檢查碼之後透過 APT 更新。見 **設定 → 更新**。

> **相容性。** 驗證結論只適用於日誌中記錄的 Git 和 SSH 版本。**Git 2.32 目前尚未驗證。** 詳見[版本與能力驗證範圍（英文）](docs/verification.md#version-and-capability-evidence)。

## 鍵盤優先

按 `?` 查看目前面板的說明，按 `F1` 開啟可搜尋的完整快速鍵清單。大寫字母表示 **Shift + 字母**。Git 快速鍵作用於目前取得焦點的面板，文字輸入框保留正常輸入。

| 按鍵 | 操作 |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | 命令面板。以 `@` 開頭找分支，`#` 找提交，`/` 找檔案，`^` 看檔案歷史，`%` 找拉取請求，`~` 找最近的儲存庫，`,` 找設定，`!` 執行 Shell 命令 |
| `Ctrl/Cmd+P` | 在任意頁面尋找檔案 |
| `Ctrl/Cmd+Shift+F` | 在編輯器中搜尋內容 |
| `Space` | 暫存或取消暫存，也適用於選中的差異行 |
| `c` / `Ctrl+Enter` | 在提交表單中編寫 / 提交改動 |
| `p` / `P` | 拉取 / 推送 |
| `z` / `Z` | 復原 / 重做支援的操作 |
| ``Ctrl+` `` | 顯示或隱藏終端機 |
| `Ctrl+Shift+Space` | 終端機裡的複製模式 |

[全部快速鍵（英文）→](docs/guide.md#keyboard)

## 安全設計

- 有重要影響的操作會先說明後果並請求確認；強制推送使用租約保護。
- 歷史編輯與還原都使用 **CAS（比較並交換）** 驗證：現場已變化時會拒絕執行，而不是覆蓋較新的工作。
- **安全日誌**預設保存暫存、捨棄的行、硬重設，以及繼續、跳過和中止操作。**完整**級別會在大多數操作前再加一個還原點，在大型儲存庫裡可能很慢。
- **命令日誌**（`Ctrl+L`）列出應用程式執行過的每條 Git 命令及其輸出。
- 鉤子、自訂命令、格式化程式、二分搜尋的測試和工作樹的準備命令都是**使用者信任的本機命令，不是沙箱**；未經你設定，不會執行任何命令。
- 權杖保存在系統鑰匙圈。當機日誌只留在你的電腦上；**匯出診斷資訊**會產生一份報告，你可以先看過再決定是否分享。

詳見[操作還原與歷史（英文）](docs/guide.md#operation-recovery-history-and-assisted-review)。

## 文件

應用程式內建可搜尋的使用說明，介面的每種語言都有：點一下狀態列上的指南針按鈕。

| | |
| --- | --- |
| [指南](docs/guide.md) | 常用工作流、命令面板、概覽、還原、快速鍵、開發（英文） |
| [Flit 是如何工作的](docs/flit-CN.md) | 程式碼搜尋會索引什麼、查詢如何執行，以及它的限制 |
| [還原](docs/operation-recovery.md) | 還原點、還原前的驗證，以及哪些操作無法復原（英文） |
| [驗證說明](docs/verification.md) | CI 矩陣、已驗證的 Git 版本及其範圍（英文） |
| [效能](docs/performance.md) | 大型儲存庫的重新整理行為與實測資料（英文） |
| [發布說明](docs/releases/) | 各版本的變化（英文） |

本頁的其他內容：[與 Lazygit 的關係](#lazygitgo-與-lazygit) · [Git 用戶端比較](#git-用戶端比較) · [平台支援](#平台支援) · [快速鍵](#鍵盤優先)

## 從原始碼建置

需要 Go **1.27.5** 和 Git。Linux 安裝檔需要 GTK 4.14 或更高版本，以及 AppIndicator。

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
```

**Windows**：按兩下儲存庫根目錄的 [make.cmd](make.cmd) 啟動開發模式，或在 PowerShell、命令提示字元中執行以下命令。首次執行會下載 Go 相依套件。開發時請保持終端機開啟。

```powershell
.\make.cmd
.\make.cmd help
.\make.cmd build
.\make.cmd test PKG=./internal/app RUN=Theme
```

**macOS 和 Linux**：執行 `make` 啟動開發模式，`make help` 查看命令，`make build` 建置到 `build/`。

Windows 無需安裝 Make。把 `make` 換成 `.\make.cmd` 即可使用[同樣的目標](docs/guide.md#development-shortcuts)，包括自動測試改動套件的 `test`。提交拉取請求前，Windows 執行 `.\make.cmd check test`，macOS 和 Linux 執行 `make check test`，並閱讀[貢獻說明](CONTRIBUTING.md#中文)。

所有平台都可直接用 `go tool mygo dev` 啟動，或用 `go tool mygo build` 建置（先執行一次 `go run ./scripts/containerhelper`，產生嵌入應用程式的容器輔助程式）。建置 Windows AMD64 安裝檔可用 `go tool mygo build -platform windows/amd64`。

新增的介面文字需用 `tr(...)` 包裹，並在 `internal/app/i18n/` 的每個語言目錄中補充翻譯。詳見[開發](docs/guide.md#development)與[發布簽章更新](docs/guide.md#publishing-signed-updates)（英文）。

**架構概覽：** 應用程式使用 Go 開發，由 [MyGo](https://github.com/egoist/mygo) 渲染原生介面，Lazygit 提供 Git 命令層。介面負責發起任務並展示儲存庫快照；MyGo 的無視窗測試工具可以模擬點擊、輸入、焦點移動，並檢查版面配置。

## 致謝

非常感謝這些開源專案：[MyGo](https://github.com/egoist/mygo)、[Lazygit](https://github.com/jesseduffield/lazygit)、[Ghostty](https://github.com/ghostty-org/ghostty)、[herdr](https://github.com/herdrdev/herdr)。

---

<p align="center">
  <a href="LICENSE">MIT 授權條款</a> · 基於 <a href="https://github.com/egoist/mygo">MyGo</a> 和 <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> 建置 · <a href="THIRD_PARTY_NOTICES.md">第三方聲明</a> ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">問題回報</a>
</p>
