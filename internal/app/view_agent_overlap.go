package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

import ()

const agentOverlapVisibleFindingLimit = 100

func (a *app) agentOverlapModal() {
	state := &a.agents.overlap
	a.repositoryFormModal(&state.open, 860, "Parallel change risks",
		"Base-to-final results, including committed and dirty output. Findings are review hints, not predicted merge conflicts.", fileBracesIcon, func() {
			ui.DynamicOn(live(func() string {
				return agentViewKey(state.loading, state.errors, fmt.Sprintf("%+v", state.report))
			}), func(string) { a.agentOverlapReport() })
		})
}

func (a *app) agentOverlapReport() {
	state := &a.agents.overlap
	muted := s.TextColor(s.Palette.TextMuted)
	warning := s.TextColor(s.Palette.Warning)
	scroll := func(height float32, gap float32, content func()) {
		ui.ScrollView().Style(s.MaxHeight(height), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(gap), s.NoShrink(true)).Children(content)
		})
	}
	if state.loading {
		ui.Text(tr("Analyzing explicit task worktrees…")).Style(muted)
		return
	}
	if len(state.errors) > 0 {
		ui.Text(tr("Some tasks could not be analyzed; findings below are partial.")).Style(warning)
		scroll(90, 4, func() {
			for _, failure := range state.errors {
				ui.Text(failure).Style(warning).Selectable()
			}
		})
	}
	if len(state.report.Findings) == 0 {
		ui.Text(tr("No shared-path risks found in the analyzed results.")).Style(s.TextColor(s.Palette.Success))
	} else {
		ui.Text(trf("%d review findings", len(state.report.Findings))).Style(s.FontWeight(s.Bold))
		scroll(360, 12, func() {
			for index, finding := range state.report.Findings {
				if index == agentOverlapVisibleFindingLimit {
					ui.Text(trf("Showing the first %d findings; narrow the task set for a smaller report.", agentOverlapVisibleFindingLimit)).Style(muted)
					break
				}
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(agentOverlapFindingTitle(finding)).Style(s.FontWeight(s.Bold)).Selectable()
					ui.Text(finding.Path).Style(s.TextColor(s.Palette.Accent)).Selectable()
					if detail := agentOverlapFindingDetail(finding); detail != "" {
						ui.Text(detail).Style(smallText(1), muted).Selectable()
					}
				})
			}
		})
	}
	if len(state.report.Diagnostics) > 0 {
		ui.Text(tr("Some patch details could not be interpreted.")).Style(warning)
		scroll(80, 3, func() {
			for _, diagnostic := range state.report.Diagnostics {
				ui.Text(agentOverlapDiagnostic(diagnostic)).Style(muted).Selectable()
			}
		})
	}
	ui.Row().Style(s.Justify(s.End)).Children(func() {
		navPrimaryButton(tr("Analyze again")).OnClick(handler(a.beginAgentOverlapAnalysis))
	})
}
