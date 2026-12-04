//go:build (!darwin || !cgo) && !windows

package platform

import "errors"

func ApprovePairing(string) (bool, error) {
	return false, errors.New("pairing approval requires the macOS or Windows desktop")
}
