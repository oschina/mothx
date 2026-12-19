package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
	"github.com/startvibecoding/mothx-runner/runner"
)

type execServerExit int

func (status execServerExit) Error() string {
	return fmt.Sprintf("exec-server exited with status %d", status)
}

func newExecServerCommand() *cobra.Command {
	return &cobra.Command{
		Use:                "exec-server",
		Short:              "Serve the Runner protocol on a private connection (Linux)",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.Root().SilenceErrors = true
			if runtime.GOOS != "linux" {
				fmt.Fprintln(cmd.ErrOrStderr(), "exec-server unavailable: hosting requires Linux")
				return execServerExit(125)
			}
			code := runner.RunExecServerCLI(cmd.Context(), args, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
			if code != 0 {
				return execServerExit(code)
			}
			return nil
		},
	}
}
