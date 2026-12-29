package app

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	maxCommitTagStart = 60
	maxCommitTagLabel = 24
)

// commitTagRule is a tag of the user's own, or what the user changed about the
// tag of a type.
type commitTagRule struct {
	// Type names the type that is changed, and is empty for a tag of the user's
	// own. An empty field below then leaves that part as it was.
	Type string `json:"type,omitempty"`
	// Starts are what the subjects start with, as "MR!, Merge request".
	Starts string `json:"starts,omitempty"`
	// Label is the text of the tag, shown as it is written.
	Label string `json:"label,omitempty"`
	// Color is one of accentNames or #rrggbb, as for the accent.
	Color string `json:"color,omitempty"`
	// Off keeps the tag in the settings alone: its titles show as written.
	Off bool `json:"off,omitempty"`
}

// commitTagStarts takes a list of starts apart, each once.
func commitTagStarts(list string) []string {
	var starts []string
	seen := map[string]bool{}
	for _, start := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == '，' || r == '\n' }) {
		start = strings.Join(strings.Fields(start), " ")
		if key := foldTagStart(start); start != "" && !seen[key] {
			seen[key] = true
			starts = append(starts, start)
		}
	}
	return starts
}

// foldTagStart is a start as it is compared.
func foldTagStart(start string) string { return strings.Map(foldSubjectRune, start) }

func (r commitTagRule) normalized() commitTagRule {
	starts := commitTagStarts(r.Starts)
	if r.Type != "" && sameTagStarts(starts, commitTypeStarts()[r.Type]) {
		starts = nil
	}
	r.Starts = strings.Join(starts, ", ")
	r.Label = strings.Join(strings.Fields(r.Label), " ")
	r.Color = normalizeAccent(strings.TrimSpace(r.Color))
	return r
}

func sameTagStarts(a, b []string) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(start string) bool {
		return !slices.ContainsFunc(b, func(other string) bool { return foldTagStart(other) == foldTagStart(start) })
	})
}

// changes says whether a rule for a type changes anything about it.
func (r commitTagRule) changes() bool { return r != commitTagRule{Type: r.Type} }

// starts are the starts in use: those of the type while they are not changed.
func (r commitTagRule) starts() []string {
	if r.Starts == "" && r.Type != "" {
		return commitTypeStarts()[r.Type]
	}
	return commitTagStarts(r.Starts)
}

// name is what the settings call the tag.
func (r commitTagRule) name() string {
	if r.Label != "" {
		return r.Label
	}
	return r.Type
}

// commitTypeStarts are the words each type is written with, its own first.
var commitTypeStarts = sync.OnceValue(func() map[string][]string {
	all := map[string][]string{}
	for _, name := range commitTagTypes() {
		words := append([]string{name}, commitTypeAliases[name]...)
		for _, choice := range i18n.Choices {
			if word := commitTypeWords[choice.Code][name]; word != "" {
				words = append(words, strings.ToLower(word))
			}
		}
		for _, word := range words {
			if commitTypeNamed(word) == name && !slices.Contains(all[name], word) {
				all[name] = append(all[name], word)
			}
		}
	}
	return all
})

// commitTagTypes are the types with a tag: those of the form, and merges.
func commitTagTypes() []string {
	names := []string{"merge"}
	for _, kind := range commitTypes {
		names = append(names, kind.Name)
	}
	return names
}

// foldSubjectRune takes away case and full width, as people type both ! and ！.
func foldSubjectRune(r rune) rune {
	if r >= '！' && r <= '～' {
		r -= '！' - '!'
	}
	return unicode.ToLower(r)
}

// check says what is wrong with a normalized rule, for the user.
func (r commitTagRule) check() error {
	starts := commitTagStarts(r.Starts)
	switch {
	case r.Type == "" && len(starts) == 0:
		return errors.New(tr("Please enter the text that the commit titles start with."))
	case slices.ContainsFunc(starts, func(start string) bool { return utf8.RuneCountInString(start) > maxCommitTagStart }):
		return errors.New(trf("The start of a title has at most %d characters.", maxCommitTagStart))
	case r.Type == "" && r.Label == "":
		return errors.New(tr("Please enter the text of the tag."))
	case utf8.RuneCountInString(r.Label) > maxCommitTagLabel:
		return errors.New(trf("A tag has at most %d characters.", maxCommitTagLabel))
	case r.Type == "" && r.Color == "":
		return errors.New(tr("Please choose a color for the tag."))
	}
	return nil
}

