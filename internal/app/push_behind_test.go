package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestOnlyBehindIsPullNotPush(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		review repository.PushReview
		want   bool
	}{
		"remote ahead only":        {repository.PushReview{BehindTotal: 7}, true},
		"local commits too":        {repository.PushReview{Total: 1, BehindTotal: 7}, false},
		"nothing either way":       {repository.PushReview{}, false},
		"branch not on remote yet": {repository.PushReview{BehindTotal: 3, NewBranch: true}, false},
		"stacked branches":         {repository.PushReview{BehindTotal: 2, Stack: []string{"topic"}}, false},
	} {
		if got := onlyBehind(tc.review); got != tc.want {
			t.Errorf("%s: onlyBehind = %v, want %v", name, got, tc.want)
		}
	}
}
