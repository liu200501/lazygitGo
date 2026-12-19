package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

// Ticking the tasks of a list changes the boxes and nothing else: the heading
// after the list stays "1.3", and the nested task keeps its two spaces.
func TestCodeMarkdownTickingTasksChangesOnlyTheBoxes(t *testing.T) {
	const before = "# Plan\n\n" +
		"- [ ] Docker Compose 起 Postgres\n" +
		"- [ ] 重写 migrations（SERIAL/UUID）\n" +
		"- [ ] 用上 `RETURNING` 或 FTS\n" +
		"  - [ ] 嵌套的一项，两格缩进\n" +
		"- [ ] 连接池参数调优（max_connections）\n" +
		"\n" +
		"### 1.3 集成测试体系（对应 `config_logging_testing.md`）\n" +
		"\n" +
		"| 列 | 说明 |\n" +
		"|:-:|------|\n" +
		"| a | 10.5 倍 &T < 100 |\n" +
		"\n" +
		"- [ ] 每个测试用独立的临时数据库\n"
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"plan.md": before})
	document := openRealCodeDocument(t, h, "plan.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.tester.Click("Edit Markdown preview")
	h.refresh()
	h.refresh()

	rich := document.markdown.doc.Rich()
	text := rich.Text()
	start := strings.Index(text.String(), "Docker Compose")
	end := strings.Index(text.String(), "连接池")
	if start < 0 || end < 0 {
		t.Fatalf("the tasks are not in the preview: %q", text.String())
	}
	from, to := len([]rune(text.String()[:start])), len([]rune(text.String()[:end]))
	rich.Edit(func(e *richtext.Edit) {
		e.FormatParagraphs(from, to+1, func(p *richtext.ParagraphStyle) {
			if p.List == richtext.Tasks {
				p.Checked = true
			}
		})
	})
	h.refresh()
	h.refresh()

	want := strings.Replace(before, "- [ ] Docker", "- [x] Docker", 1)
	want = strings.Replace(want, "- [ ] 重写", "- [x] 重写", 1)
	want = strings.Replace(want, "- [ ] 用上", "- [x] 用上", 1)
	want = strings.Replace(want, "  - [ ] 嵌套", "  - [x] 嵌套", 1)
	want = strings.Replace(want, "- [ ] 连接池", "- [x] 连接池", 1)
	if got := document.state.Buffer.String(); got != want {
		t.Fatalf("ticking the tasks changed more than the boxes:\n%s\nwant\n%s", got, want)
	}
}
