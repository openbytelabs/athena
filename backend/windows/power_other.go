//go:build !windows

package windows

import "fmt"

func Sleep() error {
	return fmt.Errorf("sleep unsupported on this system")
}

func Restart() error {
	return fmt.Errorf("restart unsupported on this system")
}

func Shutdown() error {
	return fmt.Errorf("shutdown unsupported on this system")
}
