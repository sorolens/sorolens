package cmd

import (
	"fmt"
	"os"
	"time"

	watchdogregister "github.com/sorolens/sorolens/cli/cmd/watchdog"
	"github.com/sorolens/sorolens/cli/internal/client"
	"github.com/sorolens/sorolens/cli/internal/format"
	"github.com/spf13/cobra"
)

// watchdogCmd is the parent command for watchdog-related subcommands.
var watchdogCmd = &cobra.Command{
	Use:   "watchdog",
	Short: "Interact with the Sorolens watchdog",
}

var watchdogStatusCmd = &cobra.Command{
	Use:   "status <contract-id>",
	Short: "Print the current on-chain health of a monitored contract",
	Args:  cobra.ExactArgs(1),
	RunE:  runWatchdogStatus,
}

func init() {
	watchdogCmd.AddCommand(watchdogStatusCmd)
	watchdogCmd.AddCommand(watchdogregister.NewRegisterCommand())
	watchdogCmd.AddCommand(watchdogregister.NewPolicyCommand())
	rootCmd.AddCommand(watchdogCmd)
}

func runWatchdogStatus(cmd *cobra.Command, args []string) error {
	contractID := args[0]
	if globalConfig.NoColor {
		_ = os.Setenv("NO_COLOR", "1")
	}

	c := newClient(globalConfig.Timeout)

	stop := startSpinner("Fetching watchdog status...")
	mc, err := c.GetMonitoredContract(cmd.Context(), contractID)
	stop()

	if err != nil {
		if se, ok := err.(*client.SorolensError); ok && se.Status == 404 {
			fmt.Fprintf(os.Stderr, "Monitored contract not found: %s\n", contractID)
			os.Exit(1)
		}
		return fmt.Errorf("get monitored contract: %w", err)
	}

	if globalConfig.JSON {
		return format.PrintJSON(mc)
	}

	fmt.Println(format.RenderKeyValue(watchdogStatusPairs(mc, time.Now())))
	return nil
}

// watchdogStatusPairs renders the human-readable watchdog status view. now is
// passed in so tests can pin the relative age of the last check.
func watchdogStatusPairs(mc client.MonitoredContract, now time.Time) [][]string {
	lastCheck := "never"
	if mc.LastCheck != nil {
		lastCheck = mc.LastCheck.Format(time.RFC3339)
	}

	return [][]string{
		{"Contract ID", mc.ContractID},
		{"Name", mc.Name},
		{"Network", mc.Network},
		{"Owner", mc.Owner},
		{"Status", mc.Status},
		{"Last Check", lastCheck},
		{"Last Check Age", formatLastCheckAge(mc.LastCheck, now)},
		{"Check Interval (s)", fmt.Sprintf("%d", mc.CheckInterval)},
		{"Registered At", mc.RegisteredAt.Format(time.RFC3339)},
		{"Updated At", mc.UpdatedAt.Format(time.RFC3339)},
	}
}

// formatLastCheckAge describes how long ago the watchdog recorded its last
// check. A missing or zero timestamp is reported as "unknown", and a future
// timestamp is clamped to "just now" so the age is never negative.
func formatLastCheckAge(lastCheck *time.Time, now time.Time) string {
	if lastCheck == nil || lastCheck.IsZero() {
		return "unknown"
	}

	elapsed := now.Sub(*lastCheck)
	if elapsed < 0 {
		elapsed = 0
	}

	switch {
	case elapsed < time.Minute:
		return "just now"
	case elapsed < time.Hour:
		return fmt.Sprintf("%dm ago", int(elapsed/time.Minute))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(elapsed/time.Hour))
	default:
		return fmt.Sprintf("%dd ago", int(elapsed/(24*time.Hour)))
	}
}
