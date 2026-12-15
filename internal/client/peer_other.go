//go:build !linux

package client

import "errors"

func peerPID(string) (int, error) {
	return 0, errors.New("finding the afkd pid is only supported on linux")
}
