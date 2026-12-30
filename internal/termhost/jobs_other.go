//go:build !windows && !darwin && !linux

package termhost

// members is empty: shells are not kept here (Supported).
func members(int) []member { return nil }
