package forge

import "github.com/FleetingEcho/lazygitGo/internal/safego"

// atOnce runs the reads at the same time and returns the first failure, in
// their order.
func atOnce(reads ...func() error) error {
	failures := make([]error, len(reads))
	var reading safego.Group
	for i, read := range reads {
		reading.Go(func() { failures[i] = read() })
	}
	if err := reading.Wait(); err != nil {
		return err
	}
	for _, err := range failures {
		if err != nil {
			return err
		}
	}
	return nil
}
