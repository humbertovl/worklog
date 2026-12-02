// Step 2: the data model.
//
// All .go files in the same folder with "package main" are ONE package.
// Go compiles them together, so main.go can use Store from this file
// without any import. (Python would need `from models import Store`.)
package main

import (
	"sort"
	"time"
)

// Profile is a person whose work we log: you or a team member.
//
// A struct is a group of named fields, roughly like a Python dataclass:
//
//	@dataclass
//	class Profile:
//	    id: int
//	    name: str
type Profile struct {
	ID   int
	Name string
}

// Entry is one logged work activity.
type Entry struct {
	ID          int
	ProfileID   int       // which Profile did this work (like a foreign key)
	Date        time.Time // Go's built-in date/time type
	Hours       float64   // float64 = Python's float (1.5 hours, etc.)
	Category    string    // e.g. "Meeting", "Development", a project name
	Description string
}

// Store keeps all profiles and entries in memory (for now).
// In step 3 we'll swap the insides for SQLite but keep the same methods,
// so the rest of the app won't need to change.
//
// The fields start with lowercase letters, so they are private:
// code outside this package must use the methods below.
type Store struct {
	profiles    []Profile // []Profile = a "slice" of Profiles (like a Python list)
	entries     []Entry
	nextEntryID int
}

// NewStore creates an empty Store.
//
// &Store{...} creates a Store and returns a POINTER to it (*Store).
// Everyone who gets this pointer shares the SAME Store, instead of each
// getting their own copy. Go has no constructors; a function named
// NewXxx is the convention.
func NewStore() *Store {
	return &Store{nextEntryID: 1}
}

// AddProfile is a METHOD: a function attached to a type.
// "(s *Store)" is the receiver, Go's version of Python's `self`.
// It's a pointer (*Store) because this method CHANGES the store;
// with a plain Store it would modify a copy and the change would be lost.
func (s *Store) AddProfile(name string) Profile {
	p := Profile{ID: len(s.profiles) + 1, Name: name}
	// append returns the (possibly new) slice, so you must assign it back.
	// Python: self.profiles.append(p)
	s.profiles = append(s.profiles, p)
	return p
}

// AddEntry saves an entry and gives it an ID.
// e is a copy of the caller's Entry, so setting e.ID here doesn't change
// theirs. That's why we return the saved entry.
func (s *Store) AddEntry(e Entry) Entry {
	e.ID = s.nextEntryID
	s.nextEntryID++ // ++ exists in Go (but only as a statement, not x = y++)
	s.entries = append(s.entries, e)
	return e
}

// Profiles returns all profiles.
func (s *Store) Profiles() []Profile {
	return s.profiles
}

// ProfileNames returns a map from profile ID to name, e.g. {1: "Ana"}.
// map[int]string is a dict whose keys are ints and values are strings.
func (s *Store) ProfileNames() map[int]string {
	names := make(map[int]string) // make() creates an empty map: names = {}
	for _, p := range s.profiles {
		names[p.ID] = p.Name
	}
	return names
}

// Entries returns entries newest first.
// If profileID is 0 it returns everyone's entries, otherwise only that
// person's. (IDs start at 1, so 0 is safe to use as "all".)
func (s *Store) Entries(profileID int) []Entry {
	// var declares a variable with its "zero value". For a slice that's
	// nil, an empty list you can still append to.
	var result []Entry

	// range loops over a slice and gives (index, value).
	// _ means "I don't need the index". Python: for e in self.entries:
	for _, e := range s.entries {
		if profileID == 0 || e.ProfileID == profileID {
			result = append(result, e)
		}
	}

	// Sort newest first. SliceStable keeps same-day entries in the order
	// they were added. The second argument is an anonymous function
	// (like a Python lambda) that answers "should i come before j?".
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].Date.After(result[j].Date)
	})
	return result
}

// TotalHours adds up the hours of the given entries.
// This is a plain function (no receiver), since it doesn't need the Store.
func TotalHours(entries []Entry) float64 {
	total := 0.0 // 0.0 makes total a float64; plain 0 would make it an int
	for _, e := range entries {
		total += e.Hours
	}
	return total
}

// seedSampleData fills the store with example data so the page isn't empty.
// We'll remove this once you can add real entries (step 4).
func seedSampleData(s *Store) {
	me := s.AddProfile("Humberto")
	ana := s.AddProfile("Ana")
	carlos := s.AddProfile("Carlos")

	// A small helper defined inside a function. time.Date needs all parts:
	// year, month, day, hour, minute, second, nanosecond, location.
	day := func(year int, month time.Month, d int) time.Time {
		return time.Date(year, month, d, 0, 0, 0, 0, time.Local)
	}

	// A slice literal: a list of Entry values written out in place.
	samples := []Entry{
		{ProfileID: me.ID, Date: day(2026, time.September, 2), Hours: 1, Category: "Meeting", Description: "Sprint planning"},
		{ProfileID: me.ID, Date: day(2026, time.September, 2), Hours: 5.5, Category: "Development", Description: "Invoice export feature"},
		{ProfileID: ana.ID, Date: day(2026, time.October, 14), Hours: 3, Category: "Support", Description: "Customer ticket triage"},
		{ProfileID: carlos.ID, Date: day(2026, time.November, 20), Hours: 2, Category: "Development", Description: "Code review for payments module"},
		{ProfileID: me.ID, Date: day(2026, time.November, 28), Hours: 4, Category: "Documentation", Description: "Wrote deployment guide"},
	}
	for _, e := range samples {
		s.AddEntry(e)
	}
}
