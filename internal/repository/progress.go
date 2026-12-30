package repository

import "context"

// ActionStep is what a running action is busy with, for the window to show.
type ActionStep int

const (
	// StepGit is the action's own Git command.
	StepGit ActionStep = iota
	// StepRecoveryPoint saves the work as it is before the action, for Undo.
	StepRecoveryPoint
	// StepVerify records what the action left, which Undo checks later.
	StepVerify
)

type actionStepKey struct{}

// WithActionSteps makes the actions run with the returned context report each
// step they enter. report may be called from any goroutine.
func WithActionSteps(ctx context.Context, report func(ActionStep)) context.Context {
	return context.WithValue(ctx, actionStepKey{}, report)
}

func enterStep(ctx context.Context, step ActionStep) {
	if report, ok := ctx.Value(actionStepKey{}).(func(ActionStep)); ok && report != nil {
		report(step)
	}
}
