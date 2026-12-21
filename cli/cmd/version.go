package cmd

import (
	"fmt"
	"io"
	"runtime"
	"runtime/debug"

	"github.com/sorolens/sorolens/cli/internal/format"
	"github.com/spf13/cobra"
)

// Version, Commit and BuildDate are injected at build time via:
//
//	go build -ldflags "-X github.com/sorolens/sorolens/cli/cmd.Version=v0.1.0 \
//	  -X github.com/sorolens/sorolens/cli/cmd.Commit=abc1234 \
//	  -X github.com/sorolens/sorolens/cli/cmd.BuildDate=2026-12-21T00:00:00Z"
//
// Commit and BuildDate fall back to the VCS stamp Go embeds in the binary
// when they are not injected, and stay empty when neither is available.
var (
	Version   = "dev"
	Commit    = ""
	BuildDate = ""
)

// readBuildInfo is swapped out in tests so the VCS fallback is deterministic.
var readBuildInfo = debug.ReadBuildInfo

// buildInfo is the machine-readable output of `sorolens version --json`.
// Every key is always present; a value the build did not record is "".
type buildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	Dirty     bool   `json:"dirty"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// currentBuildInfo collects the metadata available in this binary.
func currentBuildInfo() buildInfo {
	info := buildInfo{
		Version:   Version,
		Commit:    Commit,
		BuildDate: BuildDate,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
	if bi, ok := readBuildInfo(); ok && bi != nil {
		if bi.GoVersion != "" {
			info.GoVersion = bi.GoVersion
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if info.Commit == "" {
					info.Commit = s.Value
				}
			case "vcs.time":
				if info.BuildDate == "" {
					info.BuildDate = s.Value
				}
			case "vcs.modified":
				info.Dirty = s.Value == "true"
			}
		}
	}
	return info
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the sorolens CLI version",
	Long: `Print the sorolens CLI version.

With --json (or --output json|yaml|jsonl) it prints the version, commit, build
date, Go version, OS and architecture as structured data with no styling. Keys
are always present; a value the build did not record is an empty string.`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runVersion(cmd.OutOrStdout())
	},
}

func runVersion(w io.Writer) error {
	if globalConfig.JSON {
		return format.PrintJSON(currentBuildInfo())
	}
	_, err := fmt.Fprintln(w, "sorolens", Version)
	return err
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
