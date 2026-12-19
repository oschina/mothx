package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/startvibecoding/mothx-runner/runner"
)

func main() {
	home := os.Getenv("HOME")
	configPath := filepath.Join(home, "target.json")
	if len(os.Args) == 3 && os.Args[1] == "identity" {
		profile, err := runner.LoadExecReadiness(configPath, os.Args[2])
		if err != nil {
			os.Exit(2)
		}
		fmt.Print(profile.HostIdentity)
		return
	}
	var options runner.ExecServerOptions
	var state string
	var bound bool
	flag.StringVar(&options.Workspace, "workspace", "", "")
	flag.StringVar(&options.RunID, "run-id", "", "")
	flag.StringVar(&state, "state-dir", "", "")
	flag.BoolVar(&bound, "bound", false, "")
	if len(os.Args) < 2 || os.Args[1] != "exec-server" || flag.CommandLine.Parse(os.Args[2:]) != nil || !bound {
		os.Exit(2)
	}
	mode, err := os.ReadFile(filepath.Join(home, "probe-mode"))
	if err != nil {
		os.Exit(2)
	}
	options.Mode = runner.ModeStandard
	options.Readiness, err = runner.LoadExecReadiness(configPath, options.Workspace)
	if err != nil {
		os.Exit(2)
	}
	check := options.Readiness.Docker
	options.Readiness.Docker = func(ctx context.Context) (runner.ReadinessStatus, error) {
		status, err := check(ctx)
		if string(mode) == "disconnect" {
			os.Exit(4)
		}
		return status, err
	}
	switch string(mode) {
	case "changed":
		options.Readiness.HostIdentity = strings.Repeat("b", 64)
	case "expanded":
		options.Readiness.Podman = options.Readiness.Docker
	case "disabled":
		options.Readiness = nil
	}
	if runner.ServeBoundExec(context.Background(), state, options, os.Stdin, os.Stdout) != nil {
		os.Exit(1)
	}
}
