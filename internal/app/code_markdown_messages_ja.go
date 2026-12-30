package app

import (
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
)

var japaneseEditorMessages = sync.OnceValue(func() *mdeditor.Messages {
	m := mdeditor.DefaultMessages()
	m.Document, m.Placeholder, m.RawMarkdown = "Markdown ドキュメント", "書き始める…", "Markdown ソース"
	m.Source, m.SourceTip, m.EditorButton, m.EditorTip = "ソース", "Markdown ソースを表示", "エディター", "エディターに戻る"
	m.PreparingSource = "Markdown ソースを準備しています…"
	m.Words, m.Characters, m.WordsOf, m.CharactersOf = "%d 語", "%d 文字", "%d / %d 語", "%d / %d 文字"
	m.EmojiList = "絵文字"
	m.Find, m.FindPlaceholder, m.ReplacePlaceholder = "検索", "検索", "置換後"
	m.ReplaceOne, m.ReplaceAll = "置換", "すべて置換"
	m.MatchCase, m.WholeWord, m.UseRegex = "大文字と小文字を区別", "単語単位で探す", "正規表現"
	m.PreviousMatch, m.NextMatch, m.CloseFind = "前へ", "次へ", "検索を閉じる"
	m.ToggleReplace, m.NoMatches, m.InvalidRegex = "置換を表示", "一致なし", "無効な式"
	m.MatchCount, m.MatchCountMore = "%d / %d 件", "%d / %d+ 件"
	m.Formula, m.FormulaPreview, m.EmptyFormula = "数式", "数式プレビュー", "空の数式"
	m.GoToFootnote, m.GoToReference, m.NoHeadings = "脚注へ移動", "参照元に戻る", "目次：見出しがありません"
	m.FocusMode, m.TypewriterMode = "集中モード", "タイプライターモード"
	m.GoToHeading, m.SearchHeadings, m.NoMatchingHeadings = "見出しへ移動", "見出しを検索", "一致する見出しがありません"
	m.GoBack, m.GoForward = "戻る", "進む"
	m.PreviewImage, m.PreviousImage, m.NextImage, m.ClosePreview = "画像をプレビュー", "前の画像", "次の画像", "プレビューを閉じる"

	m.Formatting, m.DocumentActions = "書式", "ドキュメント操作"
	m.CopyMarkdown, m.DownloadMarkdown = "Markdown をコピー", "Markdown をダウンロード"
	m.Undo, m.Redo = "元に戻す", "やり直す"
	m.ParagraphStyle, m.Body, m.Heading = "段落スタイル", "本文", "見出し %d"
	m.List, m.BulletList, m.NumberedList, m.TaskList = "リスト", "箇条書き", "番号付きリスト", "タスクリスト"
	m.Blockquote, m.CodeBlock = "引用", "コードブロック"
	m.Bold, m.Italic, m.Strikethrough, m.InlineCode = "太字", "斜体", "取り消し線", "インラインコード"
	m.Underline, m.Highlight, m.Link = "下線", "ハイライト", "リンク"
	m.Superscript, m.Subscript = "上付き", "下付き"
	m.AlignLeft, m.AlignCenter, m.AlignRight, m.Justify = "左揃え", "中央揃え", "右揃え", "両端揃え"
	m.AddImage, m.Add = "画像を追加", "追加"
	m.ZoomOut, m.ZoomLevel, m.ResetZoom, m.ZoomIn = "縮小", "ズーム倍率", "ズームをリセット", "拡大"
	m.LineHeight = "行間"
	m.FontSize = "フォントサイズ"
	m.ContentWidth, m.ContentWidthDefault, m.ResetContentWidth = "本文の幅", "自動", "本文の幅をリセット"

	m.LinkURL, m.Apply, m.Open, m.Remove, m.Cancel = "URL", "適用", "開く", "削除", "キャンセル"

	m.TurnInto, m.CodeInline, m.TextAndHighlight = "変換", "コード", "文字色とハイライト"
	m.SelectionFormatting = "選択範囲の書式"
	m.HighlightColor, m.SetHighlightColor, m.DefaultYellow = "ハイライトの色", "ハイライトの色を設定", "デフォルトの黄色"
	m.TextColor, m.BackgroundColor = "文字色", "背景色"
	m.TextColorName, m.BackgroundColorName, m.Default = "%s の文字", "%s の背景", "デフォルト"
	m.Colors = mdeditor.ColorNames{Gray: "グレー", Brown: "茶色", Orange: "オレンジ", Yellow: "黄色", Green: "緑",
		Blue: "青", Purple: "紫", Pink: "ピンク", Red: "赤"}

	m.PlainText, m.CodeLanguageOf, m.ChangeCodeLanguage = "プレーンテキスト", "コードの言語：%s", "コードの言語を変更"
	m.OtherLanguage, m.CodeLanguage, m.Language = "その他の言語…", "コードの言語", "言語"

	m.BlockMenu, m.BlockMenuTip = "ブロックメニューとドラッグ", "クリックでオプション、長押しでドラッグ"
	m.BlockColor, m.BlockTurnInto, m.ResetFormatting = "色", "変換", "書式をクリア"
	m.DuplicateNode, m.CopyToClipboard, m.CopyAnchorLink = "ブロックを複製", "クリップボードにコピー", "アンカーリンクをコピー"
	m.CopyCode, m.CodeCopied = "コードをコピー", "コピーしました"
	m.FoldSection, m.UnfoldSection = "セクションを折りたたむ", "セクションを展開"
	m.PlayMedia, m.PauseMedia, m.SeekMedia = "再生", "一時停止", "再生位置"
	m.EditDiagram, m.RenderDiagram = "編集", "描画"
	m.PlaybackSpeed, m.MuteMedia, m.UnmuteMedia, m.VolumeMedia = "再生速度", "ミュート", "ミュート解除", "音量"
	m.FullScreenMedia, m.ExitFullScreen, m.LoopMedia, m.PlayRemoteMedia = "全画面表示", "全画面表示を終了", "ループ再生", "%s から再生"
	m.Delete, m.InsertBlockBelow = "削除", "下にブロックを挿入"
	m.SlashStyle, m.SlashFilterHint, m.SlashFilter = "スタイル", "フィルター…", "フィルター"
	m.TableOfContents, m.DocumentOutline, m.InsertBlock = "目次", "ドキュメントのアウトライン", "ブロックを挿入"
	m.Blocks = []mdeditor.SlashItem{
		{Title: "本文", Description: "通常の段落", Keywords: "text plain body 本文 段落", Kind: mdeditor.SlashText},
		{Title: "見出し 1", Description: "大見出し", Keywords: "h1 title heading 見出し", Kind: mdeditor.SlashHeading, Level: 1},
		{Title: "見出し 2", Description: "中見出し", Keywords: "h2 heading 見出し", Kind: mdeditor.SlashHeading, Level: 2},
		{Title: "見出し 3", Description: "小見出し", Keywords: "h3 heading 見出し", Kind: mdeditor.SlashHeading, Level: 3},
		{Title: "箇条書き", Description: "箇条書きの項目", Keywords: "bullet unordered list 箇条書き リスト", Kind: mdeditor.SlashBullet},
		{Title: "番号付きリスト", Description: "番号付きの項目", Keywords: "number ordered list 番号 リスト", Kind: mdeditor.SlashNumbered},
		{Title: "タスク", Description: "チェックリストの項目", Keywords: "todo check task タスク チェックリスト", Kind: mdeditor.SlashTask},
		{Title: "引用", Description: "引用ブロック", Keywords: "quote blockquote 引用", Kind: mdeditor.SlashQuote},
		{Title: "コード", Description: "フェンス付きコードブロック", Keywords: "code pre monospace コード", Kind: mdeditor.SlashCode},
		{Title: "表", Description: "行数と列数を選択", Keywords: "table 表 テーブル", Kind: mdeditor.SlashTable},
		{Title: "区切り線", Description: "水平の区切り線", Keywords: "divider rule hr separator 区切り線", Kind: mdeditor.SlashRule},
		{Title: "画像", Description: "画像を選択", Keywords: "image picture photo upload 画像 写真", Kind: mdeditor.SlashImage},
		{Title: "コールアウト", Description: "強調表示のメモ", Keywords: "callout note alert info コールアウト メモ", Kind: mdeditor.SlashCallout, Callout: "NOTE"},
		{Title: "数式", Description: "TeX 形式の数式", Keywords: "math equation latex tex formula 数式", Kind: mdeditor.SlashMath},
		{Title: "脚注", Description: "文書末尾の注", Keywords: "footnote reference 脚注 注釈", Kind: mdeditor.SlashFootnote},
		{Title: "目次", Description: "見出しへのリンク", Keywords: "toc contents outline 目次", Kind: mdeditor.SlashContents},
	}

	m.TableSize, m.Rows, m.Columns = "表のサイズ", "行", "列"
	m.NumberOfRows, m.NumberOfColumns, m.InsertTable = "行数", "列数", "表を挿入"
	m.TableActions, m.AddRowAbove, m.AddRowBelow = "表の操作", "上に行を挿入", "下に行を挿入"
	m.AddColumnLeft, m.AddColumnRight = "左に列を挿入", "右に列を挿入"
	m.DeleteRow, m.DeleteColumn, m.DeleteTable = "行を削除", "列を削除", "表を削除"
	m.AlignColumnLeft, m.AlignColumnCenter, m.AlignColumnRight = "列を左揃え", "列を中央揃え", "列を右揃え"

	m.AlignImageLeft, m.AlignImageCenter, m.AlignImageRight = "画像を左揃え", "画像を中央揃え", "画像を右揃え"
	m.OriginalSize, m.ReplaceImage, m.DeleteImage = "元のサイズ", "画像を差し替え", "画像を削除"
	m.DownloadImage = "画像をダウンロード"
	m.ResizeImageLeft, m.ResizeImageRight = "左から画像のサイズを変更", "右から画像のサイズを変更"

	m.AddImageDialog, m.AddImagesDialog, m.AndMore = "画像を追加", "%d 枚の画像を追加", "ほか %d 件"
	m.CopyIntoFolder, m.ImageFolder = "フォルダーにコピー", "画像フォルダー"
	m.FolderHint, m.FolderCreated = "ドキュメントのフォルダーからの相対パス。ない場合は作成します。", "ない場合は作成します。ドキュメント内のリンクは相対パスのままです。"
	m.NameByContent, m.DontAskAgain = "内容で名前を付ける（同じ画像は 1 つだけ保存）", "次回から確認しない"
	m.Settings, m.Done, m.Save, m.AddWithoutAsking = "設定", "完了", "保存", "確認せずに追加"
	m.FolderNote = "今後貼り付ける画像やコピーするファイルの保存先です。追加済みのものはそのままです。"
	m.DocumentImages, m.SearchImages, m.NoImages = "ドキュメント内の画像（%d）", "画像を検索", "画像はまだありません"
	m.UnnamedImage, m.ShowInDocument, m.EditImage = "名前のない画像", "ドキュメント内で表示", "名前とアドレスを編集"
	m.ImageName, m.ImageAddress = "名前", "アドレス"
	m.NotAnImage, m.ImagesBusy = "%s は画像ではありません", "画像を追加しています"
	m.AddFilesDialog, m.CopyDropped = "%d 個のファイルを追加", "ドロップしたファイルをフォルダーにコピー"
	m.NotMarkdown = "%s は Markdown ファイルではありません"
	m.ImageTooLarge = "クリップボードの画像が大きすぎます"
	m.FilesSkipped = "画像ではない %d 個のファイルをスキップしました"

	m.LinkPreview, m.CopyLink, m.EditLink, m.RemoveLink = "リンクのプレビュー", "リンクをコピー", "リンクを編集", "リンクを解除"
	m.NoSuchHeading = "該当する見出しがありません"
	m.CheckSpelling, m.IgnoreWord, m.LearnWord, m.NoSuggestions = "スペルチェック", "無視", "辞書に追加", "候補なし"
	m.SortAscending, m.SortDescending = "昇順で並べ替え", "降順で並べ替え"
	m.CopyFiles, m.CopyFilesHint = "コピー", "コピーは文書と一緒に置かれ、文書と一緒に移動や送信ができます。"
	m.LinkFiles, m.LinkFilesHint = "リンク", "文書は元のファイルを参照します。ファイルは今の場所に置いておく必要があります。"
	m.AddFileDialog, m.AddingFiles = "ファイルを追加", "ファイルを追加しています…"
	m.ReadOnlyFiles, m.FilesInSource = "この文書は読み取り専用のため、ファイルを追加できません", "エディターに戻ってからファイルを追加してください"
	return &m
})
