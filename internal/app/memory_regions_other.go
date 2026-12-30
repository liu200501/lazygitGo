//go:build !darwin

package app

// Only macOS tells the heap and the window's buffers apart from the rest.
func chargedRegions() (goHeap, windowBuffers uint64) { return 0, 0 }
