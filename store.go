// Step 3: the Store, now saving everything in a SQLite database file.
//
// The methods have the same names as in step 2, but most of them now
// return an extra `error`, because talking to a database can fail
// (disk full, file locked, bad data...). In Go that's part of the
// function's signature, so the caller can't forget about it.
package main

import (
	"database/sql" // Go's standard database interface (like Python's DB-API)
	"fmt"
	"time"

	// The "_" is a BLANK import: we never call this package by name.
	// Importing it runs its setup code, which registers a driver called
	// "sqlite" with database/sql. modernc.org/sqlite is written in pure Go,
	// so it doesn't need a C compiler (unlike Python's sqlite3, which is
	// a C library bundled with Python).
	_ "modernc.org/sqlite"
)

// dateLayout is how dates are stored in the database: "2026-11-28".
// const = a value that can never change.
const dateLayout = "2006-01-02"

// schema creates the tables if they don't exist yet, so the app sets up
// the database on its own the first time it runs.
// Backticks `...` make a raw string that can span multiple lines
// (like Python's """...""").
const schema = `
CREATE TABLE IF NOT EXISTS profiles (
	id   INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT    NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS entries (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	profile_id  INTEGER NOT NULL REFERENCES profiles(id),
	date        TEXT    NOT NULL,  -- "2006-01-02"
	hours       REAL    NOT NULL,
	category    TEXT    NOT NULL DEFAULT '',
	description TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_entries_date ON entries(date);
`

// Store gives the rest of the app access to the database.
type Store struct {
	db *sql.DB
}

// OpenStore opens (or creates) the database file at path.
//
// It returns TWO values: the store and an error. On success the error is
// nil. On failure the store is nil and the error says what went wrong.
func OpenStore(path string) (*Store, error) {
	// Settings for SQLite, passed after the "?":
	//   foreign_keys(1): reject entries whose profile_id doesn't exist
	//                    (SQLite has this OFF by default!)
	//   busy_timeout(5000): wait up to 5s if the file is busy, instead of failing
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		// fmt.Errorf with %w "wraps" the original error and adds context,
		// so the final message reads "open database: <original problem>".
		return nil, fmt.Errorf("open database: %w", err)
	}

	// database/sql keeps a pool of connections. SQLite allows only one
	// writer at a time, so with one connection we avoid "database is
	// locked" errors. That's plenty for a one-user app.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create tables: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the database. Call it when the program ends.
func (s *Store) Close() error {
	return s.db.Close()
}

// AddProfile inserts a new person and returns it with its new ID.
func (s *Store) AddProfile(name string) (Profile, error) {
	// The ? are placeholders. The driver fills them in safely, which
	// prevents SQL injection. NEVER build SQL with fmt.Sprintf or +.
	res, err := s.db.Exec(`INSERT INTO profiles (name) VALUES (?)`, name)
	if err != nil {
		// Profile{} is an empty Profile (all zero values). We must return
		// SOMETHING for the first value, even when there's an error.
		return Profile{}, fmt.Errorf("add profile %q: %w", name, err)
	}

	id, err := res.LastInsertId() // returns an int64
	if err != nil {
		return Profile{}, err
	}
	// int(id) converts int64 to int. Go never converts number types
	// automatically; you always have to write it out.
	return Profile{ID: int(id), Name: name}, nil
}

// CountProfiles returns how many profiles exist.
func (s *Store) CountProfiles() (int, error) {
	var n int
	// QueryRow is for queries that return exactly one row.
	// Scan(&n) means "put the result INTO n". &n is the address of n,
	// so Scan can change our variable (it's a pointer, like in step 2).
	err := s.db.QueryRow(`SELECT COUNT(*) FROM profiles`).Scan(&n)
	return n, err
}

// Profiles returns all profiles sorted by name.
func (s *Store) Profiles() ([]Profile, error) {
	rows, err := s.db.Query(`SELECT id, name FROM profiles ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	// defer runs this line when the function RETURNS, however it returns.
	// Python equivalent: a `with` block or try/finally.
	defer rows.Close()

	var profiles []Profile
	for rows.Next() { // Go's only loop keyword is `for`; this is a "while" loop
		var p Profile
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	// rows.Err() reports any error that stopped the loop early.
	return profiles, rows.Err()
}

// ProfileNames returns a map from profile ID to name, e.g. {1: "Ana"}.
func (s *Store) ProfileNames() (map[int]string, error) {
	profiles, err := s.Profiles()
	if err != nil {
		return nil, err
	}
	names := make(map[int]string, len(profiles))
	for _, p := range profiles {
		names[p.ID] = p.Name
	}
	return names, nil
}

// AddEntry saves an entry and returns it with its new ID.
// It fails if e.ProfileID doesn't match an existing profile.
func (s *Store) AddEntry(e Entry) (Entry, error) {
	res, err := s.db.Exec(
		`INSERT INTO entries (profile_id, date, hours, category, description)
		 VALUES (?, ?, ?, ?, ?)`,
		e.ProfileID, e.Date.Format(dateLayout), e.Hours, e.Category, e.Description,
	) // a trailing comma is required when the ) is on its own line
	if err != nil {
		return Entry{}, fmt.Errorf("add entry: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Entry{}, err
	}
	e.ID = int(id)
	return e, nil
}

// Entries returns entries newest first. Same-day entries keep the order
// they were added. If profileID is 0 it returns everyone's entries,
// otherwise only that person's.
func (s *Store) Entries(profileID int) ([]Entry, error) {
	query := `SELECT id, profile_id, date, hours, category, description FROM entries`
	// args is a slice of "any" values: the values for the ? placeholders.
	// `any` means "a value of any type" (like an untyped Python variable).
	var args []any
	if profileID != 0 {
		query += ` WHERE profile_id = ?`
		args = append(args, profileID)
	}
	query += ` ORDER BY date DESC, id ASC`

	// args... "spreads" the slice into separate arguments (Python: *args).
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}
	defer rows.Close()

	var entries []Entry
	for rows.Next() {
		var e Entry
		var date string // the database stores the date as text
		if err := rows.Scan(&e.ID, &e.ProfileID, &date, &e.Hours, &e.Category, &e.Description); err != nil {
			return nil, err
		}
		// time.Parse turns "2026-11-28" back into a time.Time.
		// Python: datetime.strptime(date, "%Y-%m-%d")
		e.Date, err = time.Parse(dateLayout, date)
		if err != nil {
			return nil, fmt.Errorf("entry %d has a bad date %q: %w", e.ID, date, err)
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
