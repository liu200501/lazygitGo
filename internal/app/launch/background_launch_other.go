//go:build !linux && !windows

package launch

// SystemError is only told on Linux.
type SystemError string

func (e SystemError) Error() string { return string(e) }

// LaunchServices and the bundled macOS command already own detachment. Other
// platforms keep their existing foreground behavior.
func LaunchInBackground() (bool, error) {
	return false, nil
}
