package cmd

import (
	"fmt"

	"github.com/sorolens/sorolens/cli/internal/format"
	"github.com/spf13/cobra"
)

// Build metadata is injected at build time via:
//
//	go build -ldflags "-X github.com/sorolens/sorolens/cli/cmd.Version=v0.1.0 \
//	  -X github.com/sorolens/sorolens/cli/cmd.GitSHA=abc1234 \
//	  -X github.com/sorolens/sorolens/cli/cmd.BuiltAt=2026-01-02T15:04:05Z"
var (
	Version = "dev"
	GitSHA  = ""
	BuiltAt = ""
)

// versionInfo mirrors the API's BuildInfo document so automation can read the
// CLI and server build metadata the same way.
type versionInfo struct {
	Version string `json:"version"`
	GitSHA  string `json:"git_sha"`
	BuiltAt string `json:"built_at"`
}

// buildInfo returns the injected metadata with "dev" for anything unset.
func buildInfo() versionInfo {
	return versionInfo{
		Version: orDev(Version),
		GitSHA:  orDev(GitSHA),
		BuiltAt: orDev(BuiltAt),
	}
}

func orDev(v string) string {
	if v == "" {
		return "dev"
	}
	return v
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the sorolens CLI version",
	RunE: func(cmd *cobra.Command, args []string) error {
		if globalConfig.JSON {
			return format.PrintJSON(buildInfo())
		}
		fmt.Println("sorolens", Version)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
