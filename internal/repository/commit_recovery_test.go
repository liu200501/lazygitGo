package repository

import "testing"

func TestInternalRecoveryCommitClassification(t *testing.T) {
	t.Parallel()
	tests := []struct {
		subject       string
		recoveryPoint bool
		helper        bool
		metadata      bool
	}{
		{subject: "lazygitGo workspace metadata", helper: true, metadata: true},
		{subject: "lazygitGo conflicted index snapshot", helper: true},
		{subject: "lazygitGo untracked snapshot", helper: true},
		{subject: "lazygitGo journal recovery", helper: true},
		{subject: "After checkout main", recoveryPoint: true},
		{subject: "After checkout main"},
		{subject: "ordinary user commit"},
	}
	for _, test := range tests {
		t.Run(test.subject, func(t *testing.T) {
			commit := Commit{Subject: test.subject, RecoveryPoint: test.recoveryPoint}
			if got := commit.IsInternalRecoveryHelper(); got != test.helper {
				t.Fatalf("IsInternalRecoveryHelper() = %v, want %v", got, test.helper)
			}
			if got := commit.IsInternalRecoveryMetadata(); got != test.metadata {
				t.Fatalf("IsInternalRecoveryMetadata() = %v, want %v", got, test.metadata)
			}
			if got, want := commit.IsInternalRecovery(), test.recoveryPoint || test.helper; got != want {
				t.Fatalf("IsInternalRecovery() = %v, want %v", got, want)
			}
		})
	}
}
