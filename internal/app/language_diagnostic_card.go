package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// languageDiagnosticDetail is what a server says of a problem beyond what the
// editor keeps to mark it.
type languageDiagnosticDetail struct {
	editor.Diagnostic
	code    string
	href    string
	related []languageDiagnosticRelated
}

type languageDiagnosticRelated struct {
	location languageServerLocation
	message  string
}

// languageDiagnosticCode reads a problem's code, a number or a name, and the
// page about it.
func parseLanguageDiagnosticDetail(raw json.RawMessage, diagnostic editor.Diagnostic) languageDiagnosticDetail {
	detail := languageDiagnosticDetail{Diagnostic: diagnostic}
	var sent struct {
		Code            json.RawMessage `json:"code"`
		CodeDescription struct {
			Href string `json:"href"`
		} `json:"codeDescription"`
		Related []struct {
			Location languageServerLocation `json:"location"`
			Message  string                 `json:"message"`
		} `json:"relatedInformation"`
	}
	if json.Unmarshal(raw, &sent) != nil {
		return detail
	}
	var name string
	if json.Unmarshal(sent.Code, &name) == nil {
		detail.code = name
	} else if number := json.Number(""); json.Unmarshal(sent.Code, &number) == nil {
		detail.code = number.String()
	}
	if page, err := url.Parse(sent.CodeDescription.Href); err == nil && page.Host != "" && (page.Scheme == "https" || page.Scheme == "http") {
		detail.href = sent.CodeDescription.Href
	}
	for _, related := range sent.Related {
		detail.related = append(detail.related, languageDiagnosticRelated{related.Location, related.Message})
	}
	return detail
}

var tsDiagnosticSources = []string{"ts", "typescript", "js", "javascript", "ts-plugin", "deno-ts"}

// typeScript reports a message TypeScript wrote, which other servers pass on:
// those of Vue, Svelte and Astro.
func (d languageDiagnosticDetail) typeScript() bool {
	if !slices.Contains(tsDiagnosticSources, strings.ToLower(d.Source)) {
		return false
	}
	_, err := strconv.Atoi(d.code)
	return err == nil || d.code == ""
}

// label names the rule a problem breaks: TS2322, eslint no-undef.
func (d languageDiagnosticDetail) label() string {
	if d.typeScript() && d.code != "" {
		return "TS" + d.code
	}
	return strings.TrimSpace(d.Source + " " + d.code)
}

// page is where the problem is explained, or "".
func (d languageDiagnosticDetail) page() string {
	if d.href == "" && d.typeScript() && d.code != "" {
		return "https://typescript.tv/errors/ts" + d.code + "/"
	}
	return d.href
}

func normalDiagnosticMessage(message string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(message), ". "))
}

// languageDiagnosticDetailsOf are the problems behind one the editor shows: one
// marker stands for those several servers report of the same words. Edits move
// the marker and not the details, so they are matched by what they say, and
// where the same is said twice, by which is nearer.
func (d *codeDocument) languageDiagnosticDetailsOf(shown editor.Diagnostic) []languageDiagnosticDetail {
	var found []languageDiagnosticDetail
	distance := func(detail languageDiagnosticDetail) int {
		return max(detail.Start-shown.Start, shown.Start-detail.Start)
	}
	ids := make([]string, 0, len(d.languageDiagnosticDetails))
	for id := range d.languageDiagnosticDetails {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		for _, detail := range d.languageDiagnosticDetails[id] {
			whole := detail.Message == shown.Message && detail.Source == shown.Source
			part := shown.Source == "" && detail.End-detail.Start == shown.End-shown.Start &&
				strings.Contains(shown.Message, strings.TrimSpace(detail.Message))
			if !whole && !part {
				continue
			}
			same := slices.IndexFunc(found, func(other languageDiagnosticDetail) bool {
				return normalDiagnosticMessage(other.Message) == normalDiagnosticMessage(detail.Message)
			})
			if same < 0 {
				found = append(found, detail)
			} else if distance(detail) < distance(found[same]) {
				found[same] = detail
			}
		}
	}
	if len(found) == 0 {
		return []languageDiagnosticDetail{{Diagnostic: shown}}
	}
	slices.SortStableFunc(found, func(x, y languageDiagnosticDetail) int { return int(x.Severity) - int(y.Severity) })
	return found
}

func languageDiagnosticHeading(severity editor.Severity) (string, *ui.SVG) {
	switch severity {
	case editor.SeverityError:
		return tr("Error"), errorIcon
	case editor.SeverityWarning:
		return tr("Warning"), warningIcon
	case editor.SeverityInfo:
		return tr("Information"), infoIcon
	default:
		return tr("Hint"), infoIcon
	}
}

