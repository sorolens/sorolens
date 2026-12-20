package callgraph

import (
	"encoding/base64"
)

// Summary is the transaction-level view of a diagnostic event stream: the
// function the transaction invoked at the top level and the host's resource
// counters for the whole invocation (issue #504). It fills the
// function_name, cpu_insn, mem_byte, ledger_read_byte and ledger_write_byte
// columns of the invocations table.
//
// Every counter is a pointer so "the node did not report it" (nil) stays
// distinct from a genuine zero.
// MetricSource identifies how a resource counter was reconstructed.
type MetricSource string

const (
	// MetricSourceAggregate is a direct aggregate counter event.
	MetricSourceAggregate MetricSource = "aggregate"
	// MetricSourceSummed is built by summing split key/data/code counters.
	MetricSourceSummed MetricSource = "summed"
	// MetricSourceLegacy is a counter read from the legacy map payload.
	MetricSourceLegacy MetricSource = "legacy"
	// MetricSourceMissing means the stream did not report the counter.
	MetricSourceMissing MetricSource = "missing"
)

type Summary struct {
	// ContractID is the strkey of the root invocation's contract, when the
	// fn_call event carried it.
	ContractID string
	// FunctionName is the root invocation's function symbol.
	FunctionName string

	CPUInsn         *int64
	MemByte         *int64
	LedgerReadByte  *int64
	LedgerWriteByte *int64

	// Sources record how each counter above was selected.
	CPUInsnSource         MetricSource
	MemByteSource         MetricSource
	LedgerReadByteSource  MetricSource
	LedgerWriteByteSource MetricSource
}

// Sources returns each counter's source keyed by its metric name, for local
// diagnostics and trace investigations.
func (s Summary) Sources() map[string]MetricSource {
	return map[string]MetricSource{
		"cpu_insn":          s.CPUInsnSource,
		"mem_byte":          s.MemByteSource,
		"ledger_read_byte":  s.LedgerReadByteSource,
		"ledger_write_byte": s.LedgerWriteByteSource,
	}
}

// HasMetrics reports whether any resource counter was found.
func (s Summary) HasMetrics() bool {
	return s.CPUInsn != nil || s.MemByte != nil || s.LedgerReadByte != nil || s.LedgerWriteByte != nil
}

// Empty reports whether the stream yielded nothing usable at all.
func (s Summary) Empty() bool {
	return s.FunctionName == "" && !s.HasMetrics()
}

// Summarize extracts the root function name and the transaction's resource
// counters from the base64 diagnostic events returned by getTransaction.
//
// The host emits one core_metrics event per counter once the invocation
// finishes, e.g. topics ["core_metrics", "cpu_insn"] with a u64 payload. Older
// hosts packed the counter into a single-entry map payload instead; both shapes
// are accepted. When a counter is reported more than once the last value wins,
// matching the host's "final total" semantics.
//
// Ledger bytes prefer the aggregate ledger_read_byte / ledger_write_byte
// counters. Hosts that only report the split key/data/code byte counters get
// those summed instead.
//
// Like Parse, Summarize never fails: an empty or undecodable stream yields an
// empty Summary and the caller keeps indexing without these fields.
func Summarize(diagnosticEventsXDR []string) Summary {
	var (
		s              Summary
		rootSeen       bool
		counters       = make(map[string]int64)
		counterSources = make(map[string]MetricSource)
	)
	s.CPUInsnSource = MetricSourceMissing
	s.MemByteSource = MetricSourceMissing
	s.LedgerReadByteSource = MetricSourceMissing
	s.LedgerWriteByteSource = MetricSourceMissing
	for _, raw := range diagnosticEventsXDR {
		ev, ok := decodeDiagnosticEvent(raw)
		if !ok || ev.typ != contractEventDiagnostic {
			continue
		}
		switch ev.topicName() {
		case topicFnCall:
			if rootSeen {
				continue
			}
			rootSeen = true
			s.ContractID, s.FunctionName = ev.callTarget()
		case topicCoreMetrics:
			if name := firstSymbol(ev.topics[1:]); name != "" && ev.data.hasNum {
				counters[name] = ev.data.num
				counterSources[name] = MetricSourceAggregate
			}
			for k, v := range ev.data.entries {
				if v.hasNum {
					counters[k] = v.num
					counterSources[k] = MetricSourceLegacy
				}
			}
		}
	}

	s.CPUInsn, s.CPUInsnSource = counterWithSource(counters, counterSources, "cpu_insn")
	s.MemByte, s.MemByteSource = counterWithSource(counters, counterSources, "mem_byte")
	s.LedgerReadByte, s.LedgerReadByteSource = counterWithSource(counters, counterSources, "ledger_read_byte")
	if s.LedgerReadByte == nil {
		s.LedgerReadByte = sumCounters(counters, "read_key_byte", "read_data_byte", "read_code_byte")
		if s.LedgerReadByte != nil {
			s.LedgerReadByteSource = MetricSourceSummed
		}
	}
	s.LedgerWriteByte, s.LedgerWriteByteSource = counterWithSource(counters, counterSources, "ledger_write_byte")
	if s.LedgerWriteByte == nil {
		s.LedgerWriteByte = sumCounters(counters, "write_key_byte", "write_data_byte", "write_code_byte")
		if s.LedgerWriteByte != nil {
			s.LedgerWriteByteSource = MetricSourceSummed
		}
	}
	return s
}

// FunctionNameFromTopics returns the function symbol of an fn_call event given
// its base64 SCVal topics, as they appear on a getEvents result. It is the
// fallback for nodes that do not return diagnosticEventsXdr on getTransaction
// but do surface fn_call events alongside contract events (ROADMAP v0.2).
//
// contractID, when non-empty, restricts the match to calls into that contract
// so a nested call into another contract is not mistaken for the root.
func FunctionNameFromTopics(topics []string, contractID string) (string, bool) {
	if len(topics) < 2 {
		return "", false
	}
	vals := make([]scval, 0, len(topics))
	for _, t := range topics {
		raw, err := base64.StdEncoding.DecodeString(t)
		if err != nil {
			return "", false
		}
		v, ok := decodeScVal(&cursor{buf: raw})
		if !ok {
			return "", false
		}
		vals = append(vals, v)
	}
	ev := diagnosticEvent{typ: contractEventDiagnostic, topics: vals}
	if ev.topicName() != topicFnCall {
		return "", false
	}
	contract, fn := ev.callTarget()
	if fn == "" {
		return "", false
	}
	if contractID != "" && contract != "" && contract != contractID {
		return "", false
	}
	return fn, true
}

func counterWithSource(m map[string]int64, sources map[string]MetricSource, name string) (*int64, MetricSource) {
	v, ok := m[name]
	if !ok {
		return nil, MetricSourceMissing
	}
	src := sources[name]
	if src == "" {
		src = MetricSourceAggregate
	}
	return &v, src
}

func sumCounters(m map[string]int64, names ...string) *int64 {
	var (
		total int64
		found bool
	)
	for _, n := range names {
		if v, ok := m[n]; ok {
			total += v
			found = true
		}
	}
	if !found {
		return nil
	}
	return &total
}
