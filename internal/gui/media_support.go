package gui

import (
	"bufio"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
)

// MediaSupport says whether the webview can be given a <video> or a player frame. WebKitGTK
// builds its audio sink from GStreamer's autoaudiosink when the player is created, and
// aborts its web process when that element is missing: the window stays on screen, dead.
// The check reads plugin files, not the GStreamer registry, so it needs neither cgo nor
// gst-inspect-1.0.
type MediaSupport struct {
	// Playable is false only when a missing plugin would crash the webview.
	Playable bool `json:"playable"`
	// Missing lists the GStreamer plugins absent, the fatal one first.
	Missing []string `json:"missing"`
	// Command installs the plugins on the running distribution; "" when it is not known.
	Command string `json:"command"`
}

// mediaFatalPlugins crash the webview when absent (gst-plugins-good's autodetect provides
// autoaudiosink); mediaCodecPlugins only make a file fail to play (MP4 demuxer, and the
// gst-libav decoders for H.264 and AAC).
var (
	mediaFatalPlugins = []string{"autodetect"}
	mediaCodecPlugins = []string{"isomp4", "libav"}
)

var (
	mediaSupportOnce   sync.Once
	mediaSupportCached MediaSupport
)

// MediaSupport reports, once per run, whether the video pane may mount a player. Outside
// Linux the answer is always yes: WebView2 and WKWebView report a missing codec as a media
// error instead of crashing.
func (a *App) MediaSupport() MediaSupport {
	mediaSupportOnce.Do(func() {
		mediaSupportCached = detectMediaSupport(goruntime.GOOS, os.Getenv, readOSRelease("/etc/os-release"))
	})
	return mediaSupportCached
}

func detectMediaSupport(goos string, getenv func(string) string, osRelease map[string]string) MediaSupport {
	if goos != "linux" {
		return MediaSupport{Playable: true}
	}
	found, known := gstPlugins(gstPluginDirs(getenv))
	// No plugin directory at all is a layout this check does not know (GStreamer may be
	// built elsewhere): blocking the player on a guess would be worse than not knowing.
	if !known {
		return MediaSupport{Playable: true}
	}
	rep := MediaSupport{Playable: true}
	for _, p := range mediaFatalPlugins {
		if !found[p] {
			rep.Playable = false
			rep.Missing = append(rep.Missing, p)
		}
	}
	for _, p := range mediaCodecPlugins {
		if !found[p] {
			rep.Missing = append(rep.Missing, p)
		}
	}
	if len(rep.Missing) > 0 {
		rep.Command = gstInstallCommand(osRelease)
	}
	return rep
}

// gstPluginDirs follows GStreamer's own lookup: GST_PLUGIN_PATH adds directories,
// GST_PLUGIN_SYSTEM_PATH replaces the built-in ones, each with its _1_0 variant first.
func gstPluginDirs(getenv func(string) string) []string {
	split := func(names ...string) []string {
		for _, n := range names {
			if v := getenv(n); v != "" {
				return filepath.SplitList(v)
			}
		}
		return nil
	}
	dirs := split("GST_PLUGIN_PATH_1_0", "GST_PLUGIN_PATH")
	if sys := split("GST_PLUGIN_SYSTEM_PATH_1_0", "GST_PLUGIN_SYSTEM_PATH"); sys != nil {
		return append(dirs, sys...)
	}
	if home := getenv("HOME"); home != "" {
		dirs = append(dirs, filepath.Join(home, ".local/share/gstreamer-1.0/plugins"))
	}
	dirs = append(dirs, "/usr/lib/gstreamer-1.0", "/usr/lib64/gstreamer-1.0", "/usr/local/lib/gstreamer-1.0",
		"/app/lib/gstreamer-1.0")
	// Debian's multiarch triplets, and the Flatpak runtimes built the same way.
	triplets, _ := filepath.Glob("/usr/lib/*/gstreamer-1.0")
	return append(dirs, triplets...)
}

// gstPlugins returns the plugin names found (libgst<name>.so) and whether any plugin was.
func gstPlugins(dirs []string) (map[string]bool, bool) {
	found := map[string]bool{}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			n := e.Name()
			if strings.HasPrefix(n, "libgst") && strings.HasSuffix(n, ".so") {
				found[strings.TrimSuffix(strings.TrimPrefix(n, "libgst"), ".so")] = true
			}
		}
	}
	return found, len(found) > 0
}

func readOSRelease(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if ok {
			out[k] = strings.Trim(v, `"'`)
		}
	}
	return out
}

// gstInstallCommand names the packages of the manual (good, bad, libav) for the
// distribution family os-release describes; "" for a family it does not know.
func gstInstallCommand(osRelease map[string]string) string {
	ids := strings.Fields(osRelease["ID"] + " " + osRelease["ID_LIKE"])
	has := func(want ...string) bool {
		for _, id := range ids {
			for _, w := range want {
				if id == w {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("arch"):
		return "sudo pacman -S --needed gst-plugins-good gst-plugins-bad gst-libav"
	case has("fedora", "rhel"):
		return "sudo dnf install gstreamer1-plugins-good gstreamer1-plugins-bad-free gstreamer1-libav"
	case has("debian", "ubuntu"):
		return "sudo apt install gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-libav"
	}
	return ""
}
