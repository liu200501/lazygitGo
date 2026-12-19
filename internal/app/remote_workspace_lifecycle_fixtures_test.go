package app

import (
	"sync/atomic"
)

type shutdownTrackingSession struct {
	fakeSession
	closes atomic.Int32
}

func (s *shutdownTrackingSession) Close() error {
	s.closes.Add(1)
	return nil
}
