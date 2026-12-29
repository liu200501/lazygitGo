//go:build !windows && !linux && !darwin

package agents

import "time"

// Processes is not read here.
func Processes() []Process { return nil }

func arguments(int) []string { return nil }

func variable(int, string) string { return "" }

func bornAt(int) int64 { return 0 }

func startTime(int) (time.Time, bool) { return time.Time{}, false }

func programFile(int) string { return "" }
