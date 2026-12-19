package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// afterStagedCheck runs commit once the staged changes have been looked over
// for secrets and very large files, asking first when something was found. A
// check that cannot run does not stand in the way of committing.
func (a *app) afterStagedCheck(commit func()) {
	checker, ok := a.session.(repository.CommitRiskSession)
	if !ok {
		commit()
		return
	}
	if a.actionBusy || a.commitChecking {
		return
	}
	a.commitChecking = true
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		risks, err := checker.StagedRisks(ctx)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.commitChecking = false
			if err != nil || len(risks) == 0 {
				commit()
				return
			}
			a.askConfirm(confirmRequest{
				title:        "Check before committing",
				message:      "The staged changes may hold something that should not be committed. Once pushed, it is hard to remove from history.",
				confirmLabel: "Commit anyway",
				destructive:  true,
				notice:       func() confirmNotice { return confirmNotice{items: commitRiskList(risks), warn: true} },
				run:          commit,
			})
		})
	}()
}

// commitRiskList writes the findings one to a line.
func commitRiskList(risks []repository.CommitRisk) []string {
	var lines []string
	for _, risk := range risks {
		switch risk.Kind {
		case repository.RiskSecretContent:
			lines = append(lines, trf("%s line %d: looks like a %s", risk.Path, risk.Line, tr(risk.What)))
		case repository.RiskSecretFile:
			lines = append(lines, trf("%s: this kind of file usually holds secrets", risk.Path))
		case repository.RiskLargeFile:
			lines = append(lines, trf("%s: large file (%d MB)", risk.Path, risk.Bytes>>20))
		}
	}
	return lines
}
