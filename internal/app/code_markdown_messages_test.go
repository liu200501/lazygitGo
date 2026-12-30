package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
)

// The Markdown editor has its own message catalog, so it needs an explicit
// language check in addition to the main i18n catalog tests.
func TestMarkdownEditorMessagesAreLocalized(t *testing.T) {
	for _, choice := range i18n.Choices[1:] {
		t.Run(choice.Code, func(t *testing.T) {
			t.Cleanup(func() { currentLanguage = defaultLanguage })
			currentLanguage = choice.Code
			messages := markdownEditorMessages()
			if messages == nil {
				t.Fatalf("no Markdown editor messages for %s", choice.Code)
			}
			for name, check := range map[string]struct{ got, english string }{
				"focus":       {messages.FocusMode, "Focus mode"},
				"typewriter":  {messages.TypewriterMode, "Typewriter mode"},
				"jump":        {messages.GoToHeading, "Go to heading"},
				"preview":     {messages.PreviewImage, "Preview image"},
				"document":    {messages.Document, "Markdown document"},
				"line height": {messages.LineHeight, "Line height"},
				"font size":   {messages.FontSize, "Font size"},
				"undo":        {messages.Undo, "Undo"},
				"tables":      {messages.TableActions, "Table actions"},
			} {
				if check.got == "" || check.got == check.english {
					t.Errorf("%s is not localized: %q", name, check.got)
				}
			}
			if len(messages.Blocks) == 0 {
				t.Error("the slash menu has no localized blocks")
			}
		})
	}
}
