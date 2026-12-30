package app

import (
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
)

var traditionalChineseEditorMessages = sync.OnceValue(func() *mdeditor.Messages {
	m := mdeditor.DefaultMessages()
	m.Document, m.Placeholder, m.RawMarkdown = "Markdown 文件", "開始寫作…", "Markdown 原始碼"
	m.Source, m.SourceTip, m.EditorButton, m.EditorTip = "原始碼", "顯示 Markdown 原始碼", "編輯器", "返回編輯器"
	m.PreparingSource = "正在準備 Markdown 原始碼…"
	m.Words, m.Characters, m.WordsOf, m.CharactersOf = "%d 字", "%d 個字元", "%d / %d 字", "%d / %d 個字元"
	m.EmojiList = "表情符號"
	m.Find, m.FindPlaceholder, m.ReplacePlaceholder = "尋找", "尋找", "取代為"
	m.ReplaceOne, m.ReplaceAll = "取代", "全部取代"
	m.MatchCase, m.WholeWord, m.UseRegex = "區分大小寫", "全字拼寫", "規則運算式"
	m.PreviousMatch, m.NextMatch, m.CloseFind = "上一個", "下一個", "關閉尋找"
	m.ToggleReplace, m.NoMatches, m.InvalidRegex = "顯示取代", "沒有結果", "運算式無效"
	m.MatchCount, m.MatchCountMore = "第 %d 個，共 %d 個", "第 %d 個，共 %d+ 個"
	m.Formula, m.FormulaPreview, m.EmptyFormula = "公式", "公式預覽", "空白公式"
	m.GoToFootnote, m.GoToReference, m.NoHeadings = "前往註腳", "返回參照位置", "目錄：尚無標題"
	m.FocusMode, m.TypewriterMode = "專注模式", "打字機模式"
	m.GoToHeading, m.SearchHeadings, m.NoMatchingHeadings = "前往標題", "搜尋標題", "沒有符合的標題"
	m.GoBack, m.GoForward = "返回", "前進"
	m.PreviewImage, m.PreviousImage, m.NextImage, m.ClosePreview = "預覽圖片", "上一張", "下一張", "關閉預覽"

	m.Formatting, m.DocumentActions = "格式", "文件動作"
	m.CopyMarkdown, m.DownloadMarkdown = "複製 Markdown", "下載 Markdown"
	m.Undo, m.Redo = "復原", "重做"
	m.ParagraphStyle, m.Body, m.Heading = "段落樣式", "內文", "標題 %d"
	m.List, m.BulletList, m.NumberedList, m.TaskList = "清單", "項目符號清單", "編號清單", "工作清單"
	m.Blockquote, m.CodeBlock = "引用", "程式碼區塊"
	m.Bold, m.Italic, m.Strikethrough, m.InlineCode = "粗體", "斜體", "刪除線", "行內程式碼"
	m.Underline, m.Highlight, m.Link = "底線", "螢光筆", "連結"
	m.Superscript, m.Subscript = "上標", "下標"
	m.AlignLeft, m.AlignCenter, m.AlignRight, m.Justify = "靠左對齊", "置中對齊", "靠右對齊", "左右對齊"
	m.AddImage, m.Add = "新增圖片", "新增"
	m.ZoomOut, m.ZoomLevel, m.ResetZoom, m.ZoomIn = "縮小", "縮放比例", "重設縮放", "放大"
	m.LineHeight = "行高"
	m.FontSize = "字型大小"

	m.LinkURL, m.Apply, m.Open, m.Remove, m.Cancel = "網址", "套用", "開啟", "移除", "取消"

	m.TurnInto, m.CodeInline, m.TextAndHighlight = "轉換成", "程式碼", "文字和螢光筆色彩"
	m.SelectionFormatting = "選取範圍格式"
	m.HighlightColor, m.SetHighlightColor, m.DefaultYellow = "螢光筆色彩", "設定螢光筆色彩", "預設黃色"
	m.TextColor, m.BackgroundColor = "文字色彩", "背景色彩"
	m.TextColorName, m.BackgroundColorName, m.Default = "%s文字", "%s背景", "預設"
	m.Colors = mdeditor.ColorNames{Gray: "灰色", Brown: "棕色", Orange: "橙色", Yellow: "黃色", Green: "綠色",
		Blue: "藍色", Purple: "紫色", Pink: "粉紅色", Red: "紅色"}

	m.PlainText, m.CodeLanguageOf, m.ChangeCodeLanguage = "純文字", "程式碼語言：%s", "變更程式碼語言"
	m.OtherLanguage, m.CodeLanguage, m.Language = "其他語言…", "程式碼語言", "語言"

	m.BlockMenu, m.BlockMenuTip = "區塊選單和拖曳", "按一下開啟選項，按住拖曳。"
	m.BlockColor, m.BlockTurnInto, m.ResetFormatting = "色彩", "轉換成", "清除格式"
	m.DuplicateNode, m.CopyToClipboard, m.CopyAnchorLink = "複製區塊", "複製到剪貼簿", "複製錨點連結"
	m.CopyCode, m.CodeCopied = "複製程式碼", "已複製"
	m.FoldSection, m.UnfoldSection = "收合章節", "展開章節"
	m.PlayMedia, m.PauseMedia, m.SeekMedia = "播放", "暫停", "播放位置"
	m.EditDiagram, m.RenderDiagram = "編輯", "渲染"
	m.PlaybackSpeed, m.MuteMedia, m.UnmuteMedia, m.VolumeMedia = "播放速度", "靜音", "取消靜音", "音量"
	m.FullScreenMedia, m.ExitFullScreen, m.LoopMedia, m.PlayRemoteMedia = "全螢幕", "結束全螢幕", "循環播放", "播放來自 %s 的內容"
	m.Delete, m.InsertBlockBelow = "刪除", "在下方插入區塊"
	m.SlashStyle, m.SlashFilterHint, m.SlashFilter = "樣式", "篩選…", "篩選"
	m.TableOfContents, m.DocumentOutline, m.InsertBlock = "目錄", "文件大綱", "插入區塊"
	m.Blocks = []mdeditor.SlashItem{
		{Title: "內文", Description: "一般段落", Keywords: "text plain body 內文 文字 段落", Kind: mdeditor.SlashText},
		{Title: "標題 1", Description: "大標題", Keywords: "h1 title heading 標題 大標題", Kind: mdeditor.SlashHeading, Level: 1},
		{Title: "標題 2", Description: "中標題", Keywords: "h2 heading 標題 中標題", Kind: mdeditor.SlashHeading, Level: 2},
		{Title: "標題 3", Description: "小標題", Keywords: "h3 heading 標題 小標題", Kind: mdeditor.SlashHeading, Level: 3},
		{Title: "項目符號清單", Description: "項目符號清單項目", Keywords: "bullet unordered 項目符號 清單 列表", Kind: mdeditor.SlashBullet},
		{Title: "編號清單", Description: "編號清單項目", Keywords: "number ordered 編號 清單 列表", Kind: mdeditor.SlashNumbered},
		{Title: "工作", Description: "待辦事項", Keywords: "todo check task 工作 待辦", Kind: mdeditor.SlashTask},
		{Title: "引用", Description: "引用區塊", Keywords: "quote 引用 引文", Kind: mdeditor.SlashQuote},
		{Title: "程式碼", Description: "圍欄式程式碼區塊", Keywords: "code pre monospace 程式碼 程式 區塊", Kind: mdeditor.SlashCode},
		{Title: "表格", Description: "選擇列數和欄數", Keywords: "table 表格", Kind: mdeditor.SlashTable},
		{Title: "分隔線", Description: "水平分隔線", Keywords: "divider rule hr separator 分隔線", Kind: mdeditor.SlashRule},
		{Title: "圖片", Description: "選擇一張圖片", Keywords: "image picture photo upload 圖片 照片", Kind: mdeditor.SlashImage},
		{Title: "提示框", Description: "醒目提示的備註", Keywords: "callout note alert info 提示 備註", Kind: mdeditor.SlashCallout, Callout: "NOTE"},
		{Title: "公式", Description: "TeX 公式", Keywords: "math equation latex tex 數學 公式", Kind: mdeditor.SlashMath},
		{Title: "註腳", Description: "文件末尾的註解", Keywords: "footnote reference 註腳 註解", Kind: mdeditor.SlashFootnote},
		{Title: "目錄", Description: "連到各標題的連結", Keywords: "toc contents outline 目錄 大綱", Kind: mdeditor.SlashContents},
	}

	m.TableSize, m.Rows, m.Columns = "表格大小", "列數", "欄數"
	m.NumberOfRows, m.NumberOfColumns, m.InsertTable = "列數", "欄數", "插入表格"
	m.TableActions, m.AddRowAbove, m.AddRowBelow = "表格動作", "在上方插入列", "在下方插入列"
	m.AddColumnLeft, m.AddColumnRight = "在左側插入欄", "在右側插入欄"
	m.ContentWidth, m.ContentWidthDefault, m.ResetContentWidth = "文字寬度", "自動", "恢復預設文字寬度"
	m.DeleteRow, m.DeleteColumn, m.DeleteTable = "刪除列", "刪除欄", "刪除表格"
	m.AlignColumnLeft, m.AlignColumnCenter, m.AlignColumnRight = "整欄靠左對齊", "整欄置中", "整欄靠右對齊"

	m.AlignImageLeft, m.AlignImageCenter, m.AlignImageRight = "圖片靠左", "圖片置中", "圖片靠右"
	m.OriginalSize, m.ReplaceImage, m.DeleteImage = "原始大小", "取代圖片", "刪除圖片"
	m.DownloadImage = "下載圖片"
	m.ResizeImageLeft, m.ResizeImageRight = "從左側調整圖片大小", "從右側調整圖片大小"

	m.AddImageDialog, m.AddImagesDialog, m.AndMore = "新增圖片", "新增 %d 張圖片", "以及其他 %d 張"
	m.CopyIntoFolder, m.ImageFolder = "複製到資料夾", "圖片資料夾"
	m.FolderHint, m.FolderCreated = "相對於文件所在的資料夾，不存在時會自動建立。", "不存在時會自動建立，文件中的連結會保持相對路徑。"
	m.NameByContent, m.DontAskAgain = "依內容命名（同一張圖片只存一份）", "以後直接新增，不再詢問"
	m.Settings, m.Done, m.Save, m.AddWithoutAsking = "設定", "完成", "儲存", "新增時不再詢問"
	m.FolderNote = "用於之後貼上的圖片和複製進來的檔案，已新增的會留在原處。"
	m.DocumentImages, m.SearchImages, m.NoImages = "這份文件中的圖片（%d）", "搜尋圖片", "尚無圖片"
	m.UnnamedImage, m.ShowInDocument, m.EditImage = "未命名圖片", "在文件中定位", "編輯名稱和位址"
	m.ImageName, m.ImageAddress = "名稱", "位址"
	m.NotAnImage, m.ImagesBusy = "%s 不是圖片", "圖片仍在新增中"
	m.AddFilesDialog, m.CopyDropped = "新增 %d 個檔案", "將拖入的檔案複製到資料夾"
	m.NotMarkdown = "%s 不是 Markdown 檔案"
	m.ImageTooLarge = "剪貼簿中的圖片太大"
	m.FilesSkipped = "已略過 %d 個不是圖片的檔案"

	m.LinkPreview, m.CopyLink, m.EditLink, m.RemoveLink = "連結預覽", "複製連結", "編輯連結", "移除連結"
	m.NoSuchHeading = "沒有對應的標題"
	m.CheckSpelling, m.IgnoreWord, m.LearnWord, m.NoSuggestions = "檢查拼字", "忽略", "加入字典", "沒有建議"
	m.SortAscending, m.SortDescending = "遞增排序", "遞減排序"
	m.CopyFiles, m.CopyFilesHint = "複製", "副本和文件放在一起，移動或傳送文件時可以一併帶走。"
	m.LinkFiles, m.LinkFilesHint = "連結", "文件指向原來的檔案，它們必須留在原處。"
	m.AddFileDialog, m.AddingFiles = "新增檔案", "正在新增檔案…"
	m.ReadOnlyFiles, m.FilesInSource = "這份文件是唯讀的，無法新增檔案", "請先返回編輯器再新增檔案"
	return &m
})
