package app

import (
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
)

var koreanEditorMessages = sync.OnceValue(func() *mdeditor.Messages {
	m := mdeditor.DefaultMessages()
	m.Document, m.Placeholder, m.RawMarkdown = "Markdown 문서", "글쓰기를 시작하세요…", "Markdown 원문"
	m.Source, m.SourceTip, m.EditorButton, m.EditorTip = "원문", "Markdown 원문 보기", "편집기", "편집기로 돌아가기"
	m.PreparingSource = "Markdown 원문을 준비하는 중…"
	m.Words, m.Characters, m.WordsOf, m.CharactersOf = "%d단어", "%d자", "%d / %d단어", "%d / %d자"
	m.EmojiList = "이모지"
	m.Find, m.FindPlaceholder, m.ReplacePlaceholder = "찾기", "찾기", "바꿀 내용"
	m.ReplaceOne, m.ReplaceAll = "바꾸기", "모두 바꾸기"
	m.MatchCase, m.WholeWord, m.UseRegex = "대소문자 구분", "단어 단위 일치", "정규식 사용"
	m.PreviousMatch, m.NextMatch, m.CloseFind = "이전 결과", "다음 결과", "찾기 닫기"
	m.ToggleReplace, m.NoMatches, m.InvalidRegex = "바꾸기 표시", "결과 없음", "잘못된 정규식"
	m.MatchCount, m.MatchCountMore = "%d / %d", "%d / %d+"
	m.Formula, m.FormulaPreview, m.EmptyFormula = "수식", "수식 미리보기", "빈 수식"
	m.GoToFootnote, m.GoToReference, m.NoHeadings = "각주로 이동", "참조 위치로 돌아가기", "목차: 아직 제목이 없습니다"
	m.FocusMode, m.TypewriterMode = "집중 모드", "타자기 모드"
	m.GoToHeading, m.SearchHeadings, m.NoMatchingHeadings = "제목으로 이동", "제목 검색", "일치하는 제목이 없습니다"
	m.GoBack, m.GoForward = "뒤로", "앞으로"
	m.PreviewImage, m.PreviousImage, m.NextImage, m.ClosePreview = "이미지 미리 보기", "이전 이미지", "다음 이미지", "미리 보기 닫기"

	m.Formatting, m.DocumentActions = "서식", "문서 작업"
	m.CopyMarkdown, m.DownloadMarkdown = "Markdown 복사", "Markdown 다운로드"
	m.Undo, m.Redo = "실행 취소", "다시 실행"
	m.ParagraphStyle, m.Body, m.Heading = "단락 스타일", "본문", "제목 %d"
	m.List, m.BulletList, m.NumberedList, m.TaskList = "목록", "글머리 기호 목록", "번호 매기기 목록", "작업 목록"
	m.Blockquote, m.CodeBlock = "인용", "코드 블록"
	m.Bold, m.Italic, m.Strikethrough, m.InlineCode = "굵게", "기울임", "취소선", "인라인 코드"
	m.Underline, m.Highlight, m.Link = "밑줄", "형광펜", "링크"
	m.Superscript, m.Subscript = "위 첨자", "아래 첨자"
	m.AlignLeft, m.AlignCenter, m.AlignRight, m.Justify = "왼쪽 맞춤", "가운데 맞춤", "오른쪽 맞춤", "양쪽 맞춤"
	m.AddImage, m.Add = "이미지 추가", "추가"
	m.ZoomOut, m.ZoomLevel, m.ResetZoom, m.ZoomIn = "축소", "확대 비율", "확대 비율 초기화", "확대"
	m.LineHeight = "줄 높이"
	m.FontSize = "글꼴 크기"

	m.LinkURL, m.Apply, m.Open, m.Remove, m.Cancel = "URL", "적용", "열기", "제거", "취소"

	m.TurnInto, m.CodeInline, m.TextAndHighlight = "전환", "코드", "글자색과 형광펜 색"
	m.SelectionFormatting = "선택 영역 서식"
	m.HighlightColor, m.SetHighlightColor, m.DefaultYellow = "형광펜 색", "형광펜 색 설정", "기본 노랑"
	m.TextColor, m.BackgroundColor = "글자색", "배경색"
	m.TextColorName, m.BackgroundColorName, m.Default = "%s 글자", "%s 배경", "기본"
	m.Colors = mdeditor.ColorNames{Gray: "회색", Brown: "갈색", Orange: "주황", Yellow: "노랑", Green: "초록",
		Blue: "파랑", Purple: "보라", Pink: "분홍", Red: "빨강"}

	m.PlainText, m.CodeLanguageOf, m.ChangeCodeLanguage = "일반 텍스트", "코드 언어: %s", "코드 언어 변경"
	m.OtherLanguage, m.CodeLanguage, m.Language = "다른 언어…", "코드 언어", "언어"

	m.BlockMenu, m.BlockMenuTip = "블록 메뉴와 끌기", "클릭하면 옵션이 열리고, 누른 채로 끌면 이동합니다."
	m.BlockColor, m.BlockTurnInto, m.ResetFormatting = "색", "전환", "서식 지우기"
	m.DuplicateNode, m.CopyToClipboard, m.CopyAnchorLink = "블록 복제", "클립보드에 복사", "앵커 링크 복사"
	m.CopyCode, m.CodeCopied = "코드 복사", "복사됨"
	m.FoldSection, m.UnfoldSection = "섹션 접기", "섹션 펼치기"
	m.PlayMedia, m.PauseMedia, m.SeekMedia = "재생", "일시정지", "재생 위치"
	m.EditDiagram, m.RenderDiagram = "편집", "렌더링"
	m.PlaybackSpeed, m.MuteMedia, m.UnmuteMedia, m.VolumeMedia = "재생 속도", "음소거", "음소거 해제", "음량"
	m.FullScreenMedia, m.ExitFullScreen, m.LoopMedia, m.PlayRemoteMedia = "전체 화면", "전체 화면 종료", "반복 재생", "%s에서 재생"
	m.Delete, m.InsertBlockBelow = "삭제", "아래에 블록 삽입"
	m.SlashStyle, m.SlashFilterHint, m.SlashFilter = "스타일", "필터…", "필터"
	m.TableOfContents, m.DocumentOutline, m.InsertBlock = "목차", "문서 개요", "블록 삽입"
	m.Blocks = []mdeditor.SlashItem{
		{Title: "본문", Description: "일반 단락", Keywords: "text plain body 본문", Kind: mdeditor.SlashText},
		{Title: "제목 1", Description: "큰 제목", Keywords: "h1 title heading 제목", Kind: mdeditor.SlashHeading, Level: 1},
		{Title: "제목 2", Description: "중간 제목", Keywords: "h2 heading 제목", Kind: mdeditor.SlashHeading, Level: 2},
		{Title: "제목 3", Description: "작은 제목", Keywords: "h3 heading 제목", Kind: mdeditor.SlashHeading, Level: 3},
		{Title: "글머리 기호 목록", Description: "순서 없는 목록 항목", Keywords: "bullet unordered 목록 글머리", Kind: mdeditor.SlashBullet},
		{Title: "번호 매기기 목록", Description: "순서 있는 목록 항목", Keywords: "number ordered 목록 번호", Kind: mdeditor.SlashNumbered},
		{Title: "작업", Description: "할 일 항목", Keywords: "todo check task 작업 할일", Kind: mdeditor.SlashTask},
		{Title: "인용", Description: "인용 블록", Keywords: "quote 인용", Kind: mdeditor.SlashQuote},
		{Title: "코드", Description: "펜스로 감싼 코드 블록", Keywords: "code pre monospace 코드", Kind: mdeditor.SlashCode},
		{Title: "표", Description: "행과 열 수 선택", Keywords: "table 표", Kind: mdeditor.SlashTable},
		{Title: "구분선", Description: "가로 구분선", Keywords: "divider rule hr separator 구분선", Kind: mdeditor.SlashRule},
		{Title: "이미지", Description: "이미지를 선택하세요", Keywords: "image picture photo upload 이미지 사진", Kind: mdeditor.SlashImage},
		{Title: "콜아웃", Description: "강조해 표시하는 메모", Keywords: "callout note alert info 콜아웃 메모", Kind: mdeditor.SlashCallout, Callout: "NOTE"},
		{Title: "수식", Description: "TeX 수식", Keywords: "math equation latex tex 수식", Kind: mdeditor.SlashMath},
		{Title: "각주", Description: "문서 끝의 주석", Keywords: "footnote reference 각주 주석", Kind: mdeditor.SlashFootnote},
		{Title: "목차", Description: "각 제목으로 이동하는 링크", Keywords: "toc contents outline 목차 개요", Kind: mdeditor.SlashContents},
	}

	m.TableSize, m.Rows, m.Columns = "표 크기", "행 수", "열 수"
	m.NumberOfRows, m.NumberOfColumns, m.InsertTable = "행 수", "열 수", "표 삽입"
	m.TableActions, m.AddRowAbove, m.AddRowBelow = "표 작업", "위에 행 삽입", "아래에 행 삽입"
	m.AddColumnLeft, m.AddColumnRight = "왼쪽에 열 삽입", "오른쪽에 열 삽입"
	m.ContentWidth, m.ContentWidthDefault, m.ResetContentWidth = "본문 너비", "자동", "기본 본문 너비로 복원"
	m.DeleteRow, m.DeleteColumn, m.DeleteTable = "행 삭제", "열 삭제", "표 삭제"
	m.AlignColumnLeft, m.AlignColumnCenter, m.AlignColumnRight = "열 왼쪽 맞춤", "열 가운데 맞춤", "열 오른쪽 맞춤"

	m.AlignImageLeft, m.AlignImageCenter, m.AlignImageRight = "이미지 왼쪽 정렬", "이미지 가운데 정렬", "이미지 오른쪽 정렬"
	m.OriginalSize, m.ReplaceImage, m.DeleteImage = "원래 크기", "이미지 교체", "이미지 삭제"
	m.DownloadImage = "이미지 다운로드"
	m.ResizeImageLeft, m.ResizeImageRight = "왼쪽에서 이미지 크기 조절", "오른쪽에서 이미지 크기 조절"

	m.AddImageDialog, m.AddImagesDialog, m.AndMore = "이미지 추가", "이미지 %d개 추가", "외 %d개"
	m.CopyIntoFolder, m.ImageFolder = "폴더에 복사", "이미지 폴더"
	m.FolderHint, m.FolderCreated = "문서가 있는 폴더를 기준으로 하며, 없으면 자동으로 만듭니다.", "없으면 자동으로 만들며, 문서의 링크는 상대 경로를 유지합니다."
	m.NameByContent, m.DontAskAgain = "내용을 기준으로 이름 지정(같은 이미지는 하나만 저장)", "다시 묻지 않기"
	m.Settings, m.Done, m.Save, m.AddWithoutAsking = "설정", "완료", "저장", "추가할 때 묻지 않기"
	m.FolderNote = "이후에 붙여넣는 이미지와 복사해 넣는 파일에 사용합니다. 이미 추가한 것은 그대로 둡니다."
	m.DocumentImages, m.SearchImages, m.NoImages = "이 문서의 이미지(%d)", "이미지 검색", "아직 이미지가 없습니다"
	m.UnnamedImage, m.ShowInDocument, m.EditImage = "이름 없는 이미지", "문서에서 위치 보기", "이름과 주소 수정"
	m.ImageName, m.ImageAddress = "이름", "주소"
	m.NotAnImage, m.ImagesBusy = "%s은(는) 이미지가 아닙니다", "이미지를 아직 추가하는 중입니다"
	m.AddFilesDialog, m.CopyDropped = "파일 %d개 추가", "끌어다 놓은 파일을 폴더에 복사"
	m.NotMarkdown = "%s은(는) Markdown 파일이 아닙니다"
	m.ImageTooLarge = "클립보드의 이미지가 너무 큽니다"
	m.FilesSkipped = "이미지가 아닌 파일 %d개를 건너뛰었습니다"

	m.LinkPreview, m.CopyLink, m.EditLink, m.RemoveLink = "링크 미리 보기", "링크 복사", "링크 편집", "링크 제거"
	m.NoSuchHeading = "해당하는 제목이 없습니다"
	m.CheckSpelling, m.IgnoreWord, m.LearnWord, m.NoSuggestions = "맞춤법 검사", "무시", "사전에 추가", "추천 단어 없음"
	m.SortAscending, m.SortDescending = "오름차순 정렬", "내림차순 정렬"
	m.CopyFiles, m.CopyFilesHint = "복사", "사본이 문서와 함께 저장되어 문서와 함께 옮기거나 보낼 수 있습니다."
	m.LinkFiles, m.LinkFilesHint = "링크", "문서가 원본 파일을 가리킵니다. 파일은 지금 위치에 그대로 있어야 합니다."
	m.AddFileDialog, m.AddingFiles = "파일 추가", "파일을 추가하는 중…"
	m.ReadOnlyFiles, m.FilesInSource = "읽기 전용 문서라서 파일을 추가할 수 없습니다", "파일을 추가하려면 편집기로 돌아가세요"
	return &m
})
