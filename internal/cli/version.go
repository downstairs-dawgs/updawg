package cli

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Release builds set version at link time. Go also records module versions
// when installed with go install ...@vX.Y.Z.
var version string

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func versionCommand() *cobra.Command {
	return command("version", "Print the updawg version", func(c *cobra.Command, _ []string) error {
		_, err := fmt.Fprintln(c.OutOrStdout(), "updawg", c.Root().Version)
		return err
	})
}
