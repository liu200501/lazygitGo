package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/lanterns"
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/medieval"
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/space"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The examples in the dialog for a background effect. Each is a whole effect in one
// file, to look at, to learn from and to change.

// Those of the app's own effects are the code that the app itself runs.
var lanternExample, spaceExample, medievalExample = lanterns.Source(), space.Source(), medieval.Source()

// effectSample is one of the examples.
type effectSample struct{ name, source string }

// effectSamples are the examples, the short ones first.
func effectSamples() []effectSample {
	return []effectSample{{"Misty mountains", effectExample}, {"Sky lanterns", lanternExample}, {outerSpace, spaceExample}, {"Medieval country", medievalExample}}
}

// effectSampleNow is the name of the example that is in the dialog as it came, "" for
// other code.
func (a *app) effectSampleNow() string {
	now := cleanEffectSource(a.effectEditor.source)
	for _, sample := range effectSamples() {
		if now == cleanEffectSource(sample.source) {
			return sample.name
		}
	}
	return ""
}

// showEffectSample puts an example in the dialog. It asks first where that would lose
// what the user wrote.
func (a *app) showEffectSample(sample effectSample) {
	state := &a.effectEditor
	now := a.effectSampleNow()
	if now == sample.name {
		return
	}
	show := func() {
		if state.open {
			state.source = sample.source
			a.checkEffectSource()
		}
	}
	if cleanEffectSource(state.source) == "" || now != "" || !a.effectChanged() {
		show()
		return
	}
	a.askConfirm(confirmRequest{
		title: "Replace your code with the example?", message: "What you wrote here is lost.",
		badges:       []confirmBadge{{label: tr("Example"), value: backdropName(sample.name)}},
		confirmLabel: "Replace", destructive: true, run: show,
	})
}

// effectSampleSelect chooses among the examples, and names the one on show.
func (a *app) effectSampleSelect() {
	label := live(func() string {
		if name := a.effectSampleNow(); name != "" {
			return backdropName(name)
		}
		return tr("Examples")
	})
	button := compactTextButton(navButton("")).Label(tr("Examples")).Tooltip(tr("Start from an effect that works, and switch between them to compare"))
	button.Style(s.Gap(6))
	button.Children(func() {
		ui.Icon(sparkIcon).Style(s.FontSize(14))
		ui.Text(label)
		ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		now := a.effectSampleNow()
		for _, sample := range effectSamples() {
			m.Item(backdropName(sample.name)).Radio(sample.name == now).OnClick(handler(func() { a.showEffectSample(sample) }))
		}
	}))
}
