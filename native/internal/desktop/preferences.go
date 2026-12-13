package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Native shell preferences are presentation-only state that ACP does not own:
// theme, home preset, home logo/background appearance, and the local runtime
// binary choice. They live in the app's PathUserData, never in settings.json or
// a session database, matching Desktop's desktop-store boundary.

const nativePreferencesFile = "native-preferences.json"

type nativePreferences struct {
	ThemeMode                string   `json:"themeMode,omitempty"`
	HomePreset               string   `json:"homePreset,omitempty"`
	HomeLogoVisible          *bool    `json:"homeLogoVisible,omitempty"`
	HomeLogoPath             string   `json:"homeLogoPath,omitempty"`
	HomeBackgroundPath       string   `json:"homeBackgroundPath,omitempty"`
	HomeBackgroundScope      string   `json:"homeBackgroundScope,omitempty"`
	HomeBackgroundOpacity    *float64 `json:"homeBackgroundOpacity,omitempty"`
	HomeBackgroundBrightness *float64 `json:"homeBackgroundBrightness,omitempty"`
	HomeBackgroundBlur       float64  `json:"homeBackgroundBlur,omitempty"`
	HomeBackgroundFit        string   `json:"homeBackgroundFit,omitempty"`
	HomeBackgroundPosition   string   `json:"homeBackgroundPosition,omitempty"`
	RuntimeBinary            string   `json:"runtimeBinary,omitempty"`
	Locale                   string   `json:"locale,omitempty"`
	TaskMonitorVisible       *bool    `json:"taskMonitorVisible,omitempty"`
	// LastWorkspace/RecentWorkspaces are picker conveniences only, matching
	// Desktop's desktop-store boundary: the session cwd stays Runtime-owned
	// and a remembered directory never becomes a session fallback.
	LastWorkspace    string   `json:"lastWorkspace,omitempty"`
	RecentWorkspaces []string `json:"recentWorkspaces,omitempty"`
}

type homeAppearance struct {
	preset               string
	logoVisible          bool
	logoPath             string
	logoImage            ui.ImageSource
	backgroundPath       string
	backgroundScope      string
	backgroundImage      ui.ImageSource
	backgroundOpacity    float64
	backgroundBrightness float64
	backgroundBlur       float64
	backgroundFit        string
	backgroundPosition   string
}

func defaultHomeAppearance() homeAppearance {
	return homeAppearance{
		preset:               "working",
		logoVisible:          true,
		backgroundScope:      "app",
		backgroundOpacity:    1,
		backgroundBrightness: 1,
		backgroundFit:        "cover",
		backgroundPosition:   "center",
	}
}

