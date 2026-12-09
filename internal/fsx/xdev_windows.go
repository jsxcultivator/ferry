//go:build windows

package fsx

func isCrossDevice(err error) bool { return false }
