// Step 3: the Store, now saving everything in a SQLite database file.
//
// The methods have the same names as in step 2, but most of them now
// return an extra `error`, because talking to a database can fail
// (disk full, file locked, bad data...). In Go that's part of the
// function's signature, so the caller can't forget about it.
package main

import (
	"database/sql" // Go's standard database interface (like Python's DB-API)
	"errors"
	"fmt"
	"strings"
	"time"

	// The "_" is a BLANK import: we never call this package by name.
	// Importing it runs its setup code, which registers a driver called
	// "sqlite" with database/sql. modernc.org/sqlite is written in pure Go,
	// so it doesn't need a C compiler (unlike Python's sqlite3, which is
	// a C library bundled with Python).
	_ "modernc.org/sqlite"
)

// Step 4: "sentinel" errors. These are fixed error values that callers can
// check for with errors.Is(err, ErrNotFound), the way you'd write
// `except NotFoundError:` in Python. The Err prefix is a Go convention.
var (
	ErrNotFound          = errors.New("not found")
	ErrDuplicateName     = errors.New("a profile with that name already exists")
	ErrProfileHasEntries = errors.New("profile still has entries")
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
	if isUniqueViolation(err) {
		return Profile{}, ErrDuplicateName
	}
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

// entryColumns lists the columns in the order scanEntry expects them.
const entryColumns = `id, profile_id, date, hours, category, description`

// Entries returns entries newest first. Same-day entries keep the order
// they were added. If profileID is 0 it returns everyone's entries,
// otherwise only that person's.
func (s *Store) Entries(profileID int) ([]Entry, error) {
	query := `SELECT ` + entryColumns + ` FROM entries`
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
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// --- Step 4 additions -----------------------------------------------------

// scanner is an INTERFACE: it describes what a type can DO, not what it is.
// Any type with a method `Scan(dest ...any) error` counts as a scanner.
// Both *sql.Row (one row) and *sql.Rows (many rows) have that method, so
// scanEntry works with either. Types never declare "I implement scanner";
// Go checks it automatically. (Python calls this "duck typing", but Go
// checks it when compiling instead of when running.)
type scanner interface {
	Scan(dest ...any) error
}

// scanEntry reads one row (in entryColumns order) into an Entry.
func scanEntry(row scanner) (Entry, error) {
	var e Entry
	var date string // the database stores the date as text
	if err := row.Scan(&e.ID, &e.ProfileID, &date, &e.Hours, &e.Category, &e.Description); err != nil {
		return Entry{}, err
	}
	// time.Parse turns "2026-11-28" back into a time.Time.
	// Python: datetime.strptime(date, "%Y-%m-%d")
	d, err := time.Parse(dateLayout, date)
	if err != nil {
		return Entry{}, fmt.Errorf("entry %d has a bad date %q: %w", e.ID, date, err)
	}
	e.Date = d
	return e, nil
}

// GetEntry returns one entry, or ErrNotFound.
func (s *Store) GetEntry(id int) (Entry, error) {
	row := s.db.QueryRow(`SELECT `+entryColumns+` FROM entries WHERE id = ?`, id)
	e, err := scanEntry(row)
	// errors.Is checks whether err IS (or wraps) a specific error.
	// database/sql returns sql.ErrNoRows when a QueryRow finds nothing;
	// we translate it into our own ErrNotFound.
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	return e, err
}

// UpdateEntry saves changes to an existing entry (found by e.ID).
func (s *Store) UpdateEntry(e Entry) error {
	res, err := s.db.Exec(
		`UPDATE entries
		    SET profile_id = ?, date = ?, hours = ?, category = ?, description = ?
		  WHERE id = ?`,
		e.ProfileID, e.Date.Format(dateLayout), e.Hours, e.Category, e.Description, e.ID,
	)
	if err != nil {
		return fmt.Errorf("update entry %d: %w", e.ID, err)
	}
	return mustAffectOne(res)
}

// DeleteEntry removes an entry.
func (s *Store) DeleteEntry(id int) error {
	res, err := s.db.Exec(`DELETE FROM entries WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete entry %d: %w", id, err)
	}
	return mustAffectOne(res)
}

// Categories returns every category used so far, alphabetically.
// The add form uses it to suggest categories as you type.
func (s *Store) Categories() ([]string, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT category FROM entries WHERE category <> '' ORDER BY category COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	var categories []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

// RenameProfile changes a person's name.
func (s *Store) RenameProfile(id int, name string) error {
	res, err := s.db.Exec(`UPDATE profiles SET name = ? WHERE id = ?`, name, id)
	if isUniqueViolation(err) {
		return ErrDuplicateName
	}
	if err != nil {
		return fmt.Errorf("rename profile %d: %w", id, err)
	}
	return mustAffectOne(res)
}

// DeleteProfile removes a person. It refuses while they still have entries,
// so you can't lose logged work by accident.
func (s *Store) DeleteProfile(id int) error {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM entries WHERE profile_id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		// %w wraps our sentinel error, so errors.Is(err, ErrProfileHasEntries)
		// is still true, but the message also says how many entries.
		return fmt.Errorf("%w (%d)", ErrProfileHasEntries, n)
	}

	res, err := s.db.Exec(`DELETE FROM profiles WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete profile %d: %w", id, err)
	}
	return mustAffectOne(res)
}

// mustAffectOne returns ErrNotFound if an UPDATE or DELETE matched no rows
// (for example, someone deleted the entry in another browser tab).
func mustAffectOne(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// isUniqueViolation reports whether err came from a UNIQUE constraint,
// e.g. adding a second profile called "Ana". Checking the message text is
// the simplest way; the driver also has numeric error codes if you ever
// need to be stricter.
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// EntryCounts returns how many entries each profile has, e.g. {1: 12, 2: 3}.
// Profiles with no entries are simply missing from the map; reading a
// missing key gives 0, which is exactly the right answer.
func (s *Store) EntryCounts() (map[int]int, error) {
	rows, err := s.db.Query(`SELECT profile_id, COUNT(*) FROM entries GROUP BY profile_id`)
	if err != nil {
		return nil, fmt.Errorf("count entries: %w", err)
	}
	defer rows.Close()

	counts := make(map[int]int)
	for rows.Next() {
		var id, n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	return counts, rows.Err()
}

// --- Step 5: import -------------------------------------------------------

// ImportResult says what an import did (or, in a dry run, would do).
type ImportResult struct {
	Imported   int      // entries added
	Skipped    int      // entries that were already in the database
	NewPeople  []string // people that didn't exist yet and were created
	TotalHours float64  // hours of the imported entries
}

// ImportEntries saves many rows at once, all inside one TRANSACTION:
// either every row is saved, or (if anything fails) none is.
//
// People are matched by name, ignoring upper/lower case ("ana" = "Ana").
// Unknown names become new profiles.
//
// A row is skipped if the same person already has an entry with the same
// date, hours and description from BEFORE this import, so importing the
// same file twice doesn't double your hours. Repeated lines inside the
// file are all kept (two identical 1h meetings on one day can be real).
//
// With dryRun=true it does all the work and then ROLLS BACK (undoes)
// the transaction, so the result is an exact preview and nothing changes.
func (s *Store) ImportEntries(rows []ImportRow, dryRun bool) (ImportResult, error) {
	var result ImportResult

	// Begin starts a transaction. From here on, every query goes through
	// tx, not s.db. (Important here: the store allows only one connection,
	// so an s.db call while tx is open would wait forever.)
	tx, err := s.db.Begin()
	if err != nil {
		return result, err
	}
	// If we return early because of an error, or for a dry run, this undoes
	// everything. After a successful Commit, Rollback does nothing.
	defer tx.Rollback()

	// Entries with an id up to this one existed before the import.
	var lastExistingID int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM entries`).Scan(&lastExistingID); err != nil {
		return result, err
	}

	// Load existing people: lower-case name -> id.
	ids := make(map[string]int)
	profileRows, err := tx.Query(`SELECT id, name FROM profiles`)
	if err != nil {
		return result, err
	}
	for profileRows.Next() {
		var id int
		var name string
		if err := profileRows.Scan(&id, &name); err != nil {
			profileRows.Close()
			return result, err
		}
		ids[strings.ToLower(name)] = id
	}
	profileRows.Close()
	if err := profileRows.Err(); err != nil {
		return result, err
	}

	for _, row := range rows {
		key := strings.ToLower(row.Person)
		profileID, known := ids[key]
		if !known {
			res, err := tx.Exec(`INSERT INTO profiles (name) VALUES (?)`, row.Person)
			if err != nil {
				return result, fmt.Errorf("line %d: add person %q: %w", row.Line, row.Person, err)
			}
			id, err := res.LastInsertId()
			if err != nil {
				return result, err
			}
			profileID = int(id)
			ids[key] = profileID
			result.NewPeople = append(result.NewPeople, row.Person)
		}

		date := row.Date.Format(dateLayout)
		var existing int
		err := tx.QueryRow(
			`SELECT COUNT(*) FROM entries
			  WHERE id <= ? AND profile_id = ? AND date = ? AND hours = ? AND description = ?`,
			lastExistingID, profileID, date, row.Hours, row.Description,
		).Scan(&existing)
		if err != nil {
			return result, err
		}
		if existing > 0 {
			result.Skipped++
			continue // skip to the next row
		}

		_, err = tx.Exec(
			`INSERT INTO entries (profile_id, date, hours, category, description) VALUES (?, ?, ?, ?, ?)`,
			profileID, date, row.Hours, row.Category, row.Description,
		)
		if err != nil {
			return result, fmt.Errorf("line %d: %w", row.Line, err)
		}
		result.Imported++
		result.TotalHours += row.Hours
	}

	if dryRun {
		return result, nil // the deferred Rollback undoes everything
	}
	if err := tx.Commit(); err != nil {
		return result, fmt.Errorf("save import: %w", err)
	}
	return result, nil
}

// --- Step 6: summary --------------------------------------------------------

// EntriesBetween returns everyone's entries from `from` to `to` (both
// included), oldest first.
//
// Dates are stored as "2006-01-02" text, and text in that format sorts in
// the same order as the dates, so plain >= and <= work.
func (s *Store) EntriesBetween(from, to time.Time) ([]Entry, error) {
	rows, err := s.db.Query(
		`SELECT `+entryColumns+` FROM entries
		  WHERE date >= ? AND date <= ?
		  ORDER BY date, id`,
		from.Format(dateLayout), to.Format(dateLayout),
	)
	if err != nil {
		return nil, fmt.Errorf("list entries between: %w", err)
	}
	defer rows.Close()

	var entries []Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
