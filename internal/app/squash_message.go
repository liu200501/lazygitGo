package app

import "strings"

// squashSubjects reads the commits' subjects out of the message Git prepares for
// a squash: a "commit <hash>" line, its headers, then the message indented.
func squashSubjects(message string) []string {
	var subjects []string
	wanted, inMessage := false, false
	for line := range strings.SplitSeq(message, "\n") {
		switch {
		case strings.HasPrefix(line, "commit "):
			wanted, inMessage = true, false
		case wanted && line == "":
			inMessage = true
		case wanted && inMessage && strings.HasPrefix(line, "    "):
			subjects = append(subjects, strings.TrimSpace(line))
			wanted = false
		}
	}
	return subjects
}

// seedSquashMessage fills an empty commit box after a squash merge: the one
// commit's own subject, or the branch's name over a list of its commits.
func (a *app) seedSquashMessage(branch, message string) {
	if strings.TrimSpace(a.commitSummary) != "" || strings.TrimSpace(a.commitBody) != "" {
		return
	}
	switch subjects := squashSubjects(message); len(subjects) {
	case 0:
	case 1:
		a.commitSummary = subjects[0]
	default:
		a.commitSummary = "Squash merge " + branch
		a.commitBody = "- " + strings.Join(subjects, "\n- ")
	}
}
