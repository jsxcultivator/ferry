// Package sysinfo collects the handful of host facts ferry's system panel
// shows: hostname, OS pretty name, kernel, arch, version, process identity,
// and disk usage.
package sysinfo

import (
	"os"
	"os/user"
	"runtime"
	"strings"
	"time"

	"github.com/jsxcultivator/ferry/internal/version"
)

// Info is the response shape for GET /api/system (sans disk, added by the
// caller since it needs an fsx.FS to know which filesystem to statfs).
type Info struct {
	Hostname  string
	OS        string
	Kernel    string
	Arch      string
	Version   string
	GoVersion string
	StartedAt time.Time
	Process   ProcessInfo
}

type ProcessInfo struct {
	UID    int
	GID    int
	User   string
	Groups []string
}

var startedAt = time.Now().UTC()

// Collect gathers the static+process facts.
func Collect() Info {
	host, _ := os.Hostname()
	return Info{
		Hostname:  host,
		OS:        osPrettyName(),
		Kernel:    kernelVersion(),
		Arch:      runtime.GOARCH,
		Version:   version.Version,
		GoVersion: runtime.Version(),
		StartedAt: startedAt,
		Process:   processInfo(),
	}
}

func osPrettyName() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	return parseOSRelease(data)
}

// parseOSRelease extracts PRETTY_NAME from the contents of an os-release
// file, stripping surrounding quotes. Falls back to runtime.GOOS.
func parseOSRelease(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			v := strings.TrimPrefix(line, "PRETTY_NAME=")
			return strings.Trim(v, `"`)
		}
	}
	return runtime.GOOS
}

func processInfo() ProcessInfo {
	p := ProcessInfo{UID: os.Getuid(), GID: os.Getgid()}
	if u, err := user.LookupId(itoa(p.UID)); err == nil {
		p.User = u.Username
		if gids, err := u.GroupIds(); err == nil {
			for _, gid := range gids {
				if g, err := user.LookupGroupId(gid); err == nil {
					p.Groups = append(p.Groups, g.Name)
				}
			}
		}
	}
	return p
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
