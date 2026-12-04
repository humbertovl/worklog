// Tests for the HTTP handlers.
//
// net/http/httptest lets us call the app like a browser would, without
// starting a real server: build a request, record the response, check it.
package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// newTestApp returns an app with a fresh database.
func newTestApp(t *testing.T) (*app, *Store) {
	t.Helper()
	s := newTestStore(t)
	a, err := newApp(s, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	return a, s
}

// send makes a request with form fields and returns the recorded response.
// form can be nil for requests without a body.
func send(t *testing.T, a *app, method, target string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	return rec
}

func TestHomeWithoutPeopleShowsWelcome(t *testing.T) {
	a, _ := newTestApp(t)
	rec := send(t, a, "GET", "/", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Add people") {
		t.Error("expected a link to add people")
	}
}

func TestCreateEntry(t *testing.T) {
	a, s := newTestApp(t)
	p, _ := s.AddProfile("Ana")

	// Table-driven test: a list of cases, each run as a sub-test.
	// This is the most common way to write tests in Go.
	tests := []struct {
		name       string
		form       url.Values
		wantStatus int
		wantText   string
	}{
		{
			name:       "empty form",
			form:       url.Values{},
			wantStatus: http.StatusUnprocessableEntity,
			wantText:   "Choose a person.",
		},
		{
			name:       "bad hours",
			form:       url.Values{"profile_id": {"1"}, "date": {"2026-11-02"}, "hours": {"lots"}, "description": {"x"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantText:   "Hours must be a number",
		},
		{
			name:       "NaN hours",
			form:       url.Values{"profile_id": {"1"}, "date": {"2026-11-02"}, "hours": {"NaN"}, "description": {"x"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantText:   "more than 0",
		},
		{
			name:       "valid, with a decimal comma",
			form:       url.Values{"profile_id": {"1"}, "date": {"2026-11-02"}, "hours": {"1,5"}, "category": {"Support"}, "description": {"Fixed login bug"}},
			wantStatus: http.StatusOK,
			wantText:   `hx-swap-oob="true"`, // the updated table comes along
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(t, a, "POST", "/entries", tt.form)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tt.wantText) {
				t.Errorf("body doesn't contain %q:\n%s", tt.wantText, rec.Body.String())
			}
		})
	}

	entries, _ := s.Entries(0)
	if len(entries) != 1 || entries[0].Hours != 1.5 || entries[0].ProfileID != p.ID {
		t.Fatalf("want exactly the 1 valid entry saved, got %+v", entries)
	}
}

func TestEditUpdateDeleteEntry(t *testing.T) {
	a, s := newTestApp(t)
	p, _ := s.AddProfile("Ana")
	e, _ := s.AddEntry(Entry{ProfileID: p.ID, Date: date("2026-11-02"), Hours: 1, Description: "old text"})

	rec := send(t, a, "GET", "/entries/1/edit", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `value="old text"`) {
		t.Fatalf("edit row: status %d, body:\n%s", rec.Code, rec.Body.String())
	}

	// Invalid update: the row comes back with errors, retargeted to itself.
	rec = send(t, a, "PUT", "/entries/1", url.Values{"profile_id": {"1"}, "date": {"2026-11-02"}, "hours": {"0"}, "description": {"x"}})
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("HX-Retarget") != "#entry-row-1" {
		t.Errorf("invalid update: status %d, HX-Retarget %q", rec.Code, rec.Header().Get("HX-Retarget"))
	}

	rec = send(t, a, "PUT", "/entries/1", url.Values{"profile_id": {"1"}, "date": {"2026-11-03"}, "hours": {"2"}, "description": {"new text"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "new text") {
		t.Fatalf("update: status %d, body:\n%s", rec.Code, rec.Body.String())
	}
	got, _ := s.GetEntry(e.ID)
	if got.Description != "new text" || got.Hours != 2 {
		t.Errorf("after update got %+v", got)
	}

	rec = send(t, a, "DELETE", "/entries/1", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No entries yet.") {
		t.Errorf("delete: status %d", rec.Code)
	}

	if rec := send(t, a, "GET", "/entries/99/edit", nil); rec.Code != http.StatusNotFound {
		t.Errorf("edit missing entry: status %d, want 404", rec.Code)
	}
}

func TestProfilesHandlers(t *testing.T) {
	a, s := newTestApp(t)

	if rec := send(t, a, "POST", "/profiles", url.Values{"name": {"  Ana  "}}); rec.Code != http.StatusOK {
		t.Fatalf("add: status %d", rec.Code)
	}
	rec := send(t, a, "POST", "/profiles", url.Values{"name": {"Ana"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "already someone called") {
		t.Errorf("duplicate: status %d", rec.Code)
	}

	p := mustProfile(t, s, "Ana")
	s.AddEntry(Entry{ProfileID: p.ID, Date: date("2026-11-02"), Hours: 1, Description: "x"})

	rec = send(t, a, "DELETE", "/profiles/1", nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "still has entries") {
		t.Errorf("delete with entries: status %d", rec.Code)
	}

	if rec := send(t, a, "PUT", "/profiles/1", url.Values{"name": {"Ana María"}}); rec.Code != http.StatusOK {
		t.Errorf("rename: status %d", rec.Code)
	}
	mustProfile(t, s, "Ana María")
}

// mustProfile finds a profile by name or fails the test.
func mustProfile(t *testing.T, s *Store, name string) Profile {
	t.Helper()
	profiles, err := s.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no profile named %q in %+v", name, profiles)
	return Profile{} // never reached, but Go needs a return here
}
