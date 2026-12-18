//go:build !darwin

package auth

import "errors"

func Authenticate(string) error {
	return errors.New("authentication needs macOS")
}
