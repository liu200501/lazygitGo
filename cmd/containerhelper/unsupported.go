//go:build !linux && !darwin

// The helper runs in Linux containers only; this keeps "go build ./..." whole.
package main

func main() {}
