package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sorolens/sorolens/apps/api/internal/store"
)

const labelAccount = "GD2E2SJSD2C5SQGMH2YPIXI6F7NS2S6MZ2G4T3VDWXQH2FQT4M6URPLT"

func TestWorkspaceLabelResolutionIsPrivate(t *testing.T) {
	ms := seedRoleStore(t)
	srv := newTestHandler(ms, true, true)
	body, _ := json.Marshal(map[string]string{"label": "treasury", "value": labelAccount, "scope": "workspace"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/labels", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withTestIdentity(req, contributorUser)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create label: want 201, got %d: %s", w.Code, w.Body.String())
	}

	for _, tc := range []struct{ user, want string }{{contributorUser, labelAccount}, {adminUser, ""}} {
		req = httptest.NewRequest(http.MethodGet, "/api/v1/resolve?query=treasury", nil)
		req = withTestIdentity(req, tc.user)
		w = httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if tc.want == "" {
			if w.Code != http.StatusNotFound {
				t.Errorf("other workspace: want 404, got %d", w.Code)
			}
			continue
		}
		var response map[string]string
		if w.Code != http.StatusOK || json.NewDecoder(w.Body).Decode(&response) != nil || response["value"] != tc.want {
			t.Errorf("owner resolution failed: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestPublicLabelResolutionAndRawPassthrough(t *testing.T) {
	ms := seedRoleStore(t)
	ms.UpsertLabel(t.Context(), store.Label{Label: "treasury", Value: labelAccount, Public: true})
	srv := newTestHandler(ms, true, true)
	for _, path := range []string{"/api/v1/resolve?query=treasury", "/api/v1/resolve?query=" + labelAccount} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", path, w.Code)
		}
	}
}

func TestListLabelsFilterByScope(t *testing.T) {
	ms := seedRoleStore(t)
	if err := ms.UpsertLabel(t.Context(), store.Label{Label: "public-dex", Value: labelAccount, Public: true}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertLabel(t.Context(), store.Label{Label: "ws-treasury", Value: labelAccount, WorkspaceID: contributorUser}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertLabel(t.Context(), store.Label{Label: "other-ws", Value: labelAccount, WorkspaceID: adminUser}); err != nil {
		t.Fatal(err)
	}
	srv := newTestHandler(ms, true, true)

	// Omitting scope returns all visible labels (public + caller's workspace).
	req := withTestIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/labels", nil), contributorUser)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list all: want 200, got %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Labels []struct {
			Label string `json:"label"`
			Scope string `json:"scope"`
		} `json:"labels"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Labels) != 2 {
		t.Fatalf("list all: want 2 visible labels, got %+v", body.Labels)
	}

	// Filtering by scope returns only that subset.
	for _, tc := range []struct {
		scope     string
		wantLabel string
	}{
		{"public", "public-dex"},
		{"workspace", "ws-treasury"},
	} {
		req = withTestIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/labels?scope="+tc.scope, nil), contributorUser)
		w = httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("scope=%s: want 200, got %d: %s", tc.scope, w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Labels) != 1 || body.Labels[0].Label != tc.wantLabel || body.Labels[0].Scope != tc.scope {
			t.Fatalf("scope=%s: want [%s], got %+v", tc.scope, tc.wantLabel, body.Labels)
		}
	}

	// Unknown scope is rejected.
	req = withTestIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/labels?scope=raw", nil), contributorUser)
	w = httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown scope: want 422, got %d: %s", w.Code, w.Body.String())
	}
}
