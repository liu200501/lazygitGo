package app

import "testing"

func TestWorkingDescriptionNamesWhatIsRunning(t *testing.T) {
	for message, want := range map[string]string{
		"Deleted branch feature/x":         "Deleting branch feature/x",
		"Checked out new branch topic":     "Creating and checking out branch topic",
		"Backed up main to backup/main":    "Backing up main to backup/main",
		"Merged topic into main":           "Merging topic into main",
		"Pulled the latest changes":        "Pulling the latest changes",
		"Something this table does not do": "",
		"":                                 "",
	} {
		if got := workingDescription(message); got != want {
			t.Errorf("workingDescription(%q) = %q, want %q", message, got, want)
		}
	}
}
