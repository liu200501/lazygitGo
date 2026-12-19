package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func cloneOptionsFixture() (repository.CloneOptions, string) {
	destination := nativePath("/tmp/clone-tests/project")
	return repository.CloneOptions{
		URL: "https://example.com/owner/project.git", Destination: destination, Branch: "topic",
	}, destination
}
