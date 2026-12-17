//go:build !windows

package windows

import "fmt"

func VolumeState() (int, bool, error) {
	return 0, false, fmt.Errorf("volume control unsupported on this system")
}

func SetVolumeState(level int, muted *bool) error {
	return fmt.Errorf("volume control unsupported on this system")
}