func nativePreferencesPath() string {
	if override := strings.TrimSpace(os.Getenv("MOTHX_NATIVE_PREFERENCES")); override != "" {
		return override
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	return filepath.Join(dir, nativePreferencesFile)
}

func loadNativePreferences(path string) (nativePreferences, bool) {
	if strings.TrimSpace(path) == "" {
		return nativePreferences{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nativePreferences{}, false
	}
	var prefs nativePreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return nativePreferences{}, false
	}
	return prefs, true
}

func (a *nativeApp) saveNativePreferences() error {
	if strings.TrimSpace(a.prefsPath) == "" {
		return nil
	}
	prefs := nativePreferences{
		ThemeMode:                a.themeMode,
		HomePreset:               a.home.preset,
		HomeLogoVisible:          &a.home.logoVisible,
		HomeLogoPath:             a.home.logoPath,
		HomeBackgroundPath:       a.home.backgroundPath,
		HomeBackgroundScope:      a.home.backgroundScope,
		HomeBackgroundOpacity:    &a.home.backgroundOpacity,
		HomeBackgroundBrightness: &a.home.backgroundBrightness,
		HomeBackgroundBlur:       a.home.backgroundBlur,
		HomeBackgroundFit:        a.home.backgroundFit,
		HomeBackgroundPosition:   a.home.backgroundPosition,
		RuntimeBinary:            getRuntimeBinaryPreference(),
		Locale:                   CurrentLocale(),
		TaskMonitorVisible:       &a.taskMonitor,
		LastWorkspace:            a.lastWorkspace,
		RecentWorkspaces:         a.recentWorkspaces,
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(a.prefsPath, append(data, '\n'), 0o644); err != nil {
		a.showErrorToast(T("保存偏好失败：") + err.Error())
		return err
	}
	return nil
}

func (a *nativeApp) applyNativePreferences(prefs nativePreferences) {
	if mode := strings.ToLower(strings.TrimSpace(prefs.ThemeMode)); mode == "dark" || mode == "light" || mode == "system" {
		a.themeMode = mode
		a.themeSet = false
	}
	if preset := strings.TrimSpace(prefs.HomePreset); preset != "" {
		a.home.preset = preset
	}
	if prefs.HomeLogoVisible != nil {
		a.home.logoVisible = *prefs.HomeLogoVisible
	}
	a.home.logoPath = strings.TrimSpace(prefs.HomeLogoPath)
	a.home.backgroundPath = strings.TrimSpace(prefs.HomeBackgroundPath)
	switch strings.ToLower(strings.TrimSpace(prefs.HomeBackgroundScope)) {
	case "app", "home":
		a.home.backgroundScope = strings.ToLower(strings.TrimSpace(prefs.HomeBackgroundScope))
	}
	if prefs.HomeBackgroundOpacity != nil {
		opacity := *prefs.HomeBackgroundOpacity
		if opacity < 0 {
			opacity = 0
		}
		if opacity > 1 {
			opacity = 1
		}
		a.home.backgroundOpacity = opacity
	}
	if prefs.HomeBackgroundBrightness != nil {
		brightness := *prefs.HomeBackgroundBrightness
		if brightness < 0 {
			brightness = 0
		}
		if brightness > 2 {
			brightness = 2
		}
		a.home.backgroundBrightness = brightness
	}
	if prefs.HomeBackgroundBlur >= 0 {
		a.home.backgroundBlur = prefs.HomeBackgroundBlur
	}
	switch strings.ToLower(strings.TrimSpace(prefs.HomeBackgroundFit)) {
	case "cover", "contain", "fill", "scaledown":
		a.home.backgroundFit = strings.ToLower(strings.TrimSpace(prefs.HomeBackgroundFit))
	}
	switch strings.ToLower(strings.TrimSpace(prefs.HomeBackgroundPosition)) {
	case "center", "top", "bottom", "left", "right", "topleft", "topright", "bottomleft", "bottomright":
		a.home.backgroundPosition = strings.ToLower(strings.TrimSpace(prefs.HomeBackgroundPosition))
	}
	if bin := strings.TrimSpace(prefs.RuntimeBinary); bin != "" {
		setRuntimeBinaryPreference(bin, false)
	}
	switch strings.ToLower(strings.TrimSpace(prefs.Locale)) {
	case "zh", "en":
		SetNativeLocale(strings.ToLower(strings.TrimSpace(prefs.Locale)))
	}
	if prefs.TaskMonitorVisible != nil {
		a.taskMonitor = *prefs.TaskMonitorVisible
	}
	a.lastWorkspace = strings.TrimSpace(prefs.LastWorkspace)
	a.recentWorkspaces = nil
	for _, entry := range prefs.RecentWorkspaces {
		if entry = strings.TrimSpace(entry); entry != "" {
			a.recentWorkspaces = append(a.recentWorkspaces, entry)
		}
	}
	if len(a.recentWorkspaces) > maxRecentWorkspaces {
		a.recentWorkspaces = a.recentWorkspaces[:maxRecentWorkspaces]
	}
	a.loadHomeImages()
}

// loadHomeImages reads the persisted logo/background once into decodable
// images. A missing or undecodable file clears only that image; the rest of the
// shell keeps working instead of failing startup on a bad path.
func (a *nativeApp) loadHomeImages() {
	logoPath, backgroundPath := a.home.logoPath, a.home.backgroundPath
	a.home.logoImage = nil
	a.home.backgroundImage = nil
	if logoPath == "" && backgroundPath == "" {
		return
	}
	go func() {
		load := func(path string) ui.ImageSource {
			data, err := readBoundedFile(path, nativeMaxImageBytes)
			if err != nil {
				return nil
			}
			image, err := decodeBoundedImage(data)
			if err != nil {
				return nil
			}
			return image
		}
		logo, background := load(logoPath), load(backgroundPath)
		a.dispatch(func() {
			// A newer choice or clear wins while files were being decoded.
			if a.home.logoPath != logoPath || a.home.backgroundPath != backgroundPath {
				return
			}
			a.home.logoImage = logo
			a.home.backgroundImage = background
		})
	}()
}

func (a *nativeApp) chooseHomeLogo() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: T("选择首页 Logo")})
		if err != nil || len(paths) == 0 {
			return
		}
		a.dispatch(func() {
			a.home.logoPath = paths[0]
			a.home.logoVisible = true
			a.loadHomeImages()
			if err := a.saveNativePreferences(); err != nil {
				return
			}
			a.showToast("首页 Logo 已更新")
		})
	}()
}