// normalizeCommitTagRules leaves out what cannot be used: a type that is not
// known or not changed, and a start that an earlier tag of the user's has.
func normalizeCommitTagRules(rules []commitTagRule) []commitTagRule {
	var kept []commitTagRule
	types, taken := map[string]bool{}, map[string]bool{}
	for _, rule := range rules {
		rule = rule.normalized()
		if rule.Type != "" {
			if _, known := commitTypeTags[rule.Type]; !known || types[rule.Type] || !rule.changes() || rule.check() != nil {
				continue
			}
			types[rule.Type] = true
		} else {
			starts := slices.DeleteFunc(commitTagStarts(rule.Starts), func(start string) bool { return taken[foldTagStart(start)] })
			rule.Starts = strings.Join(starts, ", ")
			if rule.check() != nil {
				continue
			}
			for _, start := range starts {
				taken[foldTagStart(start)] = true
			}
		}
		kept = append(kept, rule)
	}
	return kept
}

// commitTagRuleIndex finds the rule an imported one takes the place of: that of
// the same type, or the one that shares a start. It is -1 without one.
func commitTagRuleIndex(rules []commitTagRule, rule commitTagRule) int {
	return slices.IndexFunc(rules, func(other commitTagRule) bool {
		if rule.Type != "" || other.Type != "" {
			return rule.Type == other.Type
		}
		return slices.ContainsFunc(rule.starts(), func(start string) bool { return hasTagStart(other, start) })
	})
}

func hasTagStart(rule commitTagRule, start string) bool {
	key := foldTagStart(start)
	return slices.ContainsFunc(rule.starts(), func(other string) bool { return foldTagStart(other) == key })
}

// commitTagMatcher is the rules made ready for matching. It is made once for a
// set of rules, and a new one tells the lists to draw their rows again.
type commitTagMatcher struct {
	source []commitTagRule
	// starts are what the user added, the longest first. They match as written.
	starts []preparedTagStart
	// words are the types' own words, which count with their mark, as in feat:,
	// by the type that has each now.
	words map[string]string
	types map[string]commitTypeTag
}

type preparedTagStart struct {
	start []rune // folded
	tag   commitTypeTag
}

func newCommitTagMatcher(rules []commitTagRule) *commitTagMatcher {
	m := &commitTagMatcher{source: rules, words: map[string]string{}, types: map[string]commitTypeTag{}}
	add := func(start string, tag commitTypeTag) {
		m.starts = append(m.starts, preparedTagStart{[]rune(foldTagStart(start)), tag})
	}
	for _, rule := range rules {
		if rule.Type == "" && !rule.Off {
			for _, start := range rule.starts() {
				add(start, rule.tag())
			}
		}
	}
	for _, name := range commitTagTypes() {
		rule := commitTypeRule(rules, name)
		tag := rule.tag()
		m.types[name] = tag
		if rule.Off {
			continue
		}
		for _, start := range rule.starts() {
			if commitTypeNamed(start) != "" {
				m.words[strings.ToLower(start)] = name
			} else {
				add(start, tag)
			}
		}
	}
	// Of two alike the user's own tag stays before a type's.
	slices.SortStableFunc(m.starts, func(a, b preparedTagStart) int { return len(b.start) - len(a.start) })
	return m
}

// commitTypeRule is what the rules say about a type.
func commitTypeRule(rules []commitTagRule, name string) commitTagRule {
	if at := slices.IndexFunc(rules, func(rule commitTagRule) bool { return rule.Type == name }); at >= 0 {
		return rules[at]
	}
	return commitTagRule{Type: name}
}

// tag is what the rule shows. A color not chosen yet is that of the type, or gray.
func (r commitTagRule) tag() commitTypeTag {
	tag := commitTypeTags[r.Type]
	tag.word = r.name()
	tag.verbatim = r.Label != ""
	color, ok := accentColor(r.Color)
	if !ok && r.Type == "" {
		color, ok = accentChoices["Slate"], true
	}
	if ok {
		tag.dark, tag.light = legibleTagColor(color, true), legibleTagColor(color, false)
	}
	return tag
}

