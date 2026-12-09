package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pluginDir makes a GStreamer plugin directory holding libgst<name>.so for each name.
func pluginDir(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, "libgst"+n+".so"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

var archRelease = map[string]string{"ID": "arch"}

func TestMediaSupport_MissingAutodetectRefusesThePlayer(t *testing.T) {
	dir := pluginDir(t, "coreelements", "playback", "isomp4", "libav")
	rep := detectMediaSupport("linux", envOf(map[string]string{"GST_PLUGIN_SYSTEM_PATH_1_0": dir}), archRelease)
	if rep.Playable {
		t.Fatal("without autoaudiosink the webview crashes: the player must not mount")
	}
	if len(rep.Missing) != 1 || rep.Missing[0] != "autodetect" {
		t.Fatalf("missing = %v, want [autodetect]", rep.Missing)
	}
	if !strings.Contains(rep.Command, "pacman") || !strings.Contains(rep.Command, "gst-plugins-good") {
		t.Fatalf("command = %q", rep.Command)
	}
}

func TestMediaSupport_MissingDecodersOnlyReported(t *testing.T) {
	dir := pluginDir(t, "coreelements", "autodetect")
	rep := detectMediaSupport("linux", envOf(map[string]string{"GST_PLUGIN_SYSTEM_PATH": dir}),
		map[string]string{"ID": "linuxmint", "ID_LIKE": "ubuntu debian"})
	if !rep.Playable {
		t.Fatal("missing decoders give a media error, not a crash")
	}
	if strings.Join(rep.Missing, ",") != "isomp4,libav" {
		t.Fatalf("missing = %v", rep.Missing)
	}
	if !strings.HasPrefix(rep.Command, "sudo apt install gstreamer1.0-plugins-good") {
		t.Fatalf("command = %q", rep.Command)
	}
}

func TestMediaSupport_PluginPathAddsToSystemPath(t *testing.T) {
	sys := pluginDir(t, "coreelements", "isomp4", "libav")
	extra := pluginDir(t, "autodetect")
	env := map[string]string{"GST_PLUGIN_SYSTEM_PATH_1_0": sys, "GST_PLUGIN_PATH_1_0": extra}
	rep := detectMediaSupport("linux", envOf(env), map[string]string{"ID": "fedora"})
	if !rep.Playable || len(rep.Missing) != 0 || rep.Command != "" {
		t.Fatalf("all plugins present across both paths: %+v", rep)
	}
}

func TestMediaSupport_UnknownLayoutAndOtherSystemsPlay(t *testing.T) {
	empty := t.TempDir()
	if rep := detectMediaSupport("linux", envOf(map[string]string{"GST_PLUGIN_SYSTEM_PATH_1_0": empty}), archRelease); !rep.Playable {
		t.Fatal("no plugin found anywhere is a layout the check does not know, not a missing plugin")
	}
	for _, goos := range []string{"windows", "darwin"} {
		if rep := detectMediaSupport(goos, envOf(nil), nil); !rep.Playable || rep.Missing != nil {
			t.Fatalf("%s: %+v", goos, rep)
		}
	}
}

func TestGstInstallCommand_UnknownDistribution(t *testing.T) {
	if c := gstInstallCommand(map[string]string{"ID": "gentoo"}); c != "" {
		t.Fatalf("command = %q", c)
	}
	if c := gstInstallCommand(map[string]string{"ID": "endeavouros", "ID_LIKE": "arch"}); !strings.Contains(c, "pacman") {
		t.Fatalf("command = %q", c)
	}
}

func TestOpenVideoExternally_LocalVideoOnly(t *testing.T) {
	var opened []string
	orig := openFile
	openFile = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { openFile = orig })
	dir := t.TempDir()
	video := filepath.Join(dir, "match.mp4")
	doc := filepath.Join(dir, "run.sh")
	for _, p := range []string{video, doc} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{}
	if err := a.OpenVideoExternally(video, 5000); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenVideoExternally(doc, 0); err == nil {
		t.Fatal("a file that is not a video must not be opened")
	}
	if err := a.OpenVideoExternally(filepath.Join(dir, "gone.mp4"), 0); err == nil {
		t.Fatal("a missing file must be an error")
	}
	if len(opened) != 1 || opened[0] != video {
		t.Fatalf("opened = %v", opened)
	}
}
