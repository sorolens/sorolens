package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListContractNotesMarkdown(t *testing.T) {
	srv := newTestHandler(seedNoteStore(t), true, true)

	firstBody := "## Migration\n\nline one\nline three"
	secondBody := "Second note\nwith a line break"
	first := createNote(t, srv, contributorUser, firstBody)
	second := createNote(t, srv, contributorUser, secondBody)

	w := doRequestAsUser(srv, http.MethodGet,
		"/api/v1/contracts/"+noteContract+"/notes?format=markdown", "", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("markdown notes: want 200, got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/markdown") {
		t.Fatalf("Content-Type = %q, want text/markdown", ct)
	}
	body := w.Body.String()
	if strings.Count(body, "## Note ") != 2 {
		t.Fatalf("want one heading per note, got:\n%s", body)
	}
	if !strings.Contains(body, "# Contract notes: "+noteContract) {
		t.Errorf("missing contract heading:\n%s", body)
	}
	if !strings.Contains(body, "## Note "+second.ID) || !strings.Contains(body, "## Note "+first.ID) {
		t.Errorf("missing note headings:\n%s", body)
	}
	if strings.Index(body, "## Note "+second.ID) > strings.Index(body, "## Note "+first.ID) {
		t.Errorf("notes are not in newest-first order:\n%s", body)
	}
	if !strings.Contains(body, firstBody) || !strings.Contains(body, secondBody) {
		t.Errorf("multiline bodies were not preserved verbatim:\n%s", body)
	}

	// Accept negotiation opts in as well.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/contracts/"+noteContract+"/notes", nil)
	req.Header.Set("Accept", "text/markdown")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("Accept text/markdown: status=%d content-type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestListContractNotesMarkdownEmpty(t *testing.T) {
	srv := newTestHandler(seedNoteStore(t), true, true)

	w := doRequestAsUser(srv, http.MethodGet,
		"/api/v1/contracts/"+noteContract+"/notes?format=markdown", "", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("empty markdown notes: want 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "# Contract notes: "+noteContract) {
		t.Fatalf("empty markdown lacks contract heading:\n%s", body)
	}
	if strings.Contains(body, "## Note ") {
		t.Fatalf("empty markdown should have no note headings:\n%s", body)
	}
}

func TestListContractNotesDefaultJSONUnchanged(t *testing.T) {
	srv := newTestHandler(seedNoteStore(t), true, true)
	note := createNote(t, srv, contributorUser, "json body")

	w := doRequestAsUser(srv, http.MethodGet,
		"/api/v1/contracts/"+noteContract+"/notes", "", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("default notes: want 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("default Content-Type = %q, want application/json", ct)
	}
	var got notesEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("default response is not JSON: %v", err)
	}
	if len(got.Notes) != 1 || got.Notes[0].ID != note.ID || got.Notes[0].Body != "json body" {
		t.Fatalf("default JSON changed: %+v", got)
	}
}

func TestListContractNotesRejectsUnknownFormat(t *testing.T) {
	srv := newTestHandler(seedNoteStore(t), true, true)
	w := doRequestAsUser(srv, http.MethodGet,
		"/api/v1/contracts/"+noteContract+"/notes?format=html", "", "", "")
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown format: want 422, got %d", w.Code)
	}
}