// legibleTagColor is the user's color, lighter in dark themes and darker in
// light ones as far as the text of a tag needs it to be read.
func legibleTagColor(color s.Color, dark bool) s.Color {
	toward, legible := s.RGB(0, 0, 0), func(c s.Color) bool { return relativeLuminance(c) <= 0.16 }
	if dark {
		toward, legible = s.RGB(255, 255, 255), func(c s.Color) bool { return relativeLuminance(c) >= 0.3 }
	}
	result := color
	for step := float32(0.05); step < 1 && !legible(result); step += 0.05 {
		result = color.Mix(toward, step)
	}
	return result
}

// commitTagMatcher is the matcher of the current rules, or nil without any. It
// is asked for in every frame, and made only when the rules have changed.
func (a *app) commitTagMatcher() *commitTagMatcher {
	rules := a.settings.CommitTagRules
	if len(rules) == 0 {
		return nil
	}
	if m := a.commitTags; m != nil && slices.Equal(m.source, rules) {
		return m
	}
	// A copy, so that a change made in place is seen too.
	a.commitTags = newCommitTagMatcher(slices.Clone(rules))
	return a.commitTags
}

// commitTypeTag is the tag of a type, as the user changed it.
func (a *app) commitTypeTag(name string) commitTypeTag {
	if m := a.commitTagMatcher(); m != nil {
		return m.types[name]
	}
	return commitTypeTags[name]
}

// commitTagMarkPattern is what may set the prefix off, as after a type: a scope
// and "!" before a colon, or a dash.
var commitTagMarkPattern = regexp.MustCompile(`(?s)^(?:\s*([!！]?)\s*(?:[(（\[]([^()（）\[\]]*)[)）\]])?\s*([!！]?)\s*[:：]|\s+[-–—]+\s)(.*)$`)

// split takes the start of a subject that has a tag off it: one the user added,
// or else a type. Without rules it is splitTaggedSubject.
func (m *commitTagMatcher) split(subject string) (tag commitTypeTag, breaking bool, rest string, ok bool) {
	if m == nil {
		return splitTaggedSubject(subject)
	}
	trimmed := strings.TrimLeft(subject, subjectSpace)
	for _, own := range m.starts {
		end := cutTagStart(trimmed, own.start)
		if end < 0 {
			continue
		}
		rest, scope := trimmed[end:], ""
		if marks := commitTagMarkPattern.FindStringSubmatch(rest); marks != nil {
			if strings.HasPrefix(marks[4], ":") || strings.HasPrefix(marks[4], "//") {
				continue // code or an address, as for a type
			}
			breaking, scope, rest = marks[1]+marks[3] != "", strings.TrimSpace(marks[2]), marks[4]
		}
		return own.tag, breaking, taggedSubjectRest("", scope, strings.TrimLeft(rest, subjectSpace)), true
	}
	parts, ok := parseCommitSubject(subject)
	tag, known := m.types[m.words[strings.ToLower(parts.word)]]
	if !ok || !known {
		return tag, false, subject, false
	}
	if !tag.verbatim {
		tag.word = parts.word
	}
	return tag, parts.breaking, taggedSubjectRest(parts.lead, parts.scope, parts.text), true
}

// cutTagStart is where the subject goes on after a folded start, or -1. A
// start that ends in a word ends where the word does: MR is not in "MRI scan".
func cutTagStart(subject string, start []rune) int {
	end := 0
	for _, want := range start {
		r, size := utf8.DecodeRuneInString(subject[end:])
		if size == 0 || foldSubjectRune(r) != want {
			return -1
		}
		end += size
	}
	last := start[len(start)-1]
	next, size := utf8.DecodeRuneInString(subject[end:])
	if spacedLetter(last) && (next == '-' || next == '_') {
		next, _ = utf8.DecodeRuneInString(subject[end+size:])
	}
	if spacedLetter(last) && spacedLetter(next) || unicode.IsDigit(last) && unicode.IsDigit(next) {
		return -1
	}
	return end
}

