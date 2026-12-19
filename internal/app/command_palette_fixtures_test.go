package app

import ()

func catalogCandidate(candidates []commandCandidate, id commandID) (commandCandidate, bool) {
	for _, candidate := range candidates {
		if candidate.ID == id {
			return candidate, true
		}
	}
	return commandCandidate{}, false
}
