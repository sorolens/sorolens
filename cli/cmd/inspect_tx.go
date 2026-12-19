package cmd

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/sorolens/sorolens/cli/internal/client"
	"github.com/sorolens/sorolens/cli/internal/format"
	"github.com/spf13/cobra"
)

// runInspectTx implements "inspect --tx <hash> [contract-id]".
func runInspectTx(cmd *cobra.Command, rawHash string, args []string) error {
	if globalConfig.NoColor {
		_ = os.Setenv("NO_COLOR", "1")
	}
	txHash := strings.ToLower(strings.TrimSpace(rawHash))
	if !txHashPattern.MatchString(txHash) {
		return fmt.Errorf("invalid transaction hash %q: expected 64 hexadecimal characters", rawHash)
	}

	c := newClient(globalConfig.Timeout)
	stop := startSpinner("Fetching transaction...")

	var contractID string
	if len(args) == 1 {
		contractID = args[0]
	} else {
		trace, err := c.GetInvocationTrace(cmd.Context(), txHash)
		if err != nil {
			stop()
			return txError(err, txHash, "")
		}
		if trace.Root != nil {
			contractID = trace.Root.ContractID
		}
		if contractID == "" {
			stop()
			return fmt.Errorf("transaction %s has no recorded invocation, so its contract is unknown: pass the contract ID as well", txHash)
		}
	}

	detail, err := c.GetInvocation(cmd.Context(), contractID, txHash)
	stop()
	if err != nil {
		return txError(err, txHash, contractID)
	}

	if globalConfig.JSON {
		if detail.Events == nil {
			detail.Events = []client.Event{}
		}
		return format.PrintJSON(detail)
	}

	pairs := [][]string{
		{"Tx Hash", detail.TxHash},
		{"Contract ID", detail.ContractID},
		{"Function", detail.FunctionName},
		{"Status", detail.Status},
		{"Ledger", fmt.Sprintf("%d", detail.Ledger)},
		{"Closed At", detail.LedgerClosedAt.Format(time.RFC3339)},
		{"Resource Fee", fmt.Sprintf("%d", detail.ResourceFeeCharged)},
		{"CPU Instructions", fmt.Sprintf("%d", detail.CPUInsn)},
		{"Memory Bytes", fmt.Sprintf("%d", detail.MemByte)},
		{"Ledger Read Bytes", fmt.Sprintf("%d", detail.LedgerReadByte)},
		{"Ledger Write Bytes", fmt.Sprintf("%d", detail.LedgerWriteByte)},
	}
	fmt.Println(format.RenderKeyValue(pairs))

	if len(detail.Events) == 0 {
		fmt.Println("\nNo events emitted.")
		return nil
	}
	rows := make([][]string, len(detail.Events))
	for i, e := range detail.Events {
		rows[i] = []string{e.Type, e.ContractID, fmt.Sprintf("%v", e.TopicDecoded), fmt.Sprintf("%v", e.ValueDecoded)}
	}
	fmt.Printf("\nEvents (%d)\n%s\n", len(detail.Events), format.RenderTable([]string{"Type", "Contract", "Topics", "Value"}, rows))
	return nil
}

// txError turns API failures into messages that say what was not found.
func txError(err error, txHash, contractID string) error {
	var se *client.SorolensError
	if errors.As(err, &se) {
		switch se.Status {
		case 400:
			return fmt.Errorf("invalid transaction hash %q: %s", txHash, se.Message)
		case 404:
			if contractID != "" {
				return fmt.Errorf("transaction %s not found for contract %s", txHash, contractID)
			}
			return fmt.Errorf("transaction not found: %s", txHash)
		}
	}
	return err
}

// TraceFrame represents a node in an invocation call tree.
type TraceFrame struct {
	ContractID   string        `json:"contract_id"`
	FunctionName string        `json:"function_name"`
	Children     []*TraceFrame `json:"children,omitempty"`
}

// CallSummary aggregates repeated calls to the same (ContractID, FunctionName).
type CallSummary struct {
	ContractID   string `json:"contract_id"`
	FunctionName string `json:"function_name"`
	Count        int    `json:"count"`
}

// summarizeTraceFrames walks a trace tree and counts each frame once per
// (ContractID, FunctionName) pair, returning results in deterministic order.
func summarizeTraceFrames(root *TraceFrame) []CallSummary {
	if root == nil {
		return nil
	}
	type key struct {
		contractID   string
		functionName string
	}
	counts := make(map[key]int)
	var walk func(f *TraceFrame)
	walk = func(f *TraceFrame) {
		if f == nil {
			return
		}
		counts[key{contractID: f.ContractID, functionName: f.FunctionName}]++
		for _, child := range f.Children {
			walk(child)
		}
	}
	walk(root)

	out := make([]CallSummary, 0, len(counts))
	for k, n := range counts {
		out = append(out, CallSummary{
			ContractID:   k.contractID,
			FunctionName: k.functionName,
			Count:        n,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ContractID != out[j].ContractID {
			return out[i].ContractID < out[j].ContractID
		}
		return out[i].FunctionName < out[j].FunctionName
	})
	return out
}
