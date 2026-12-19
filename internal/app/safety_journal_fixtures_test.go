package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func recoverableJournalRecord(id, summary string) repository.OperationRecord {
	return repository.OperationRecord{
		ID:        id,
		Summary:   summary,
		Status:    repository.OperationSucceeded,
		CreatedAt: 1_700_000_000,
		UndoKind:  repository.UndoRestoreWork,
	}
}
