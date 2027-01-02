package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"github.com/oschina/mothx/native/resources"
)

const (
	nativeAppName                   = "MothX Native"
	generatedLinuxDesktopEntryKey   = "X-MothX-Generated"
	generatedLinuxDesktopEntryValue = generatedLinuxDesktopEntryKey + "=true"
)

// nativeAppIcon is the square MothX app icon used by the Dock, taskbar,
// window switcher and task reminders: the full-colour brand mark on a white
// rounded tile, the same composition as the tray icon. Source builds
// (`go run`, `make native-build`, `make native-install`) carry no OS bundle or
// executable icon resource, so the shell also sets it at runtime.
func nativeAppIcon() []byte {
	return resources.IconPNG
}

// applyNativeAppIcon gives the process the MothX icon: the Dock icon on macOS
// and the default window icon on Linux and Windows. It runs before the main
// window is created so that window inherits the icon. On Linux it also
// registers a hidden desktop entry for taskbars that resolve the icon through
// StartupWMClass instead of _NET_WM_ICON.
func applyNativeAppIcon() {
	icon := nativeAppIcon()
	if len(icon) == 0 {
		return
	}
	_ = mygo.App.Dock.SetIcon(icon)
	if runtime.GOOS == "linux" {
		applyLinuxTaskbarIcon(icon)
	}
}

// applyNativeWindowIcon gives the main window its own MothX icon for the
// taskbar and window switcher on Linux and Windows. macOS windows take no
// icon of their own; their Dock icon comes from the application.
func applyNativeWindowIcon(win *mygo.Window) {
	if win == nil {
		return
	}
	if icon := nativeAppIcon(); len(icon) > 0 {
		_ = win.SetIcon(icon)
	}
}

func applyLinuxTaskbarIcon(icon []byte) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	dataDirs := filepath.SplitList(strings.TrimSpace(os.Getenv("XDG_DATA_DIRS")))
	if len(dataDirs) == 0 {
		dataDirs = []string{"/usr/local/share", "/usr/share"}
	}
	registerLinuxTaskbarIcon(icon, exe, dataHome, dataDirs)
}

// registerLinuxTaskbarIcon gives the running executable a hidden desktop
// entry of its own when no installed entry names its window class. Xfce's
// docklike taskbar reads the icon of a window's desktop entry (matched by
// StartupWMClass) rather than _NET_WM_ICON, so source builds and
// `make native-install` launches would otherwise fall back to a generic
// icon. The entry stays out of application menus and carries
// X-MothX-Generated so a later launch refreshes its Exec path.
func registerLinuxTaskbarIcon(icon []byte, exe, dataHome string, dataDirs []string) string {
	exe = strings.TrimSpace(exe)
	dataHome = strings.TrimSpace(dataHome)
	if len(icon) == 0 || exe == "" || dataHome == "" {
		return ""
	}
	class := strings.TrimSuffix(filepath.Base(exe), ".exe")
	if class == "" || class == "." || strings.ContainsAny(class, `/\`) {
		return ""
	}
	if linuxDesktopEntryForClassExists(class, dataHome, dataDirs) {
		return ""
	}
	iconPath := filepath.Join(dataHome, "mothx-native", "icon.png")
	if writeFileIfChanged(iconPath, icon, 0o644) != nil {
		return ""
	}
	entryPath := filepath.Join(dataHome, "applications", class+".desktop")
	entry := linuxTaskbarDesktopEntry(class, exe, iconPath)
	if writeFileIfChanged(entryPath, entry, 0o644) != nil {
		return ""
	}
	return entryPath
}

func linuxDesktopEntryForClassExists(class, dataHome string, dataDirs []string) bool {
	appDirs := []string{filepath.Join(dataHome, "applications")}
	for _, dir := range dataDirs {
		if dir = strings.TrimSpace(dir); dir != "" {
			appDirs = append(appDirs, filepath.Join(dir, "applications"))
		}
	}
	for _, appDir := range appDirs {
		data, err := os.ReadFile(filepath.Join(appDir, class+".desktop"))
		if err == nil && !isGeneratedLinuxDesktopEntry(data) {
			return true
		}
	}
	for _, appDir := range appDirs {
		entries, err := os.ReadDir(appDir)
		if err != nil {
			continue
		}
		for _, item := range entries {
			if item.IsDir() || !strings.HasSuffix(item.Name(), ".desktop") || item.Name() == class+".desktop" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(appDir, item.Name()))
			if err != nil || isGeneratedLinuxDesktopEntry(data) {
				continue
			}
			if desktopEntryStartupWMClass(data) == class {
				return true
			}
		}
	}
	return false
}

func isGeneratedLinuxDesktopEntry(data []byte) bool {
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == generatedLinuxDesktopEntryValue {
			return true
		}
	}
	return false
}

func desktopEntryStartupWMClass(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "StartupWMClass="); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func linuxTaskbarDesktopEntry(class, exe, iconPath string) []byte {
	var b strings.Builder
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Name=" + nativeAppName + "\n")
	b.WriteString("Comment=MothX desktop client\n")
	b.WriteString("Exec=" + desktopExecPath(exe) + "\n")
	b.WriteString("Icon=" + iconPath + "\n")
	b.WriteString("StartupWMClass=" + class + "\n")
	b.WriteString("Categories=Development;\n")
	b.WriteString("Terminal=false\n")
	b.WriteString("NoDisplay=true\n")
	b.WriteString(generatedLinuxDesktopEntryValue + "\n")
	return []byte(b.String())
}

// desktopExecPath quotes an executable path for the Exec key of a desktop
// entry: literal percent signs become %%, and paths with reserved characters
// are double-quoted with backslash, double quote, backtick and dollar
// escaped, as the Desktop Entry Specification requires.
func desktopExecPath(path string) string {
	path = strings.ReplaceAll(path, "%", "%%")
	if !strings.ContainsAny(path, " \t\n\"'\\><~|&;$*?#()`") {
		return path
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range path {
		switch r {
		case '\\', '"', '`', '$':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func writeFileIfChanged(path string, data []byte, perm os.FileMode) error {
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, perm)
}
