//go:build windows

package fsx

// DiskUsage is unsupported on Windows; ferry only targets Linux deployments.
func (f *FS) DiskUsage() (total, free, used uint64, err error) {
	return 0, 0, 0, nil
}