func (a *nativeApp) chooseHomeBackground() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: T("选择首页背景图")})
		if err != nil || len(paths) == 0 {
			return
		}
		a.dispatch(func() {
			a.home.backgroundPath = paths[0]
			a.loadHomeImages()
			if err := a.saveNativePreferences(); err != nil {
				return
			}
			a.showToast("首页背景已更新")
		})
	}()
}

func (a *nativeApp) clearHomeLogo() {
	a.home.logoPath = ""
	a.home.logoImage = nil
	a.saveNativePreferences()
}

func (a *nativeApp) clearHomeBackground() {
	a.home.backgroundPath = ""
	a.home.backgroundImage = nil
	a.saveNativePreferences()
}

// homeVeilAlpha scales the theme-colored scrim in front of the user image.
// Brightness 100% keeps the designed readability veil; above 100% thins the
// scrim toward the bare image, below 100% thickens it toward opaque.
func (a *nativeApp) homeVeilAlpha() float32 {
	brightness := a.home.backgroundBrightness
	if brightness < 0 {
		brightness = 0
	}
	if brightness > 2 {
		brightness = 2
	}
	alpha := float32(nativeBackgroundVeilAlpha * (2 - brightness))
	if alpha < 0 {
		return 0
	}
	if alpha > 1 {
		return 1
	}
	return alpha
}

func (a *nativeApp) homeFit() ui.Fit {
	switch strings.ToLower(a.home.backgroundFit) {
	case "contain":
		return ui.Contain
	case "fill":
		return ui.FillBox
	case "scaledown":
		return ui.ScaleDown
	default:
		return ui.Cover
	}
}

func (a *nativeApp) homeObjectPosition() (float32, float32) {
	switch strings.ToLower(a.home.backgroundPosition) {
	case "top":
		return 0.5, 0
	case "bottom":
		return 0.5, 1
	case "left":
		return 0, 0.5
	case "right":
		return 1, 0.5
	case "topleft":
		return 0, 0
	case "topright":
		return 1, 0
	case "bottomleft":
		return 0, 1
	case "bottomright":
		return 1, 1
	default:
		return 0.5, 0.5
	}
}

// runtimeBinaryPersistMu guards the shell's persisted binary choice, which is
// read by the ACP launch goroutine and written by the settings UI.
var runtimeBinaryPersistMu sync.RWMutex

// --- New-session directory history ------------------------------------------
//
// Desktop keeps the picker's last directory and a bounded recent list in its
// client-local store; they are conveniences for the native directory dialog,
// never a session cwd fallback. Native keeps the same presentation state in
// its own preferences file.

