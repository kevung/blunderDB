//go:build !windows

package sqlite

import "syscall"

// folderWritable reports whether this process may create a file in dir.
func folderWritable(dir string) bool {
	return syscall.Access(dir, 0x2) == nil // W_OK
}
