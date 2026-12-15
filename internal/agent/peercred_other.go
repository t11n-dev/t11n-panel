//go:build !linux

package agent

import (
	"errors"
	"net"
)

// peerUID is only implemented on Linux. Elsewhere (macOS dev) the agent must
// run with panel_uid = -1.
func peerUID(*net.UnixConn) (int, error) {
	return -1, errors.New("peer credential check is only supported on linux")
}