// spacedLetter is a letter of a script that puts spaces between words.
func spacedLetter(r rune) bool {
	return unicode.IsLetter(r) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// --- Settings ---

// commitTagRuleForm is the tag being written in Settings.
type commitTagRuleForm struct {
	open  bool
	index int // of the rule edited, or -1 for a new one
	value commitTagRule
	err   string
}

func (a *app) openCommitTagRuleForm(index int) {
	form := commitTagRuleForm{open: true, index: -1}
	if index >= 0 && index < len(a.settings.CommitTagRules) {
		form.index, form.value = index, a.settings.CommitTagRules[index]
	}
	a.settingsUI.commitTagForm = form
}

// openCommitTypeForm edits the tag of a type. Its words are there to change.
func (a *app) openCommitTypeForm(name string) {
	index := slices.IndexFunc(a.settings.CommitTagRules, func(rule commitTagRule) bool { return rule.Type == name })
	value := commitTypeRule(a.settings.CommitTagRules, name)
	value.Starts = strings.Join(value.starts(), ", ")
	a.settingsUI.commitTagForm = commitTagRuleForm{open: true, index: index, value: value}
}

func (a *app) closeCommitTagRuleForm() { a.settingsUI.commitTagForm = commitTagRuleForm{} }

func (a *app) saveCommitTagRule() {
	form := &a.settingsUI.commitTagForm
	if len(commitTagStarts(form.value.Starts)) == 0 {
		form.err = tr("Please enter the text that the commit titles start with.")
		return
	}
	rule := form.value.normalized()
	if err := rule.check(); err != nil {
		form.err = err.Error()
		return
	}
	if start, other, taken := a.takenTagStart(rule, form.index); taken {
		form.err = trf("“%s” already belongs to the tag “%s”. Please remove it there first, or enter another start.", start, other.name())
		return
	}
	rules := slices.Clone(a.settings.CommitTagRules)
	if form.index >= 0 && form.index < len(rules) {
		rules[form.index] = rule
	} else {
		rules = append(rules, rule)
	}
	a.setCommitTagRules(rules)
}

// takenTagStart finds a start of the rule that another tag has.
func (a *app) takenTagStart(rule commitTagRule, index int) (string, commitTagRule, bool) {
	var others []commitTagRule
	for i, other := range a.settings.CommitTagRules {
		if other.Type == "" && i != index {
			others = append(others, other)
		}
	}
	for _, name := range commitTagTypes() {
		if name != rule.Type {
			others = append(others, commitTypeRule(a.settings.CommitTagRules, name))
		}
	}
	for _, start := range rule.starts() {
		for _, other := range others {
			if hasTagStart(other, start) {
				return start, other, true
			}
		}
	}
	return "", commitTagRule{}, false
}

// setCommitTagRules puts the rules in place and closes the form, whose index
// may be of another rule now. A type that is as it was needs none.
func (a *app) setCommitTagRules(rules []commitTagRule) {
	rules = slices.DeleteFunc(rules, func(rule commitTagRule) bool { return rule.Type != "" && !rule.changes() })
	if len(rules) == 0 {
		rules = nil // as in the defaults
	}
	a.settings.CommitTagRules = rules
	a.closeCommitTagRuleForm()
	a.settingsUI.commitTagsChange++
	a.settingsChanged()
}

// ownCommitTag finds a tag of the user's own by its starts, which no other has.
func (a *app) ownCommitTag(starts string) int {
	return slices.IndexFunc(a.settings.CommitTagRules, func(rule commitTagRule) bool { return rule.Type == "" && rule.Starts == starts })
}

// commitTagSwitch turns one tag on or off. The rows of the dialog stay, so the
// switch keeps the pointer and the focus.
func (a *app) commitTagSwitch(rule commitTagRule) *ui.Signal[bool] {
	index := func() int {
		if rule.Type == "" {
			return a.ownCommitTag(rule.Starts)
		}
		return slices.IndexFunc(a.settings.CommitTagRules, func(other commitTagRule) bool { return other.Type == rule.Type })
	}
	return bindFunc(func() bool {
		at := index()
		return at < 0 || !a.settings.CommitTagRules[at].Off
	}, func(on bool) {
		rules, at := slices.Clone(a.settings.CommitTagRules), index()
		if at < 0 {
			if on || rule.Type == "" {
				return
			}
			rules, at = append(rules, commitTagRule{Type: rule.Type}), len(rules)
		}
		rules[at].Off = !on
		if rules[at].Type != "" && !rules[at].changes() {
			rules = slices.Delete(rules, at, at+1)
		}
		if len(rules) == 0 {
			rules = nil
		}
		a.settings.CommitTagRules = rules
		a.settingsChanged()
	})
}

func (a *app) deleteCommitTagRule(index int) {
	if index >= 0 && index < len(a.settings.CommitTagRules) {
		a.setCommitTagRules(slices.Delete(slices.Clone(a.settings.CommitTagRules), index, index+1))
	}
}

// resetCommitType takes back what the user changed about a type, unless one of
// its words has gone to another tag since.
func (a *app) resetCommitType(name string) {
	if start, other, taken := a.takenTagStart(commitTagRule{Type: name}, -1); taken {
		a.openCommitTypeForm(name)
		a.settingsUI.commitTagForm.err = trf("“%s” already belongs to the tag “%s”. Please remove it there first, or enter another start.", start, other.name())
		return
	}
	a.setCommitTagRules(slices.DeleteFunc(slices.Clone(a.settings.CommitTagRules), func(rule commitTagRule) bool { return rule.Type == name }))
}

// commitTagRuleSettings is the way to the tags, which have a dialog: they are
// too many for the page.
func (a *app) commitTagRuleSettings() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			revealSetting(ui.Text(tr("Custom commit tags")).Style(s.FontWeight(s.Bold)), "Custom commit tags")
			settingsNote(tr("The start of a commit title decides its tag. Add tags of your own, or change which titles a recognized type is for, its text and its color."), 1)
			ui.Show(live(func() bool { return a.settings.HideCommitTypeTags && len(a.settings.CommitTagRules) > 0 }), func() {
				settingsNote(tr("These tags show again when “Show commit types as tags” is on."), 1)
			})
		})
		ui.Row().Children(func() {
			iconTextButton("Manage commit tags", "", tagsIcon, false, func() { a.settingsUI.commitTagsOpen = true })
		})
	})
}

