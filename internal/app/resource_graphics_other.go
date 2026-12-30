//go:build !darwin && !windows

package app

const separateVideoMemory = false

// Only macOS and Windows report the graphics driver's memory apart from the rest.
func graphicsDriverMemory() uint64 { return 0 }
