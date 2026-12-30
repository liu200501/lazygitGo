package app

import (
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
)

// markdownEditorMessages returns the Markdown editor's own message set for the
// current language. English uses mdeditor's defaults, so it returns nil.
func markdownEditorMessages() *mdeditor.Messages {
	switch currentLanguage {
	case "zh-Hans":
		return chineseEditorMessages()
	case "zh-Hant":
		return traditionalChineseEditorMessages()
	case "ja":
		return japaneseEditorMessages()
	case "ko":
		return koreanEditorMessages()
	case "es":
		return spanishEditorMessages()
	case "fr":
		return frenchEditorMessages()
	}
	return nil
}

var chineseEditorMessages = sync.OnceValue(func() *mdeditor.Messages {
	m := mdeditor.DefaultMessages()
	m.Document, m.Placeholder, m.RawMarkdown = "Markdown 文档", "开始写作…", "Markdown 源码"
	m.Source, m.SourceTip, m.EditorButton, m.EditorTip = "源码", "显示 Markdown 源码", "编辑器", "返回编辑器"
	m.PreparingSource = "正在准备 Markdown 源码…"
	m.Words, m.Characters, m.WordsOf, m.CharactersOf = "%d 字", "%d 字符", "%d / %d 字", "%d / %d 字符"
	m.EmojiList = "表情符号"
	m.Find, m.FindPlaceholder, m.ReplacePlaceholder = "查找", "查找", "替换为"
	m.ReplaceOne, m.ReplaceAll = "替换", "全部替换"
	m.MatchCase, m.WholeWord, m.UseRegex = "区分大小写", "全字匹配", "正则表达式"
	m.PreviousMatch, m.NextMatch, m.CloseFind = "上一个匹配项", "下一个匹配项", "关闭查找"
	m.ToggleReplace, m.NoMatches, m.InvalidRegex = "显示替换", "无匹配项", "表达式无效"
	m.MatchCount, m.MatchCountMore = "第 %d 个，共 %d 个", "第 %d 个，共 %d+ 个"
	m.Formula, m.FormulaPreview, m.EmptyFormula = "公式", "公式预览", "空公式"
	m.GoToFootnote, m.GoToReference, m.NoHeadings = "跳转到脚注", "返回引用处", "目录：还没有标题"
	m.FocusMode, m.TypewriterMode = "专注模式", "打字机模式"
	m.GoToHeading, m.SearchHeadings, m.NoMatchingHeadings = "跳转到标题", "搜索标题", "没有匹配的标题"
	m.GoBack, m.GoForward = "返回", "前进"
	m.PreviewImage, m.PreviousImage, m.NextImage, m.ClosePreview = "预览图片", "上一张", "下一张", "关闭预览"

	m.Formatting, m.DocumentActions = "格式", "文档操作"
	m.CopyMarkdown, m.DownloadMarkdown = "复制 Markdown", "下载 Markdown"
	m.Undo, m.Redo = "撤销", "重做"
	m.ParagraphStyle, m.Body, m.Heading = "段落样式", "正文", "标题 %d"
	m.List, m.BulletList, m.NumberedList, m.TaskList = "列表", "无序列表", "有序列表", "任务列表"
	m.Blockquote, m.CodeBlock = "引用", "代码块"
	m.Bold, m.Italic, m.Strikethrough, m.InlineCode = "加粗", "斜体", "删除线", "行内代码"
	m.Underline, m.Highlight, m.Link = "下划线", "高亮", "链接"
	m.Superscript, m.Subscript = "上标", "下标"
	m.AlignLeft, m.AlignCenter, m.AlignRight, m.Justify = "左对齐", "居中", "右对齐", "两端对齐"
	m.AddImage, m.Add = "添加图片", "添加"
	m.ZoomOut, m.ZoomLevel, m.ResetZoom, m.ZoomIn = "缩小", "缩放比例", "重置缩放", "放大"
	m.LineHeight = "行高"
	m.FontSize = "字体大小"

	m.LinkURL, m.Apply, m.Open, m.Remove, m.Cancel = "网址", "应用", "打开", "移除", "取消"

	m.TurnInto, m.CodeInline, m.TextAndHighlight = "转换为", "代码", "文字和高亮颜色"
	m.SelectionFormatting = "所选内容格式"
	m.HighlightColor, m.SetHighlightColor, m.DefaultYellow = "高亮颜色", "设置高亮颜色", "默认黄色"
	m.TextColor, m.BackgroundColor = "文字颜色", "背景颜色"
	m.TextColorName, m.BackgroundColorName, m.Default = "%s文字", "%s背景", "默认"
	m.Colors = mdeditor.ColorNames{Gray: "灰色", Brown: "棕色", Orange: "橙色", Yellow: "黄色", Green: "绿色",
		Blue: "蓝色", Purple: "紫色", Pink: "粉色", Red: "红色"}

	m.PlainText, m.CodeLanguageOf, m.ChangeCodeLanguage = "纯文本", "代码语言：%s", "更改代码语言"
	m.OtherLanguage, m.CodeLanguage, m.Language = "其他语言…", "代码语言", "语言"

	m.BlockMenu, m.BlockMenuTip = "块菜单和拖动", "单击打开选项，按住并拖动。"
	m.BlockColor, m.BlockTurnInto, m.ResetFormatting = "颜色", "转换为", "清除格式"
	m.DuplicateNode, m.CopyToClipboard, m.CopyAnchorLink = "创建副本", "复制到剪贴板", "复制锚点链接"
	m.CopyCode, m.CodeCopied = "复制代码", "已复制"
	m.FoldSection, m.UnfoldSection = "折叠章节", "展开章节"
	m.PlayMedia, m.PauseMedia, m.SeekMedia = "播放", "暂停", "播放位置"
	m.EditDiagram, m.RenderDiagram = "编辑", "渲染"
	m.PlaybackSpeed, m.MuteMedia, m.UnmuteMedia, m.VolumeMedia = "倍速", "静音", "取消静音", "音量"
	m.FullScreenMedia, m.ExitFullScreen, m.LoopMedia, m.PlayRemoteMedia = "全屏", "退出全屏", "循环播放", "播放来自 %s 的内容"
	m.Delete, m.InsertBlockBelow = "删除", "在下方插入块"
	m.SlashStyle, m.SlashFilterHint, m.SlashFilter = "样式", "筛选…", "筛选"
	m.TableOfContents, m.DocumentOutline, m.InsertBlock = "目录", "文档大纲", "插入块"
	m.Blocks = []mdeditor.SlashItem{
		{Title: "正文", Description: "普通段落", Keywords: "text plain body 段落", Kind: mdeditor.SlashText},
		{Title: "标题 1", Description: "大标题", Keywords: "h1 title heading 一级", Kind: mdeditor.SlashHeading, Level: 1},
		{Title: "标题 2", Description: "中标题", Keywords: "h2 heading 二级", Kind: mdeditor.SlashHeading, Level: 2},
		{Title: "标题 3", Description: "小标题", Keywords: "h3 heading 三级", Kind: mdeditor.SlashHeading, Level: 3},
		{Title: "无序列表", Description: "项目符号列表项", Keywords: "bullet unordered 列表", Kind: mdeditor.SlashBullet},
		{Title: "有序列表", Description: "编号列表项", Keywords: "number ordered 列表", Kind: mdeditor.SlashNumbered},
		{Title: "任务", Description: "待办清单项", Keywords: "todo check task 待办", Kind: mdeditor.SlashTask},
		{Title: "引用", Description: "引用块", Keywords: "quote 引文", Kind: mdeditor.SlashQuote},
		{Title: "代码", Description: "围栏代码块", Keywords: "code pre monospace 代码块", Kind: mdeditor.SlashCode},
		{Title: "表格", Description: "选择行数和列数", Keywords: "table 表", Kind: mdeditor.SlashTable},
		{Title: "分隔线", Description: "水平分隔线", Keywords: "divider rule hr separator", Kind: mdeditor.SlashRule},
		{Title: "图片", Description: "选择一张图片", Keywords: "image picture photo upload 照片", Kind: mdeditor.SlashImage},
		{Title: "提示框", Description: "高亮显示的备注", Keywords: "callout note alert info 备注", Kind: mdeditor.SlashCallout, Callout: "NOTE"},
		{Title: "公式", Description: "TeX 公式", Keywords: "math equation latex tex 数学", Kind: mdeditor.SlashMath},
		{Title: "脚注", Description: "文末的注释", Keywords: "footnote reference 注释", Kind: mdeditor.SlashFootnote},
		{Title: "目录", Description: "指向各标题的链接", Keywords: "toc contents outline 大纲", Kind: mdeditor.SlashContents},
	}

	m.TableSize, m.Rows, m.Columns = "表格大小", "行数", "列数"
	m.NumberOfRows, m.NumberOfColumns, m.InsertTable = "行数", "列数", "插入表格"
	m.TableActions, m.AddRowAbove, m.AddRowBelow = "表格操作", "在上方插入行", "在下方插入行"
	m.AddColumnLeft, m.AddColumnRight = "在左侧插入列", "在右侧插入列"
	m.ContentWidth, m.ContentWidthDefault, m.ResetContentWidth = "正文宽度", "自动", "恢复默认正文宽度"
	m.DeleteRow, m.DeleteColumn, m.DeleteTable = "删除行", "删除列", "删除表格"
	m.AlignColumnLeft, m.AlignColumnCenter, m.AlignColumnRight = "整列左对齐", "整列居中", "整列右对齐"

	m.AlignImageLeft, m.AlignImageCenter, m.AlignImageRight = "图片靠左", "图片居中", "图片靠右"
	m.OriginalSize, m.ReplaceImage, m.DeleteImage = "原始大小", "替换图片", "删除图片"
	m.DownloadImage = "下载图片"
	m.ResizeImageLeft, m.ResizeImageRight = "从左侧调整图片大小", "从右侧调整图片大小"

	m.AddImageDialog, m.AddImagesDialog, m.AndMore = "添加图片", "添加 %d 张图片", "以及另外 %d 项"
	m.CopyIntoFolder, m.ImageFolder = "复制到文件夹", "图片文件夹"
	m.FolderHint, m.FolderCreated = "相对于文档所在的文件夹，不存在时会自动创建。", "不存在时会自动创建，文档中的链接仍使用相对路径。"
	m.NameByContent, m.DontAskAgain = "按内容命名（同一张图只存一份）", "以后直接添加，不再询问"
	m.Settings, m.Done, m.Save, m.AddWithoutAsking = "设置", "完成", "保存", "添加时不再询问"
	m.FolderNote = "用于之后粘贴的图片和复制进来的文件，已添加的保持原位。"
	m.DocumentImages, m.SearchImages, m.NoImages = "文档中的图片（%d）", "搜索图片", "还没有图片"
	m.UnnamedImage, m.ShowInDocument, m.EditImage = "未命名图片", "在文档中定位", "修改名称和地址"
	m.ImageName, m.ImageAddress = "名称", "地址"
	m.NotAnImage, m.ImagesBusy = "%s 不是图片", "图片仍在添加中"
	m.AddFilesDialog, m.CopyDropped = "添加 %d 个文件", "把拖入的文件复制到文件夹"
	m.NotMarkdown = "%s 不是 Markdown 文件"
	m.ImageTooLarge = "剪贴板里的图片太大"
	m.FilesSkipped = "已跳过 %d 个不是图片的文件"

	m.LinkPreview, m.CopyLink, m.EditLink, m.RemoveLink = "链接预览", "复制链接", "编辑链接", "移除链接"
	m.NoSuchHeading = "没有对应的标题"
	m.CheckSpelling, m.IgnoreWord, m.LearnWord, m.NoSuggestions = "检查拼写", "忽略", "添加到词典", "没有建议"
	m.SortAscending, m.SortDescending = "升序排列", "降序排列"
	m.CopyFiles, m.CopyFilesHint = "复制", "副本和文档放在一起，移动或发送文档时可以一起带走。"
	m.LinkFiles, m.LinkFilesHint = "链接", "文档指向原来的文件，它们需要留在原处。"
	m.AddFileDialog, m.AddingFiles = "添加文件", "正在添加文件…"
	m.ReadOnlyFiles, m.FilesInSource = "这个文档是只读的，不能添加文件", "请先返回编辑器再添加文件"
	return &m
})
