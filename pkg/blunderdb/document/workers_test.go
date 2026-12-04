package document

import (
	"os"
	"path/filepath"
	"testing"
)

// The memory a cgroup v2 may still use is its limit less its use; without
// a limit, or without a cgroup v2, it says nothing.
func TestCgroupMemory(t *testing.T) {
	root := t.TempDir()
	group := filepath.Join(root, "user.slice", "app")
	if err := os.MkdirAll(group, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	self := filepath.Join(root, "cgroup")
	write(self, "0::/user.slice/app\n")
	write(filepath.Join(group, "memory.current"), "1073741824\n")
	write(filepath.Join(group, "memory.max"), "4294967296\n")
	if left, ok := cgroupMemory(self, root); !ok || left != 3<<30 {
		t.Errorf("a limited cgroup: %d, %v", left, ok)
	}
	write(filepath.Join(group, "memory.max"), "max\n")
	if left, ok := cgroupMemory(self, root); ok {
		t.Errorf("an unlimited cgroup limits to %d", left)
	}
	write(self, "1:memory:/user.slice/app\n")
	if left, ok := cgroupMemory(self, root); ok {
		t.Errorf("a cgroup v1 limits to %d", left)
	}
	if _, ok := cgroupMemory(filepath.Join(root, "none"), root); ok {
		t.Error("no cgroup file limits")
	}
}
