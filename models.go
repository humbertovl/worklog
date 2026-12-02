// The data model: what a Profile and an Entry are.
//
// All .go files in the same folder with "package main" are ONE package.
// Go compiles them together, so main.go can use Entry from this file
// without any import. (Python would need `from models import Entry`.)
//
// Step 3: the in-memory Store moved to store.go (now backed by SQLite)
// and the sample data moved to seed.go.
package main

import "time"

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
	ProfileID   int       // which Profile did this work (a foreign key in the database)
	Date        time.Time // Go's built-in date/time type
	Hours       float64   // float64 = Python's float (1.5 hours, etc.)
	Category    string    // e.g. "Meeting", "Development", a project name
	Description string
}

// TotalHours adds up the hours of the given entries.
func TotalHours(entries []Entry) float64 {
	total := 0.0 // 0.0 makes total a float64; plain 0 would make it an int
	for _, e := range entries {
		total += e.Hours
	}
	return total
}
