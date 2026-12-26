//go:build !windows && !linux && !darwin

package agents

import "time"

// Processes is not read here.
func Processes() []Process { return nil }

func arguments(int) []string { return nil }

func startTime(int) (time.Time, bool) { return time.Time{}, false }
