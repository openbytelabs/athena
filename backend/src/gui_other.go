//go:build !windows

package main

import (
	"errors"
)

func RunGUI(url string) error {
	_ = url
	return errors.New("masaustu pencere yalnizca windows surumunde destekleniyor")
}
