package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

// launchBinaryOverride is the executable named by the Native shell's own
// launch arguments (--mothx-bin). It is presentation-neutral launch state: ACP
// never sees it, no settings file stores it, and it is only resolved once at
// startup. It intentionally outranks MOTHX_BIN because an explicit shell
// argument is more specific than the inherited environment.
var launchBinaryOverride string

// runtimeBinaryPreference is the shell's persisted binary choice. Like the
// launch flag it is client launch state: ACP and settings.json never own it.
var runtimeBinaryPreference string

func getRuntimeBinaryPreference() string {
	runtimeBinaryPersistMu.RLock()
	defer runtimeBinaryPersistMu.RUnlock()
	return runtimeBinaryPreference
}

func setRuntimeBinaryPreference(path string, persist bool) {
	runtimeBinaryPersistMu.Lock()
	runtimeBinaryPreference = strings.TrimSpace(path)
	runtimeBinaryPersistMu.Unlock()
	if persist {
		if app := activeNativeApp; app != nil {
			app.saveNativePreferences()
		}
	}
}

var activeNativeApp *nativeApp

// setLaunchBinaryOverride records the shell's binary choice. It is called once
// from main before any ACP connection is attempted.
func setLaunchBinaryOverride(path string) {
	launchBinaryOverride = strings.TrimSpace(path)
}

// parseLaunchBinaryArg extracts --mothx-bin from the shell arguments. It
// accepts both "--mothx-bin PATH" and "--mothx-bin=PATH" and never consumes
// another flag as a value.
func parseLaunchBinaryArg(args []string) (string, bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--mothx-bin=") {
			value := strings.TrimSpace(strings.TrimPrefix(arg, "--mothx-bin="))
			return value, value != ""
		}
		if arg != "--mothx-bin" {
			continue
		}
		if i+1 >= len(args) {
			return "", false
		}
		value := strings.TrimSpace(args[i+1])
		if value == "" || strings.HasPrefix(value, "--") {
			return "", false
		}
		return value, true
	}
	return "", false
}

// resolveMothxBinary finds the mothx executable this app drives. An explicit
// --mothx-bin launch argument wins; then MOTHX_BIN; then PATH; then the
// repository's bin/ directory, so running the app from a checkout works
// without setup.
func resolveMothxBinary() string {
	bin, _ := resolveMothxBinarySource()
	return bin
}

// Runtime binary sources are stable identifiers rather than display text: the
// connection diagnostics log them verbatim, and that log is shown as it is in
// every locale. runtimeSourceLabel projects them for the UI.
const (
	sourceLaunchArg   = "launch-arg"
	sourcePreferences = "native-settings"
	sourceEnv         = "MOTHX_BIN"
	sourceBundled     = "bundled-resources"
	sourcePath        = "PATH"
	sourceRepo        = "repo-bin"
)

// runtimeSourceLabel is the dictionary key for one runtime binary source.
func runtimeSourceLabel(source string) string {
	switch source {
	case sourceLaunchArg:
		return "启动参数 --mothx-bin"
	case sourcePreferences:
		return "Native 设置"
	case sourceEnv:
		return "MOTHX_BIN"
	case sourceBundled:
		return "应用内置"
	case sourcePath:
		return "PATH"
	case sourceRepo:
		return "仓库 bin/"
	}
	return source
}

// resolveMothxBinarySource returns the executable and the launch-time source
// that selected it. The settings Runtime page renders this verbatim instead of
// pretending the choice is a persistent Native preference.
func resolveMothxBinarySource() (bin, source string) {
	if launchBinaryOverride != "" {
		if abs, err := filepath.Abs(launchBinaryOverride); err == nil {
			return abs, sourceLaunchArg
		}
		return launchBinaryOverride, sourceLaunchArg
	}
	if preference := getRuntimeBinaryPreference(); preference != "" {
		if abs, err := filepath.Abs(preference); err == nil {
			return abs, sourcePreferences
		}
		return preference, sourcePreferences
	}
	if p := os.Getenv("MOTHX_BIN"); p != "" {
		if abs, err := filepath.Abs(p); err == nil {
			return abs, sourceEnv
		}
		return p, sourceEnv
	}
	// Release packages bundle their matching mothx runtime beside the app, so
	// a fresh install works without a separate CLI installation. An explicit
	// launch argument, Native setting, or MOTHX_BIN above still overrides it.
	if p := bundledMothxBinary(); p != "" {
		return p, sourceBundled
	}
	if p, err := exec.LookPath("mothx"); err == nil {
		return p, sourcePath
	}
	// Development fallback only: never execute bin/mothx merely because it
	// exists beneath an arbitrary working directory. The nearest ancestor must
	// first prove that it is this repository.
	if root := mothxCheckoutRoot(); root != "" {
		if resolved := repoExecutableCandidate(filepath.Join(root, "bin", "mothx")); resolved != "" {
			return resolved, sourceRepo
		}
	}
	return "", ""
}

func bundledRuntimeCandidates(resources string) []string {
	return []string{
		// A packaged app merges the target platform's resources to the top.
		filepath.Join(resources, "bin", "mothx"),
		// go run and go test see resources as it is, with platform dirs.
		filepath.Join(resources, runtime.GOOS+"-"+runtime.GOARCH, "bin", "mothx"),
		filepath.Join(resources, runtime.GOOS, "bin", "mothx"),
	}
}

// bundledMothxBinary finds the runtime shipped in the app's resources.
func bundledMothxBinary() string {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil || dir == "" {
		return ""
	}
	for _, candidate := range bundledRuntimeCandidates(dir) {
		if resolved := repoExecutableCandidate(candidate); resolved != "" {
			return resolved
		}
	}
	return ""
}

func mothxCheckoutRoot() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil &&
			strings.Contains(string(data), "module github.com/oschina/mothx\n") {
			if info, err := os.Stat(filepath.Join(dir, "native")); err == nil && info.IsDir() {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
	}
}

// repoExecutableCandidate accepts the repo fallback with the platform
// executable suffix: a Windows checkout builds bin/mothx.exe, and Windows
// stat does not carry Unix execute bits for it.
func repoExecutableCandidate(abs string) string {
	names := []string{abs}
	if runtime.GOOS == "windows" {
		names = append(names, abs+".exe")
	}
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil || info.IsDir() {
			continue
		}
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(name), ".exe") {
			return name
		}
		if info.Mode()&0o111 != 0 {
			return name
		}
	}
	return ""
}