// commitTagsModal is the dialog with the tags. The one that edits a tag opens
// over it, and it stays beneath.
func (a *app) commitTagsModal() {
	a.settingsFormModal(func() bool { return a.settingsUI.commitTagsOpen }, func() string { return "Custom commit tags" }, func() {
		if !a.settingsUI.commitTagForm.open {
			a.settingsUI.commitTagsOpen = false
		}
	}, a.commitTagList)
}

func (a *app) commitTagList() {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.DynamicOn(live(func() int { return a.settingsUI.commitTagsChange }), func(int) {
			var own []commitTagRule
			for _, rule := range a.settings.CommitTagRules {
				if rule.Type == "" {
					own = append(own, rule)
				}
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
						ui.Text(tr("Your own tags")).Style(smallText(1), s.FontWeight(s.Bold))
						if len(own) == 0 {
							settingsNote(tr("No tags of your own yet."), 1)
						}
					})
					iconButton("Add commit tag", "", plusIcon, nil, func() { a.openCommitTagRuleForm(-1) })
				})
				if len(own) > 0 {
					settingsEntries(len(own), "", func(at int) {
						starts := own[at].Starts
						a.commitTagRow(own[at], func(button commitTagButton) {
							button(trf("Edit commit tag %s", starts), "Edit", editIcon, func() { a.openCommitTagRuleForm(a.ownCommitTag(starts)) })
							button(trf("Delete commit tag %s", starts), "Delete", trashIcon, func() { a.deleteCommitTagRule(a.ownCommitTag(starts)) })
						})
					})
				}
				ui.Text(tr("Recognized types")).Style(smallText(1), s.FontWeight(s.Bold))
				names := commitTagTypes()
				settingsEntries(len(names), "", func(at int) {
					rule := commitTypeRule(a.settings.CommitTagRules, names[at])
					a.commitTagRow(rule, func(button commitTagButton) {
						rule.Off = false // the switch takes that back
						if rule.changes() {
							button(trf("Restore commit tag %s", rule.Type), "Restore the original", undoIcon, func() { a.resetCommitType(rule.Type) })
						}
						button(trf("Edit commit tag %s", rule.Type), "Edit", editIcon, func() { a.openCommitTypeForm(rule.Type) })
					})
				})
			})
		})
	})
}

type commitTagButton func(label, tooltip string, icon *ui.SVG, run func())

// commitTagRow is a tag in the list, after what it is for. Its buttons show
// while the pointer is on the row, or Tab has reached them; the switch always.
func (a *app) commitTagRow(rule commitTagRule, buttons func(button commitTagButton)) {
	starts, on := strings.Join(rule.starts(), ", "), a.commitTagSwitch(rule)
	dimmed := s.Dynamic(func() s.Attr {
		if on.Get() {
			return s.Opacity(1)
		}
		return s.Opacity(0.45)
	})
	ui.Row().Group().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10), dimmed).Children(func() {
			ui.Text(starts).Style(s.SingleLine(true), s.Ellipsis("…"), s.Width(240), s.NoShrink(true)).Tooltip(starts)
			ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			commitTypePill(rule.tag(), false, nil, smallText(2))
		})
		buttons(func(label, tooltip string, icon *ui.SVG, run func()) {
			flatIconButton(label, tooltip, icon, 13, 4, nil, run).
				Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
		})
		name := rule.Type
		if name == "" {
			name = rule.Starts
		}
		recordedInput(ui.Switch(on, "")).Label(trf("Enable commit tag %s", name)).Tooltip(tr("Turn this tag on or off"))
	})
}

