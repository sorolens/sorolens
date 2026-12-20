package cmd

import (
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/charmbracelet/lipgloss"
	"github.com/sorolens/sorolens/cli/internal/client"
	"github.com/sorolens/sorolens/cli/internal/format"
	"github.com/spf13/cobra"
)

var ttlCmd = &cobra.Command{
	Use:   "ttl <contract-id>",
	Short: "Show storage entry TTL health for a tracked contract",
	Args:  cobra.ExactArgs(1),
	RunE:  runTTL,
}

func init() {
	rootCmd.AddCommand(ttlCmd)
}

func runTTL(cmd *cobra.Command, args []string) error {
	contractID := args[0]
	if globalConfig.NoColor {
		_ = os.Setenv("NO_COLOR", "1")
	}

	c := newClient(globalConfig.Timeout)
	entries, err := c.GetStorage(cmd.Context(), contractID)
	if err != nil {
		return fmt.Errorf("get storage: %w", err)
	}

	if globalConfig.JSON {
		return format.PrintJSON(entries)
	}

	// Sort by live_until_ledger ascending (most urgent first).
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].LiveUntilLedger < entries[j].LiveUntilLedger
	})

	if len(entries) == 0 {
		fmt.Println("No storage entries found for", contractID)
		return nil
	}

	stats, statsErr := c.GetContractStats(cmd.Context(), contractID, "24h")
	hasReference := statsErr == nil && stats.LastSyncedLedger > 0

	headers := []string{"Key Hash", "Durability", "Live Until Ledger", "Ledgers Until Expiry"}
	rows := buildTTLRows(entries, stats.LastSyncedLedger, hasReference)
	fmt.Println(format.RenderTable(headers, rows))
	return nil
}

func buildTTLRows(entries []client.StorageEntry, lastSyncedLedger uint32, hasReference bool) [][]string {
	rows := make([][]string, len(entries))
	for i, e := range entries {
		keyHash := shortHash(e.KeyXDR)
		liveUntil := strconv.FormatInt(e.LiveUntilLedger, 10)

		var remainingText string
		var urgency lipgloss.Style
		if !hasReference {
			remainingText = "unknown"
			urgency = lipgloss.NewStyle()
		} else {
			remaining := e.LiveUntilLedger - int64(lastSyncedLedger)
			urgency = format.ColorByUrgency(int(remaining))
			if remaining <= 0 {
				remainingText = fmt.Sprintf("%d (expired)", remaining)
			} else {
				remainingText = strconv.FormatInt(remaining, 10)
			}
		}

		rows[i] = []string{
			urgency.Render(keyHash),
			urgency.Render(e.Durability),
			urgency.Render(liveUntil),
			urgency.Render(remainingText),
		}
	}
	return rows
}
