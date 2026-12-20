package cmd

import (
	"fmt"

	"github.com/sorolens/sorolens/cli/internal/format"
	"github.com/spf13/cobra"
)

var (
	Version = "dev"
	GitSHA  = ""
	BuiltAt = ""
)

type versionInfo struct {
	Version string `json:"version"`
	GitSHA  string `json:"git_sha"`
	BuiltAt string `json:"built_at"`
}

func buildInfo() versionInfo {
	return versionInfo{
		Version: firstNonEmpty(Version, "dev"),
		GitSHA:  firstNonEmpty(GitSHA, "dev"),
		BuiltAt: firstNonEmpty(BuiltAt, "dev"),
	}
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the sorolens CLI version",
	RunE: func(cmd *cobra.Command, args []string) error {
		info := buildInfo()
		if globalConfig.JSON {
			return format.PrintJSON(info)
		}
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "sorolens", info.Version)
		return err
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
