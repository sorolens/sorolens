package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// maxStorageDiffRows caps the number of rows a single diff response returns
// across all groups (issue #783). Larger diffs are cut and flagged with
// truncated=true so the dashboard can show an explicit notice.
const maxStorageDiffRows = 5000

// storageDiffEntry is one storage entry in the created, removed or expired
// group of a storage diff.
type storageDiffEntry struct {
	Key             string `json:"key"`
	KeyXDR          string `json:"key_xdr"`
	Durability      string `json:"durability"`
	Value           string `json:"value"`
	ValueDecoded    any    `json:"value_decoded"`
	LiveUntilLedger int64  `json:"live_until_ledger"`
}

// storageDiffChange is one storage entry whose value or TTL differs between
// the two ledgers.
type storageDiffChange struct {
	Key             string `json:"key"`
	KeyXDR          string `json:"key_xdr"`
	Durability      string `json:"durability"`
	OldValue        string `json:"old_value"`
	OldValueDecoded any    `json:"old_value_decoded"`
	NewValue        string `json:"new_value"`
	NewValueDecoded any    `json:"new_value_decoded"`
	OldLiveUntil    int64  `json:"old_live_until"`
	NewLiveUntil    int64  `json:"new_live_until"`
}

// storageDiffResponse is the body of GET /api/v1/contracts/{id}/storage/diff.
type storageDiffResponse struct {
	ContractID string              `json:"contract_id"`
	FromLedger uint32              `json:"from_ledger"`
	ToLedger   uint32              `json:"to_ledger"`
	Truncated  bool                `json:"truncated"`
	Created    []storageDiffEntry  `json:"created"`
	Changed    []storageDiffChange `json:"changed"`
	Removed    []storageDiffEntry  `json:"removed"`
	Expired    []storageDiffEntry  `json:"expired"`
}

// storageDiffFilter narrows a diff to keys with a prefix and one durability.
type storageDiffFilter struct {
	Prefix     string
	Durability string
}

func (f storageDiffFilter) match(se store.StorageEntry) bool {
	if f.Durability != "" && se.Durability != f.Durability {
		return false
	}
	if f.Prefix != "" && !strings.HasPrefix(storageKeyLabel(se), f.Prefix) && !strings.HasPrefix(se.KeyXDR, f.Prefix) {
		return false
	}
	return true
}

// storageKeyLabel renders the decoded key as a readable string, falling back
// to the raw XDR when the key could not be decoded.
func storageKeyLabel(se store.StorageEntry) string {
	switch k := se.KeyDecoded.(type) {
	case nil:
		return se.KeyXDR
	case string:
		return k
	default:
		b, err := json.Marshal(k)
		if err != nil {
			return se.KeyXDR
		}
		return string(b)
	}
}

func storageDiffEntryFrom(se store.StorageEntry) storageDiffEntry {
	return storageDiffEntry{
		Key:             storageKeyLabel(se),
		KeyXDR:          se.KeyXDR,
		Durability:      se.Durability,
		Value:           se.ValueXDR,
		ValueDecoded:    se.ValueDecoded,
		LiveUntilLedger: se.LiveUntilLedger,
	}
}

