package gui

import (
	"testing"
)

// Flatpak sets FLATPAK_ID for every app; BLUNDERDB_PACKAGE_CHANNEL forces it on.
func TestIsPackageManaged_EnvVars(t *testing.T) {
	for env, value := range map[string]string{
		"FLATPAK_ID":                "io.github.kevung.blunderDB",
		"BLUNDERDB_PACKAGE_CHANNEL": "aur",
	} {
		t.Run(env, func(t *testing.T) {
			t.Setenv(env, value)
			if !isPackageManaged() {
				t.Errorf("isPackageManaged() = false with %s set, want true", env)
			}
		})
	}
}

// TestCheckForUpdate_PackageManagedSkipsNetworkCall: a package-managed
// install never attempts the request.
func TestCheckForUpdate_PackageManagedSkipsNetworkCall(t *testing.T) {
	t.Setenv("FLATPAK_ID", "io.github.kevung.blunderDB")

	a := NewApp(nil)
	result, err := a.CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if !result.PackageManaged {
		t.Error("result.PackageManaged = false, want true")
	}
	if result.LatestVersion != "" {
		t.Errorf("result.LatestVersion = %q, want empty when package-managed", result.LatestVersion)
	}
}