// languageDiagnosticCard shows a problem in the hover card.
func (a *app) languageDiagnosticCard(document *codeDocument, detail languageDiagnosticDetail, codeTheme *editor.Theme, family string) {
	theme := ui.Untrack(ui.Current().Theme)
	color := codeTheme.SeverityColor(detail.Severity)
	window := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space(1))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Space(1.5))).Children(func() {
			heading, icon := languageDiagnosticHeading(detail.Severity)
			ui.Icon(icon).Style(s.FontSize(14), s.TextColor(color), s.NoShrink(true))
			ui.Text(heading).Style(s.TextColor(color), s.FontWeight(s.Semibold), s.NoShrink(true))
			if label := detail.label(); label != "" {
				ui.Text("("+label+")").Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			}
			if page := detail.page(); page != "" {
				flatIconButton("Explain this problem", page, externalLinkIcon, 12, 3, nil, func() { window.OpenURL(page) })
			}
			flatIconButton("Copy the message", "Copy the message", copyIcon, 12, 3, nil, func() {
				a.copyToClipboard(tr("Message"), detail.Message)
			})
		})
		if detail.typeScript() {
			typeScriptMessage(detail.Message, codeTheme, family)
		} else {
			ui.Text(detail.Message).Style(smallText(1), s.Width(s.Fill))
		}
		for _, related := range detail.related {
			a.languageDiagnosticRelatedRow(document, related)
		}
	})
}

func (a *app) languageDiagnosticRelatedRow(document *codeDocument, related languageDiagnosticRelated) {
	name, ok := languageServerFilePath(related.location.URI)
	if !ok {
		return
	}
	place := fmt.Sprintf("%s:%d:%d", filepath.Base(name), related.location.Range.Start.Line+1, related.location.Range.Start.Character+1)
	theme := ui.Untrack(ui.Current().Theme)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(theme.Space(1.5))).Children(func() {
		ui.Link(place, "").Style(smallText(1), s.NoShrink(true)).Tooltip(name).OnClick(handler(func() {
			document.state.ShowHover(-1, -1, "", nil)
			a.openLanguageServerDefinition(a.currentCodeNavigationLocation(), related.location)
		}))
		ui.Text(related.message).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Shrink(1), s.MinWidth(0))
	})
}

const (
	// tsMessageColumns is how wide a type can be before it is broken into lines.
	tsMessageColumns = 52
	// tsInlineColumns is the longest code that stays within its sentence.
	tsInlineColumns = 32
)

// typeScriptMessage shows what TypeScript says as sentences with their types set
// apart as code, each reason under what it explains.
func typeScriptMessage(message string, codeTheme *editor.Theme, family string) {
	theme := ui.Untrack(ui.Current().Theme)
	box := codeTheme.Text.Alpha(0.08)
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n")), "\n") {
		text := strings.TrimLeft(line, " ")
		if text == "" {
			continue
		}
		level := min((len(line)-len(text))/2, 6)
		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Space(1)), s.PaddingLeft(float32(level)*theme.Space(3))).Children(func() {
			var spans []ui.Span
			group := uint32(0)
			flush := func(beforeCode bool) {
				said := ""
				for _, span := range spans {
					said += span.Text
				}
				if strings.Trim(said, " .") != "" {
					if beforeCode {
						last := &spans[len(spans)-1]
						last.Text = strings.TrimRight(last.Text, " ") + ":"
					}
					ui.Spans(spans).Style(smallText(1), s.Width(s.Fill))
				}
				spans = nil
			}
			for _, part := range tsMessageParts(text) {
				if !part.code {
					if len(spans) == 0 {
						part.text = strings.TrimLeft(part.text, " ")
					}
					spans = append(spans, ui.Span{Text: part.text})
					continue
				}
				if !strings.Contains(part.text, "{ ") && len(part.text) <= tsInlineColumns {
					group++
					for _, span := range tsTypeSpans(part.text, family, codeTheme, s.Background(box), s.PaddingX(4), s.Radius(themeRadius(theme, 3))) {
						span.Box = group
						spans = append(spans, span)
					}
					continue
				}
				flush(true)
				ui.Box().Style(s.Width(s.Fill), s.Padding(theme.Space(1.5)), cornerRadius(4), s.Background(box)).Children(func() {
					ui.Spans(tsTypeSpans(formatTSType(part.text, tsMessageColumns-3*level), family, codeTheme)).Style(smallText(1), s.Width(s.Fill))
				})
			}
			flush(false)
		})
	}
}
