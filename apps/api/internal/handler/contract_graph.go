package handler

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

type GraphNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type GraphEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Count  int    `json:"count"`
}

var contractIDRegex = regexp.MustCompile(`^C[A-Z2-7]{55}$`)

func isValidContractID(id string) bool {
	return contractIDRegex.MatchString(id)
}

func (h *Handler) ContractGraph(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")
	if contractID == "" {
		writeError(w, r, http.StatusBadRequest, CodeInvalidInput, "missing contract id")
		return
	}

	if !isValidContractID(contractID) {
		writeError(w, r, http.StatusBadRequest, CodeInvalidInput, "invalid contract id")
		return
	}

	direction := "both"
	if r.URL.Query().Has("direction") {
		direction = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("direction")))
		switch direction {
		case "incoming", "outgoing", "both":
		default:
			writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "direction must be one of: incoming, outgoing, both")
			return
		}
	}

	// Ensure the contract exists
	_, err := h.Store.GetContract(r.Context(), contractID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
		return
	}

	edgesMap := make(map[string]int)

	// Paginate through invocations up to a reasonable limit (e.g. 1000)
	cursor := ""
	fetched := 0
	limit := 100
	maxFetch := 1000

	for {
		if fetched >= maxFetch {
			break
		}

		invocations, nextCursor, err := h.Store.ListInvocations(r.Context(), contractID, cursor, limit, store.InvocationFilters{})
		if err != nil {
			writeError(w, r, http.StatusInternalServerError, CodeInternal, err.Error())
			return
		}

		if len(invocations) == 0 {
			break
		}

		for _, inv := range invocations {
			// Add nil/type checks for ArgsDecoded
			if inv.ArgsDecoded == nil {
				continue
			}

			// In a real scenario, this involves analyzing the deep execution trace.
			// Limitation: As we only have decoded arguments, we use a heuristic approach
			// to detect cross-contract calls. This might miss dynamic invocations or
			// misidentify IDs passed as data.
			for _, arg := range inv.ArgsDecoded {
				if strArg, ok := arg.(string); ok && isValidContractID(strArg) && strArg != contractID {
					edgesMap[contractID+"|"+strArg]++
				}
			}

			// Limitation: Detecting inbound calls via callback/receive function names is a heuristic.
			// A true inbound edge detection requires caller context from the invocation trace.
			funcName := strings.ToLower(inv.FunctionName)
			if strings.Contains(funcName, "callback") || strings.Contains(funcName, "receive") {
				for _, arg := range inv.ArgsDecoded {
					if strArg, ok := arg.(string); ok && isValidContractID(strArg) && strArg != contractID {
						edgesMap[strArg+"|"+contractID]++
					}
				}
			}
		}

		fetched += len(invocations)
		if nextCursor == "" {
			break
		}
		cursor = nextCursor
	}

	// Filter edges by direction before trimming nodes, while retaining the requested root.
	nodesMap := map[string]bool{contractID: true}
	edges := make([]GraphEdge, 0)
	for k, count := range edgesMap {
		parts := strings.Split(k, "|")
		src, dst := parts[0], parts[1]
		switch direction {
		case "incoming":
			if dst != contractID {
				continue
			}
		case "outgoing":
			if src != contractID {
				continue
			}
		}
		edges = append(edges, GraphEdge{Source: src, Target: dst, Count: count})
		nodesMap[src] = true
		nodesMap[dst] = true
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Source == edges[j].Source {
			return edges[i].Target < edges[j].Target
		}
		return edges[i].Source < edges[j].Source
	})

	nodes := make([]GraphNode, 0, len(nodesMap))
	for id := range nodesMap {
		nodes = append(nodes, GraphNode{ID: id, Label: id[:6] + "..." + id[len(id)-4:]})
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID < nodes[j].ID
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"nodes": nodes,
		"edges": edges,
		"metadata": map[string]interface{}{
			"direction":      direction,
			"heuristic_used": true,
			"warning":        "Edges are inferred from argument inspection due to lack of deep trace context.",
		},
	})
}
