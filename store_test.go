// Tests for the Store. Run them with:  go test ./...
//
// Go has testing built in, so there's nothing to install (Python needs
// pytest or unittest). Rules:
//   - test files end in _test.go (they're not part of the normal build)
//   - test functions are named TestXxx and take (t *testing.T)
//   - t.Errorf reports a failure and keeps going; t.Fatalf stops the test
package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// newTestStore opens a fresh database in a temporary folder that Go
// deletes automatically when the test finishes.
func newTestStore(t *testing.T) *Store {
	t.Helper() // if something fails, report the caller's line, not this one
	s, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func date(s string) time.Time {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err) // panic = crash; fine in tests for "this can't happen"
	}
	return d
}

func TestAddAndListEntries(t *testing.T) {
	s := newTestStore(t)

	ana, err := s.AddProfile("Ana")
	if err != nil {
		t.Fatal(err)
	}
	luis, err := s.AddProfile("Luis")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range []Entry{
		{ProfileID: ana.ID, Date: date("2026-10-01"), Hours: 2, Category: "Meeting", Description: "first"},
		{ProfileID: ana.ID, Date: date("2026-11-15"), Hours: 3.5, Category: "Dev", Description: "newest"},
		{ProfileID: luis.ID, Date: date("2026-10-01"), Hours: 1, Category: "Support", Description: "same day as first"},
	} {
		if _, err := s.AddEntry(e); err != nil {
			t.Fatal(err)
		}
	}

	all, err := s.Entries(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("got %d entries, want 3", len(all))
	}
	// Newest first, and same-day entries in the order they were added.
	wantOrder := []string{"newest", "first", "same day as first"}
	for i, want := range wantOrder {
		if all[i].Description != want {
			t.Errorf("entry %d: got %q, want %q", i, all[i].Description, want)
		}
	}
	if got := TotalHours(all); got != 6.5 {
		t.Errorf("TotalHours = %v, want 6.5", got)
	}

	// Filtering by profile.
	anas, err := s.Entries(ana.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(anas) != 2 {
		t.Errorf("Ana has %d entries, want 2", len(anas))
	}
}

func TestEntryNeedsExistingProfile(t *testing.T) {
	s := newTestStore(t)

	// Profile 99 doesn't exist, so the foreign key must reject this.
	_, err := s.AddEntry(Entry{ProfileID: 99, Date: date("2026-11-01"), Hours: 1})
	if err == nil {
		t.Fatal("expected an error for a missing profile, got nil")
	}
}

func TestDuplicateProfileName(t *testing.T) {
	s := newTestStore(t)

	if _, err := s.AddProfile("Ana"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProfile("Ana"); err == nil {
		t.Fatal("expected an error for a duplicate name, got nil")
	}
}

func TestDataSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")

	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.AddProfile("Ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEntry(Entry{ProfileID: p.ID, Date: date("2026-11-01"), Hours: 2}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	// "Restart": open the same file again.
	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	entries, err := s2.Entries(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].Date.Equal(date("2026-11-01")) {
		t.Fatalf("after reopening got %+v, want 1 entry on 2026-11-01", entries)
	}
}

// --- Step 4 ---------------------------------------------------------------

func TestUpdateAndDeleteEntry(t *testing.T) {
	s := newTestStore(t)
	p, err := s.AddProfile("Ana")
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.AddEntry(Entry{ProfileID: p.ID, Date: date("2026-11-01"), Hours: 1, Description: "before"})
	if err != nil {
		t.Fatal(err)
	}

	e.Description = "after"
	e.Hours = 2.5
	if err := s.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetEntry(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "after" || got.Hours != 2.5 {
		t.Errorf("after update got %+v", got)
	}

	if err := s.DeleteEntry(e.ID); err != nil {
		t.Fatal(err)
	}
	// errors.Is works on our sentinel errors.
	if _, err := s.GetEntry(e.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetEntry after delete: got err %v, want ErrNotFound", err)
	}
	if err := s.DeleteEntry(e.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: got err %v, want ErrNotFound", err)
	}
}

func TestProfileRenameAndDelete(t *testing.T) {
	s := newTestStore(t)
	ana, _ := s.AddProfile("Ana")
	luis, _ := s.AddProfile("Luis")

	if err := s.RenameProfile(ana.ID, "Luis"); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("rename to an existing name: got %v, want ErrDuplicateName", err)
	}
	if err := s.RenameProfile(ana.ID, "Ana María"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddEntry(Entry{ProfileID: luis.ID, Date: date("2026-11-01"), Hours: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProfile(luis.ID); !errors.Is(err, ErrProfileHasEntries) {
		t.Errorf("delete profile with entries: got %v, want ErrProfileHasEntries", err)
	}
	if err := s.DeleteProfile(ana.ID); err != nil {
		t.Errorf("delete profile without entries: %v", err)
	}

	counts, err := s.EntryCounts()
	if err != nil {
		t.Fatal(err)
	}
	if counts[luis.ID] != 1 || counts[ana.ID] != 0 {
		t.Errorf("EntryCounts = %v", counts)
	}
}