// commitTagRuleModal is the dialog that adds or edits one.
func (a *app) commitTagRuleModal() {
	form := &a.settingsUI.commitTagForm
	a.settingsFormModal(func() bool { return form.open }, func() string {
		if form.index >= 0 || form.value.Type != "" {
			return "Edit commit tag"
		}
		return "Add commit tag"
	}, a.closeCommitTagRuleForm, a.commitTagRuleEditor)
}

func (a *app) commitTagRuleEditor() {
	form := &a.settingsUI.commitTagForm
	name := form.value.Type
	edit := func(value *string) *ui.Signal[string] {
		return bindFunc(func() string { return *value }, func(text string) { *value, form.err = text, "" })
	}
	// The fields read as one sentence, and what they need is written under them.
	part := func(title, note string, control func()) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
			control()
			if note != "" {
				settingsNote(tr(note), 1)
			}
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
		part("When a commit title starts with", "Separate several with commas, such as MR!, Merge request. Upper and lower case are the same.", func() {
			input := textArea(edit(&form.value.Starts))
			input.Placeholder("MR!")
			input.Lines(1, 6).Style(s.MinHeight(0), s.Width(s.Fill))
			recordedField(input.Element).Label(tr("When a commit title starts with")).AutoFocus()
		})
		note := ""
		if name != "" {
			note = "Optional. Without it, the tag shows the word that the commit uses."
		}
		part("Show this tag", note, func() {
			input := textInput(edit(&form.value.Label))
			if name != "" {
				input.Placeholder(tr("Optional"))
			}
			recordedField(input.Element).Label(tr("Show this tag")).Style(s.Width(s.Fill))
		})
		part("In this color", "", func() {
			original := commitTagRule{Type: name}.tag()
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
				a.colorPicker(colorChoice{
					value: &form.value.Color, noTheme: name == "", presets: true, prefix: "Tag color",
					theme: original.color, themeTip: "The original color of the type",
					custom: "Custom tag color", customTip: "Choose any color for the tag",
					changed: func() { form.err = "" },
				})
			})
		})
		part("In the commit list", "", func() {
			ui.DynamicOn(live(func() commitTagRule { return form.value.normalized() }), commitTagPreview)
		})
		fieldProblem(func() string { return form.err })
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeCommitTagRuleForm))
			navPrimaryButton(tr("Save")).Label(tr("Save commit tag")).OnClick(handler(a.saveCommitTagRule))
		})
	})
}

// commitTagPreview shows titles as they are written and as the lists show them.
func commitTagPreview(rule commitTagRule) {
	if rule.name() == "" {
		rule.Label = tr("Tag")
	}
	if len(rule.starts()) == 0 {
		rule.Starts = "MR!"
	}
	rule.Off = false // what it shows once it is on
	m := newCommitTagMatcher([]commitTagRule{rule})
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(5)).Children(func() {
		for _, title := range rule.examples() {
			tag, _, rest, ok := m.split(title)
			if !ok {
				continue
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.SingleLine(true), s.Ellipsis("…"), s.Width(240), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
				ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.MinWidth(0)).Children(func() {
					commitTypePill(tag, false, nil, smallText(2))
					ui.Text(rest).Style(s.SingleLine(true), s.MinWidth(0))
				})
			})
		}
	})
}

// examples are titles the rule is for: with its first start, and with the last
// one that was added to a type.
func (r commitTagRule) examples() []string {
	starts := r.starts()
	chosen := starts[:1]
	if last := starts[len(starts)-1]; len(starts) > 1 && commitTypeNamed(last) == "" {
		chosen = []string{starts[0], last}
	}
	titles := make([]string, len(chosen))
	for i, start := range chosen {
		if commitTypeNamed(start) != "" {
			start += ":" // the mark that a type's own word needs
		}
		titles[i] = start + " " + tr("Add the login page")
	}
	return titles
}
