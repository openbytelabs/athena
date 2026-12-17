//go:build !windows

package windows

import "fmt"

func ProcessRunning(name string) bool {
	return false
}

func MediaKey(action string) error {
	return fmt.Errorf("media control unsupported on this system")
}