// diffStorage compares the storage live at fromLedger (before) with the
// storage live at toLedger (after). A key only in after was created; a key in
// both whose value or TTL differs was changed; a key only in before was
// expired when its TTL ran out before toLedger and removed otherwise.
func diffStorage(contractID string, fromLedger, toLedger uint32, before, after []store.StorageEntry, f storageDiffFilter) storageDiffResponse {
	resp := storageDiffResponse{
		ContractID: contractID,
		FromLedger: fromLedger,
		ToLedger:   toLedger,
		Created:    []storageDiffEntry{},
		Changed:    []storageDiffChange{},
		Removed:    []storageDiffEntry{},
		Expired:    []storageDiffEntry{},
	}

	beforeByKey := make(map[string]store.StorageEntry, len(before))
	for _, se := range before {
		if f.match(se) {
			beforeByKey[se.KeyXDR] = se
		}
	}
	afterByKey := make(map[string]store.StorageEntry, len(after))
	for _, se := range after {
		if f.match(se) {
			afterByKey[se.KeyXDR] = se
		}
	}

	rows := 0
	add := func() bool {
		if rows >= maxStorageDiffRows {
			resp.Truncated = true
			return false
		}
		rows++
		return true
	}

	for _, key := range sortedKeys(afterByKey) {
		now := afterByKey[key]
		old, existed := beforeByKey[key]
		switch {
		case !existed:
			if add() {
				resp.Created = append(resp.Created, storageDiffEntryFrom(now))
			}
		case old.ValueXDR != now.ValueXDR || old.LiveUntilLedger != now.LiveUntilLedger ||
			(old.ValueXDR == "" && !reflect.DeepEqual(old.ValueDecoded, now.ValueDecoded)):
			if add() {
				resp.Changed = append(resp.Changed, storageDiffChange{
					Key:             storageKeyLabel(now),
					KeyXDR:          now.KeyXDR,
					Durability:      now.Durability,
					OldValue:        old.ValueXDR,
					OldValueDecoded: old.ValueDecoded,
					NewValue:        now.ValueXDR,
					NewValueDecoded: now.ValueDecoded,
					OldLiveUntil:    old.LiveUntilLedger,
					NewLiveUntil:    now.LiveUntilLedger,
				})
			}
		}
	}

	for _, key := range sortedKeys(beforeByKey) {
		if _, still := afterByKey[key]; still {
			continue
		}
		old := beforeByKey[key]
		if !add() {
			continue
		}
		if old.LiveUntilLedger > 0 && old.LiveUntilLedger < int64(toLedger) {
			resp.Expired = append(resp.Expired, storageDiffEntryFrom(old))
		} else {
			resp.Removed = append(resp.Removed, storageDiffEntryFrom(old))
		}
	}
	return resp
}

func sortedKeys(m map[string]store.StorageEntry) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func parseDiffLedger(r *http.Request, name string) (uint32, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return 0, fmt.Errorf("%s query parameter is required", name)
	}
	v, err := strconv.ParseUint(raw, 10, 32)
	if err != nil || v == 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return uint32(v), nil
}

// ContractStorageDiff handles GET /api/v1/contracts/{id}/storage/diff
// (issue #783). It diffs the storage snapshots at ?from= and ?to= and groups
// every entry as created, changed, removed or expired.
func (h *Handler) ContractStorageDiff(w http.ResponseWriter, r *http.Request) {
	contractID := chi.URLParam(r, "id")

	fromLedger, err := parseDiffLedger(r, "from")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	toLedger, err := parseDiffLedger(r, "to")
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, err.Error())
		return
	}
	if fromLedger > toLedger {
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "from must be less than or equal to to")
		return
	}
	durability := strings.TrimSpace(r.URL.Query().Get("durability"))
	switch durability {
	case "", "temporary", "persistent", "instance":
	default:
		writeError(w, r, http.StatusUnprocessableEntity, CodeInvalidInput, "durability must be temporary, persistent or instance")
		return
	}
	filter := storageDiffFilter{Prefix: r.URL.Query().Get("prefix"), Durability: durability}

	if _, err := h.Store.GetContract(r.Context(), contractID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, CodeNotFound, "contract not found")
			return
		}
		h.Logger.Error("storage diff get contract", "err", err, "contract_id", contractID)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to fetch contract")
		return
	}

	before, err := h.Store.GetStorageSnapshot(r.Context(), contractID, fromLedger)
	if err != nil {
		h.Logger.Error("storage diff snapshot", "err", err, "contract_id", contractID, "ledger", fromLedger)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to build storage diff")
		return
	}
	after, err := h.Store.GetStorageSnapshot(r.Context(), contractID, toLedger)
	if err != nil {
		h.Logger.Error("storage diff snapshot", "err", err, "contract_id", contractID, "ledger", toLedger)
		writeError(w, r, http.StatusInternalServerError, CodeInternal, "failed to build storage diff")
		return
	}

	writeJSON(w, http.StatusOK, diffStorage(contractID, fromLedger, toLedger, before, after, filter))
}
