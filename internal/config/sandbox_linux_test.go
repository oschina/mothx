package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/oschina/mothx/internal/platform"
)

func TestLoadedSandboxDirectoryDefaults(test *testing.T) {
	test.Setenv("MOTHX_DIR", test.TempDir())
	project := test.TempDir()
	test.Chdir(project)
	if err := os.MkdirAll(filepath.Dir(ProjectSettingsPath()), 0700); err != nil {
		test.Fatal(err)
	}
	write := func(path string, denied []string) []byte {
		test.Helper()
		data, err := json.Marshal(map[string]any{"sandbox": map[string]any{"deniedPaths": denied, "allowedWrite": []string{"cache"}, "allowNetwork": false}})
		if err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			test.Fatal(err)
		}
		return data
	}
	check := func(load func() (*Settings, error), want []string) {
		test.Helper()
		settings, err := load()
		if err != nil {
			test.Fatal(err)
		}
		options := settings.Sandbox.Options()
		if !slices.Equal(options.DeniedPaths, want) || !slices.Equal(options.AllowedWrite, []string{"cache"}) {
			test.Fatalf("unexpected sandbox paths: denied=%v write=%v", options.DeniedPaths, options.AllowedWrite)
		}
	}
	loadProject := func() (*Settings, error) { return LoadSettingsFor(project) }
	previous := []string{"/etc/shadow", "/etc/gshadow", "/etc/passwd", "/root"}
	for _, legacy := range [][]string{previous, append(slices.Clone(previous), "/home")} {
		original := write(GlobalSettingsPath(), legacy)
		for _, load := range []func() (*Settings, error){LoadGlobalSettingsOrDefault, LoadSettings, loadProject} {
			check(load, platform.DeniedPaths())
		}
		check(LoadGlobalSettingsSparse, legacy)
		if data, err := os.ReadFile(GlobalSettingsPath()); err != nil || !bytes.Equal(original, data) {
			test.Fatal("loading settings rewrote the global file")
		}
	}
	for _, custom := range [][]string{{"/etc/passwd"}, {"/etc/shadow", "/etc/gshadow", "/root", "/etc/passwd"}, append(previous, "private")} {
		write(ProjectSettingsPath(), custom)
		check(LoadSettings, custom)
		check(loadProject, custom)
	}
	write(ProjectSettingsPath(), previous)
	check(loadProject, platform.DeniedPaths())
	check(LoadProjectSettingsSparse, previous)
}
