package executil

import "sync"

// BoundedOutput retains only the newest output. A command can be
// arbitrarily verbose, but neither memory nor a later error may grow with it.
type BoundedOutput struct {
	mu    sync.Mutex
	data  []byte
	Limit int
}

func (b *BoundedOutput) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	original := len(p)
	if len(p) >= b.Limit {
		b.data = append(b.data[:0], p[len(p)-b.Limit:]...)
		return original, nil
	}
	if excess := len(b.data) + len(p) - b.Limit; excess > 0 {
		copy(b.data, b.data[excess:])
		b.data = b.data[:len(b.data)-excess]
	}
	b.data = append(b.data, p...)
	return original, nil
}

func (b *BoundedOutput) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(append([]byte(nil), b.data...))
}
