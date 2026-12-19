package app

import (
	"testing"
)

func mustLanguageServerProfile(t *testing.T, id string) languageServerProfile {
	t.Helper()
	profile, ok := languageServerProfileByID(id)
	if !ok {
		t.Fatalf("profile %q not found", id)
	}
	return profile
}