const maxRecentWorkspaces = 12

// recordWorkspace remembers an explicitly selected directory for the picker.
// It does not touch any session: session cwd changes go through setWorkDir.
func (a *nativeApp) recordWorkspace(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	a.lastWorkspace = path
	recent := make([]string, 0, maxRecentWorkspaces)
	recent = append(recent, path)
	for _, entry := range a.recentWorkspaces {
		if entry != path && len(recent) < maxRecentWorkspaces {
			recent = append(recent, entry)
		}
	}
	a.recentWorkspaces = recent
	a.saveNativePreferences()
}

// quickStartDirectoryTimestamp mirrors Desktop's platform-safe scratch name
// (no ':' so Windows paths stay valid).
func quickStartDirectoryTimestamp(now time.Time) string {
	return now.Format("20060102_150405")
}

// quickStartDirectoryPrefix marks the launch scratch directories this shell
// creates under ~/MothX.
const quickStartDirectoryPrefix = "mothx_projects_"

// createQuickStartDirectory returns the launch quick-start scratch directory
// under ~/MothX, matching Desktop's initialNewSessionDirectory. A failure
// returns "" so startup keeps the process cwd instead of blocking.
//
// The scratch is reused while it stays empty: a launch that never wrote
// anything used to leave another timestamped directory behind forever.
func createQuickStartDirectory() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	parent := filepath.Join(home, "MothX")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return ""
	}
	if reusable := reusableQuickStartDirectory(parent); reusable != "" {
		return reusable
	}
	dir, err := os.MkdirTemp(parent, quickStartDirectoryPrefix+quickStartDirectoryTimestamp(time.Now())+"_")
	if err != nil {
		return ""
	}
	return dir
}

// reusableQuickStartDirectory returns the newest empty quick-start scratch in
// parent, or "". A non-empty scratch holds the user's work (and may still be a
// session's cwd), so it is never reused or removed.
func reusableQuickStartDirectory(parent string) string {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return ""
	}
	newest := ""
	var newestMod time.Time
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), quickStartDirectoryPrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().After(newestMod) {
			newest = filepath.Join(parent, entry.Name())
			newestMod = info.ModTime()
		}
	}
	if newest == "" {
		return ""
	}
	children, err := os.ReadDir(newest)
	if err != nil || len(children) > 0 {
		return ""
	}
	return newest
}

// initQuickStartWorkspace gives the first draft of a fresh process a private
// scratch directory, like Desktop's quick-start. Every later session still
// supplies its own cwd through ACP; the scratch is only the initial default.
func (a *nativeApp) initQuickStartWorkspace() {
	dir := createQuickStartDirectory()
	if dir == "" {
		return
	}
	a.cwd = dir
	a.workspace = dir
	a.draftCwd = dir
	a.draftSource = "quick-start"
}

// --- App-wide background ----------------------------------------------------

// nativeBackgroundVeilAlpha is the theme-colored scrim over a user background
// at 100% background brightness. Acceptance renders over a busy photo-like
// image showed 0.52 left transcript text under-contrasted on bright regions;
// 0.66 keeps the image visible while body text stays readable in both themes.
// homeVeilAlpha scales this scrim as the user lowers or raises brightness.
const nativeBackgroundVeilAlpha = 0.66

// appBackgroundActive reports whether the user background paints the whole
// shell (Desktop's homeBackgroundScope=app) instead of only the Home view.
func (a *nativeApp) appBackgroundActive() bool {
	return a.home.backgroundScope != "home" && a.home.backgroundImage != nil && a.home.backgroundOpacity > 0
}

// homeBackgroundActive reports whether the user background paints only the
// Home surface (Desktop's homeBackgroundScope=home): the new-session empty
// state together with its composer, not just the prompt area.
func (a *nativeApp) homeBackgroundActive() bool {
	return a.home.backgroundScope == "home" && a.home.backgroundImage != nil && a.home.backgroundOpacity > 0
}
