//go:build linux

package main

import "syscall"

const (
	prCapAmbient         = 47 // PR_CAP_AMBIENT
	prCapAmbientClearAll = 4  // PR_CAP_AMBIENT_CLEAR_ALL
)

// dropAmbientCaps clears the ambient capability set on every thread.
//
// The systemd unit grants CAP_NET_BIND_SERVICE as an ambient capability
// so Ferry can open ports 80/443 for a custom domain. Ambient capabilities
// survive execve, so without this every terminal shell Ferry spawns would
// inherit it too. Clearing the ambient set keeps the capability in Ferry's
// own permitted/effective sets while making sure child processes start
// with none.
func dropAmbientCaps() error {
	_, _, errno := syscall.AllThreadsSyscall(syscall.SYS_PRCTL, prCapAmbient, prCapAmbientClearAll, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
