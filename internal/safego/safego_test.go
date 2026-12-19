package safego

import "testing"

func TestGoContainsPanic(t *testing.T) {
	done := make(chan struct{})
	Go(func() {
		defer close(done)
		panic("boom")
	})
	<-done
}

func TestGoRunsNormally(t *testing.T) {
	done := make(chan struct{})
	Go(func() { close(done) })
	<-done
}
