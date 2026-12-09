package sysinfo

import (
	"os"
	"testing"
)

func TestParseOSReleaseQuoted(t *testing.T) {
	data := []byte("NAME=\"Ubuntu\"\nVERSION=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\nID=ubuntu\n")
	got := parseOSRelease(data)
	if got != "Ubuntu 24.04.1 LTS" {
		t.Errorf("parseOSRelease = %q, want %q", got, "Ubuntu 24.04.1 LTS")
	}
}

func TestParseOSReleaseUnquoted(t *testing.T) {
	data := []byte("PRETTY_NAME=Alpine Linux\n")
	got := parseOSRelease(data)
	if got != "Alpine Linux" {
		t.Errorf("parseOSRelease = %q, want %q", got, "Alpine Linux")
	}
}

func TestParseOSReleaseMissingFallsBackToGOOS(t *testing.T) {
	data := []byte("NAME=\"Something\"\nID=something\n")
	got := parseOSRelease(data)
	if got == "" {
		t.Error("parseOSRelease = empty string, want a fallback value")
	}
}

func TestParseOSReleaseEmptyInput(t *testing.T) {
	got := parseOSRelease([]byte(""))
	if got == "" {
		t.Error("parseOSRelease(\"\") = empty string, want a fallback value")
	}
}

func TestOSPrettyNameOnRealSystem(t *testing.T) {
	// On a real Linux box /etc/os-release should exist and be parseable.
	if _, err := os.Stat("/etc/os-release"); err != nil {
		t.Skip("/etc/os-release not present on this system")
	}
	got := osPrettyName()
	if got == "" {
		t.Error("osPrettyName() = empty string on a real system")
	}
}

func TestProcessInfoFieldsNonEmpty(t *testing.T) {
	p := processInfo()
	if p.UID != os.Getuid() {
		t.Errorf("UID = %d, want %d", p.UID, os.Getuid())
	}
	if p.GID != os.Getgid() {
		t.Errorf("GID = %d, want %d", p.GID, os.Getgid())
	}
	if p.User == "" {
		t.Error("User = empty string, want the resolved username")
	}
}

func TestCollectPopulatesInfo(t *testing.T) {
	info := Collect()
	if info.Hostname == "" {
		t.Error("Hostname = empty string")
	}
	if info.OS == "" {
		t.Error("OS = empty string")
	}
	if info.Arch == "" {
		t.Error("Arch = empty string")
	}
	if info.GoVersion == "" {
		t.Error("GoVersion = empty string")
	}
	if info.StartedAt.IsZero() {
		t.Error("StartedAt = zero time")
	}
	if info.Process.User == "" {
		t.Error("Process.User = empty string")
	}
}

func TestKernelVersionNonEmptyOnUnix(t *testing.T) {
	kv := kernelVersion()
	if kv == "" {
		t.Error("kernelVersion() = empty string on a unix system")
	}
}
