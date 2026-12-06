//go:build windows

package sqlite

// folderWritable reports whether this process may create a file in dir.
// Windows does not refuse a file to a folder marked read-only: a refusal
// there comes from its access lists, which SQLite reports as a read-only
// database.
func folderWritable(string) bool { return true }
