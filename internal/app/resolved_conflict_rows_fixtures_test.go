package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func newAddAddConflict(t *testing.T) (string, repository.Session) {
	t.Helper()
	return newFileRecoveryConflict(t, conflictVersions{
		name: "conflict.txt", base: []byte("base\n"), current: []byte("current\n"), incoming: []byte("incoming\n"),
	})
}
