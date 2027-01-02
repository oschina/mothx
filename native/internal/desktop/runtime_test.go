package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo"
)

func TestRepoExecutableCandidateAcceptsPlatformSuffix(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "mothx")
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(base+".exe", []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := repoExecutableCandidate(base); got != base+".exe" {
			t.Fatalf("Windows repo fallback = %q, want %q", got, base+".exe")
		}
	} else {
		if err := os.WriteFile(base, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := repoExecutableCandidate(base); got != base {
			t.Fatalf("repo fallback = %q, want %q", got, base)
		}
	}
	if got := repoExecutableCandidate(filepath.Join(dir, "missing")); got != "" {
		t.Fatalf("missing repo binary resolved to %q", got)
	}
}

func TestParseLaunchBinaryArg(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
		ok   bool
	}{
		{"equals", []string{"--mothx-bin=/opt/mothx"}, "/opt/mothx", true},
		{"separate", []string{"--other", "--mothx-bin", "/opt/mothx"}, "/opt/mothx", true},
		{"missing value", []string{"--mothx-bin"}, "", false},
		{"next flag", []string{"--mothx-bin", "--verbose"}, "", false},
		{"absent", []string{"--verbose"}, "", false},
		{"trimmed", []string{"--mothx-bin=  /opt/mothx  "}, "/opt/mothx", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseLaunchBinaryArg(tc.args)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("parseLaunchBinaryArg(%v) = %q,%v want %q,%v", tc.args, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func writeRuntimeFixture(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "mothx"
	mode := os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		name += ".exe"
		mode = 0o644
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("x"), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestBundledRuntimeIsDefaultAndOverridable pins the distribution contract:
// a packaged app starts its own bundled runtime by default, while an explicit
// launch argument, Native setting, or MOTHX_BIN still selects another one.
func TestBundledRuntimeIsDefaultAndOverridable(t *testing.T) {
	previousLaunch := launchBinaryOverride
	previousPreference := getRuntimeBinaryPreference()
	t.Cleanup(func() {
		launchBinaryOverride = previousLaunch
		setRuntimeBinaryPreference(previousPreference, false)
		mygo.App.SetPath(mygo.PathResources, "")
	})
	t.Setenv("MOTHX_BIN", "")

	resources := t.TempDir()
	mygo.App.SetPath(mygo.PathResources, resources)
	bundled := writeRuntimeFixture(t, filepath.Join(resources, "bin"))

	bin, source := resolveMothxBinarySource()
	if bin != bundled || source != sourceBundled {
		t.Fatalf("bundled runtime resolution = %q, %q; want %q, %q", bin, source, bundled, sourceBundled)
	}
	if runtimeSourceLabel(source) != "应用内置" {
		t.Fatalf("bundled source label = %q", runtimeSourceLabel(source))
	}

	preferred := writeRuntimeFixture(t, filepath.Join(t.TempDir(), "bin"))
	setRuntimeBinaryPreference(preferred, false)
	if bin, source = resolveMothxBinarySource(); bin != preferred || source != sourcePreferences {
		t.Fatalf("Native setting must beat the bundled runtime: %q, %q", bin, source)
	}

	env := writeRuntimeFixture(t, filepath.Join(t.TempDir(), "bin"))
	setRuntimeBinaryPreference("", false)
	t.Setenv("MOTHX_BIN", env)
	if bin, source = resolveMothxBinarySource(); bin != env || source != sourceEnv {
		t.Fatalf("MOTHX_BIN must beat the bundled runtime: %q, %q", bin, source)
	}

	launch := writeRuntimeFixture(t, filepath.Join(t.TempDir(), "bin"))
	setLaunchBinaryOverride(launch)
	wantLaunch, _ := filepath.Abs(launch)
	if bin, source = resolveMothxBinarySource(); bin != wantLaunch || source != sourceLaunchArg {
		t.Fatalf("launch argument must beat MOTHX_BIN: %q, %q", bin, source)
	}
}

// TestBundledRuntimeFindsDevPlatformDirectory covers go run and go test, where
// PathResources is the resources directory itself with platform dirs intact.
func TestBundledRuntimeFindsDevPlatformDirectory(t *testing.T) {
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathResources, "") })
	resources := t.TempDir()
	mygo.App.SetPath(mygo.PathResources, resources)
	platform := runtime.GOOS + "-" + runtime.GOARCH
	want := writeRuntimeFixture(t, filepath.Join(resources, platform, "bin"))
	if got := bundledMothxBinary(); got != want {
		t.Fatalf("platform resource runtime = %q, want %q", got, want)
	}
}

func TestNativeInstallFindsBundledRuntime(t *testing.T) {
	for _, tool := range []string{"make", "install"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	makefile, err := filepath.Abs("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	bin := filepath.Join(work, "Go bin")
	app := filepath.Join(work, "mothx-native")
	if err := os.WriteFile(app, []byte("app"), 0o755); err != nil {
		t.Fatal(err)
	}
	platform := runtime.GOOS + "-" + runtime.GOARCH
	src := filepath.Join(work, "resources", platform, "bin")
	helper := writeRuntimeFixture(t, src)
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(filepath.Join(src, "mothx-runner.exe"), []byte("runner"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Use fixture binaries and exercise the install recipe without rebuilding.
	cmd := exec.CommandContext(t.Context(), "make", "-f", makefile, "-o", "build", "install", "GOBIN="+bin, "BIN="+app)
	cmd.Dir = work
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make install: %v\n%s", err, out)
	}
	if repoExecutableCandidate(filepath.Join(bin, "mothx-native")) == "" {
		t.Fatal("missing installed mothx-native executable")
	}
	mygo.App.SetPath(mygo.PathResources, bin)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathResources, "") })
	want := filepath.Join(bin, platform, "bin", filepath.Base(helper))
	if got := bundledMothxBinary(); got != want {
		t.Fatalf("installed runtime = %q, want %q", got, want)
	}
	if runtime.GOOS == "windows" && repoExecutableCandidate(filepath.Join(filepath.Dir(want), "mothx-runner")) == "" {
		t.Fatal("missing installed mothx-runner.exe")
	}
}

func TestLaunchBinaryOverrideWinsAndStaysLocal(t *testing.T) {
	previous := launchBinaryOverride
	t.Cleanup(func() { launchBinaryOverride = previous })

	t.Setenv("MOTHX_BIN", "/env/mothx")
	setLaunchBinaryOverride("/launch/mothx")
	bin, source := resolveMothxBinarySource()
	abs, _ := filepath.Abs("/launch/mothx")
	if bin != abs || source != sourceLaunchArg {
		t.Fatalf("launch override resolution = %q, %q", bin, source)
	}
	if runtimeSourceLabel(source) != "启动参数 --mothx-bin" {
		t.Fatalf("launch override label = %q", runtimeSourceLabel(source))
	}

	setLaunchBinaryOverride("")
	bin, source = resolveMothxBinarySource()
	if bin != "/env/mothx" || source != sourceEnv {
		t.Fatalf("env fallback resolution = %q, %q", bin, source)
	}
	if runtimeSourceLabel(source) != "MOTHX_BIN" {
		t.Fatalf("env fallback label = %q", runtimeSourceLabel(source))
	}
}

func TestRuntimePaneProjectsConnectionDoctorAndLogs(t *testing.T) {
	a := testApp()
	a.dark = true
	a.setFeatures(map[string]bool{"doctor": true})
	a.settingsOpen = true
	a.settingsCategory = "system"
	a.settingsTab = "runtime"
	a.conn = connReady
	a.stderr = []string{"warning: test stderr"}
	a.runtime.Doctor = &doctorResultView{
		Version: "1.2.3",
		Checks: []doctorCheckView{
			{ID: "provider", Title: "Provider", Status: "ok", Detail: "configured"},
			{ID: "sandbox", Title: "Sandbox", Status: "warning", Detail: "not mounted", Fix: "install bwrap"},
			{ID: "sandbox.services", Title: "Runner service capabilities", Status: "skip", Detail: "stderr diagnostics: docker, podman; no service queries enabled; no service contacted"},
		},
	}
	a.runtime.DoctorStatus = "诊断完成"
	tt := newTestWindow(t, a.view, 1180, 1000)
	for _, want := range []string{"连接", "重启连接", "诊断", "运行诊断", "Provider · 正常", "configured", "Sandbox · 警告", "修复：install bwrap", "Runner service capabilities", "no service queries enabled", "ACP 日志", "warning: test stderr"} {
		if !textPresent(tt, want) {
			t.Fatalf("runtime pane missing %q: %q", want, tt.Texts())
		}
	}
	if !a.doctorCapable() {
		t.Fatal("doctor feature must be exposed when advertised")
	}
	if got := doctorStatusLabel("failed"); got != "失败" {
		t.Fatalf("failed label = %q", got)
	}
}
