//go:build !windows

package app

func onNetworkDrive(string) bool { return false }
