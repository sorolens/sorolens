package cmd

import (
	"reflect"
	"testing"
)

func TestSummarizeTraceFrames(t *testing.T) {
	const contractA = "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAD2KM"
	const contractB = "CBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"

	root := &TraceFrame{
		ContractID:   contractA,
		FunctionName: "swap",
		Children: []*TraceFrame{
			{
				ContractID:   contractB,
				FunctionName: "transfer",
				Children: []*TraceFrame{
					{ContractID: contractB, FunctionName: "transfer"},
				},
			},
			{ContractID: contractA, FunctionName: "transfer"},
			{ContractID: contractB, FunctionName: "transfer"},
		},
	}

	got := summarizeTraceFrames(root)
	want := []CallSummary{
		{ContractID: contractA, FunctionName: "swap", Count: 1},
		{ContractID: contractA, FunctionName: "transfer", Count: 1},
		{ContractID: contractB, FunctionName: "transfer", Count: 3},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("summarizeTraceFrames() = %+v, want %+v", got, want)
	}
}
