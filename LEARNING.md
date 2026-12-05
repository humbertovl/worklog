# Learning Go with worklog

Notes for each step of the project. Each step is one git commit, so you can
go back and see exactly what changed: `git log`, then `git show <commit>`.

---

## Step 1 — Hello world web server

**Files:** `go.mod`, `main.go`

### Run it
```bash
go run .          # compile + run in one go (like `python main.py`)
```
Open http://localhost:8080 and http://localhost:8080/hello/YourName.
Stop it with `Ctrl+C`.

To build a real executable instead: `go build` creates a `worklog` binary
(`worklog.exe` on Windows) that you can run without Go installed.

### `go.mod` — the project file
```
module worklog
go 1.22
```
- `module worklog` is the project's name. Later, when we split code into
  folders, imports will look like `worklog/store`.
- `go 1.22` is the minimum Go version needed.
- Python comparison: a mix of `pyproject.toml` and `requirements.txt`. When we
  add the SQLite driver in step 3, it gets listed here automatically.
- It was created with `go mod init worklog`. You only do that once per project.

### Go vs Python cheat sheet (step 1)

| Python | Go | Notes |
|---|---|---|
| `x = 5` | `x := 5` | `:=` declares a **new** variable. The type is inferred and fixed after that. |
| `x = 6` (reassign) | `x = 6` | Plain `=` assigns to an existing variable. |
| `def greet(name: str) -> str:` | `func greet(name string) string {` | The type comes **after** the name. |
| `import os` | `import "os"` | Import paths are strings. An unused import is a **compile error**. |
| `print(f"Hi {name}")` | `fmt.Printf("Hi %s\n", name)` | Or `fmt.Println("Hi", name)`. |
| indentation | `{ }` braces | Run `gofmt -w .` (or let your editor do it) and Go formats the code for you. |
| `if __name__ == "__main__":` | `package main` + `func main()` | The program starts at `main()`. |

### Uppercase vs lowercase matters!
In `fmt.Println`, `http.HandleFunc` and `r.PathValue`, the name after the
dot starts with an **Uppercase** letter, which means it is **exported**
(public). Names starting with a lowercase letter, like our `homeHandler`, are
private to their package. Go has no `public`/`private` keywords; capitalization
is how you control it.

### Handlers
```go
func homeHandler(w http.ResponseWriter, r *http.Request) { ... }
```
Every web handler gets the same two things:
- `w`: you write the response into it.
- `r`: the incoming request (URL, form fields, headers).

`*http.Request` is a **pointer** to a Request. A pointer means "here's where
the original lives" instead of a copy. Python passes objects around that way
all the time without telling you; Go makes you write it out. You'll see `*`
and `&` a lot more in step 2.

### Routing (Go 1.22+)
```go
http.HandleFunc("GET /hello/{name}", helloHandler)
// inside the handler:
name := r.PathValue("name")
```
- `GET` limits the route to GET requests. Later we'll use `POST`, `DELETE`, etc.
- `{name}` is a URL variable.
- `/{$}` means "exactly `/`". A bare `/` would match every URL.

### Errors are values
```go
log.Fatal(http.ListenAndServe(addr, nil))
```
Go has no exceptions. Functions that can fail **return** an `error`. Here,
`ListenAndServe` only returns if something broke (for example, port 8080 is
already in use), and `log.Fatal` prints the error and exits. Step 3 is where
you'll write the typical Go pattern:
```go
result, err := doSomething()
if err != nil {
    return err
}
```

### Try it yourself (optional)
1. Add a route `GET /about` that prints what the app is for.
2. Change the port to `:9000`.
3. Add an import you don't use and run `go run .`. Read the error.
4. In `helloHandler`, use `strings.ToUpper(name)` (you'll need to
   `import "strings"`) to shout the greeting.

---

## Step 2 — Data model, profiles and HTML templates

**Files:** `models.go` (new), `handlers.go` (new), `templates/index.html` (new), `main.go` (updated)

### Run it
```bash
go run .
```
- http://localhost:8080: everyone's entries plus the total hours
- http://localhost:8080/?profile=2: only Ana's entries
- http://localhost:8080/?profile=abc: an error page (try it!)

The data is **sample data in memory**. It resets every time you restart.
Step 3 adds the real database. (The `/hello/{name}` route from step 1 was
removed; it was only a demo.)

### One package, many files
`main.go`, `models.go` and `handlers.go` all say `package main`, so Go treats
them as **one unit**. `main.go` can call `NewStore()` without importing
anything. Python is different: every file is its own module.

### Structs: Go's dataclasses
```go
type Entry struct {
    ID        int
    ProfileID int       // links the entry to a Profile
    Date      time.Time
    Hours     float64
    ...
}
e := Entry{ProfileID: 1, Hours: 2.5}   // fields you leave out get "zero values"
e.Hours = 3                            // access fields with a dot
```
**Zero values:** every type has a default. `int` → `0`, `string` → `""`,
`float64` → `0.0`, `bool` → `false`, slices and maps → `nil`. Go has no
`None` for plain values. That's why profile ID `0` can mean "everyone": real
IDs start at 1.

### Profiles: how entries are tied to people
Each `Entry` stores a `ProfileID`, not the name. To show the name we look it
up in a map:
```go
names := store.ProfileNames()   // map[int]string{1: "Humberto", 2: "Ana", ...}
names[entry.ProfileID]          // "Humberto"
```
This is how a database does it too (a foreign key). If someone's name
changes, you update one place.

### Slices and maps (lists and dicts)

| Python | Go |
|---|---|
| `items = []` | `var items []Entry` |
| `items.append(x)` | `items = append(items, x)` ← you must assign it back! |
| `for x in items:` | `for _, x := range items {` |
| `for i, x in enumerate(items):` | `for i, x := range items {` |
| `len(items)` | `len(items)` |
| `d = {}` | `d := make(map[int]string)` |
| `d[1] = "Ana"` | `d[1] = "Ana"` |
| `d.get(1)` | `d[1]` (a missing key gives the zero value, `""`) |
| `lambda a, b: ...` | `func(a, b int) bool { return ... }` |

### Methods and pointers (`*` and `&`)
```go
func (s *Store) AddEntry(e Entry) Entry { ... }
//    ^^^^^^^^^ the receiver: Go's version of `self`
```
- `&Store{}` creates a Store and gives you its **address** (a pointer, `*Store`).
- With a pointer receiver `(s *Store)`, the method changes **the** store.
- With a value receiver `(s Store)`, Go passes a **copy**, so changes would
  be lost when the method returns.
- Rule of thumb for now: **if a method changes the struct, use `*`**. Most
  people use `*` for all methods of a type to keep it consistent.

Plain struct values are also copied when passed to functions. Inside
`AddEntry(e Entry)`, `e` is a copy, which is why it **returns** the saved entry
with its new ID.

### Multiple return values and errors
```go
id, err := strconv.Atoi("42")   // Python: int("42"), which can raise
if err != nil {
    http.Error(w, "profile must be a number", http.StatusBadRequest)
    return
}
```
In Go you deal with the error **right where it happens**, instead of
using `try/except` somewhere further up. You'll write `if err != nil` a lot.

### Templates (`html/template`)
Similar to Jinja2, with different syntax:

| Jinja2 | Go template |
|---|---|
| `{{ entry.hours }}` | `{{.Hours}}` |
| `{% for e in entries %}` | `{{range .Entries}}` (inside it, `.` is the current item) |
| `{% else %}` in a for loop | `{{else}}` inside `range` (when the list is empty) |
| `{% if a == b %}` | `{{if eq .A .B}}` |
| `{{ names[e.profile_id] }}` | `{{index $.ProfileNames .ProfileID}}` |
| `{{ "%.1f" % total }}` | `{{printf "%.1f" .TotalHours}}` |

`$` means "the data passed to the template". Inside a `range`, `.` has
changed to the current item, so you use `$` to get back to the top.

`html/template` **escapes** values automatically. A description like
`<script>` is shown as text, not run. That's the reason to use it instead of
`text/template` for web pages.

### Go's strange date formatting
```go
date.Format("2006-01-02")   // → "2026-11-28"
```
Go doesn't use `%Y-%m-%d`. You write how the **reference date**
`Mon Jan 2 15:04:05 2006` would look in your format. The numbers count up:
month 1, day 2, hour 3 (15), minute 4, second 5, year 6.
- `"02/01/2006"` → `28/11/2026`
- `"Jan 2, 2006"` → `Nov 28, 2026`

### Try it yourself (optional)
1. Add yourself a 4th profile and a few entries in `seedSampleData`.
2. Show the date as `Mon 28 Nov` (hint: `"Mon 2 Jan"`).
3. Add a `CountEntries` line under the total showing `len .Entries`
   (hint: `{{len .Entries}}` works in templates).
4. Write a method `func (s *Store) ProfileByID(id int) (Profile, bool)` that
   returns the profile and `true`, or an empty `Profile{}` and `false` if not
   found. This "value, ok" pattern is very common in Go.

---

## Step 3 — Saving data in SQLite

**Files:** `store.go` (new: the database code), `seed.go` (new: sample data),
`store_test.go` (new: tests), `models.go`, `handlers.go`, `main.go`
(updated), `go.mod` / `go.sum` (the SQLite driver)

### Run it
```bash
go run .              # starts with an empty database in ./worklog.db
go run . -seed        # adds the sample data, but only if the database is empty
go run . -help        # list all options
go run . -db other.db -addr :9000
go test ./...         # run the tests
```
Stop the server and start it again: your data is still there. To start
over, delete `worklog.db`. It's in `.gitignore`, so your real work log
never ends up on GitHub.

### Adding a package: `go get`, `go.mod`, `go.sum`
```bash
go get modernc.org/sqlite@v1.36.1
```
- `go.mod` now has `require modernc.org/sqlite v1.36.1`, like a pinned line
  in `requirements.txt`.
- `go.sum` stores checksums of every downloaded package so nobody can swap
  them out. Commit it, but never edit it by hand.
- `go mod tidy` adds what's missing and removes what's unused.
- **Why v1.36.1 and not the latest?** Newer versions require Go 1.24+, and
  your work computer might have Go 1.22. If you upgrade Go later, you can run
  `go get modernc.org/sqlite@latest`.
- Packages are downloaded once to a shared cache (`go env GOMODCACHE`). There
  are no virtualenvs and no `node_modules` folder.

### Blank imports
```go
import _ "modernc.org/sqlite"
```
We never write `sqlite.Something`. Importing the package registers the
`"sqlite"` driver, and from then on we only use the standard
`database/sql`. The `_` tells Go "yes, I'm importing this on purpose without
using its name" (an unused import is normally a compile error).

### database/sql in four calls

| What | Go | Python sqlite3 |
|---|---|---|
| Open | `db, err := sql.Open("sqlite", path)` | `con = sqlite3.connect(path)` |
| Change data | `res, err := db.Exec("INSERT ... VALUES (?)", name)` | `con.execute(...)` |
| One row | `db.QueryRow("SELECT COUNT(*) ...").Scan(&n)` | `con.execute(...).fetchone()` |
| Many rows | `rows, err := db.Query(...)` + `for rows.Next() { rows.Scan(...) }` | `for row in con.execute(...):` |

- **Always use `?` placeholders**, never `fmt.Sprintf` or `+` to put values
  into SQL. Placeholders prevent SQL injection.
- `Scan(&e.ID, &e.Name)` takes **pointers** (`&`) so it can fill in your
  variables. That's the second use of `&` after step 2.
- No `commit()` needed: unlike Python's `sqlite3`, each `Exec` is saved right
  away. (Transactions, for saving several changes as one, come later if we
  need them.)

### Error handling gets real
In step 2, `store.Entries(0)` couldn't fail. Now it reads from disk, so it
returns `([]Entry, error)` and every caller checks:
```go
entries, err := a.store.Entries(selected)
if err != nil {
    serverError(w, err)
    return
}
```
**Wrapping errors** adds context as the error travels up:
```go
return nil, fmt.Errorf("list entries: %w", err)
// final message: "list entries: no such table: entries"
```
`%w` keeps the original error inside, so code further up can still ask
"was it error X?". You'll see `errors.Is` later.

When a function returns `(Profile, error)` and fails, it still has to return
*something* as the first value. The convention is the zero value,
`Profile{}`, and callers never use it when `err != nil`.

### `defer`: cleanup that always runs
```go
rows, err := s.db.Query(...)
if err != nil { return nil, err }
defer rows.Close()   // runs when the function returns, whichever return it is
```
This works like Python's `with` block or `try/finally`. Put the `defer` right
after the line that opened the thing, so you can't forget it.

### Explicit type conversions
```go
id, _ := res.LastInsertId()   // id is an int64
Profile{ID: int(id)}          // convert by hand: Go never converts numbers for you
```

### Command-line flags (the `flag` package)
```go
seed := flag.Bool("seed", false, "add sample data if the database is empty")
flag.Parse()
if *seed { ... }   // *seed = "the value this pointer points to"
```
This is like Python's `argparse`, and `-help` comes for free.
`flag.Bool` returns a **pointer** (`*bool`), so you read the value with `*seed`.

### Tests (`go test`)
Go has testing built in:
- Test files end in `_test.go`. Test functions are named `TestXxx(t *testing.T)`.
- `t.Errorf(...)` marks the test as failed and keeps going. `t.Fatalf(...)`
  marks it as failed and stops it.
- `t.TempDir()` gives you a folder that's deleted after the test, so each test
  gets a fresh database.
- `go test ./...` runs every test. `go test -v ./...` shows each test name.
- `go test -run Duplicate ./...` runs only the tests whose name matches.

Our tests check things that are easy to break without noticing: the sort
order, the per-person filter, that a missing profile is **rejected** (SQLite
has foreign keys **off** by default, so we turn them on with
`_pragma=foreign_keys(1)`), and that data survives a restart.

### Try it yourself (optional)
1. Look inside the database. `sqlite3 worklog.db "SELECT * FROM entries"`
   works if you have the `sqlite3` tool. Otherwise, Python works:
   `python -c "import sqlite3; print(sqlite3.connect('worklog.db').execute('select * from entries').fetchall())"`
2. Break a test on purpose (change `want 3` to `want 4`), run `go test ./...`,
   and read the output. Then change it back.
3. Write `func (s *Store) DeleteEntry(id int) error` and a test for it. You'll
   need it in step 4 anyway. Hint: `db.Exec("DELETE FROM entries WHERE id = ?", id)`.
4. Remove the `_pragma=foreign_keys(1)` part, run the tests, and see which one
   fails and why. Then put it back.

---

## Step 4 — Add, edit and delete with HTMX

**Files:** `forms.go` (new: reading and checking forms), `handlers.go`
(rewritten), `store.go` (new methods), `templates/layout.html`,
`templates/entries.html`, `templates/profiles.html` (new),
`templates/index.html` (updated), `static/` (new: HTMX, Pico.css, app.css),
`handlers_test.go` (new)

### Run it
```bash
go run .
```
1. Go to **People** and add yourself and your team.
2. Go back to **Entries** and add work. After each add, the form keeps the
   date, person and category and clears the rest, so logging several things
   from one day is quick.
3. Use **Edit** on a row to change it in place, and **Save** or **Cancel**.
4. Use **Delete** to remove an entry (it asks first).
5. People who still have entries can't be deleted, so no logged work is lost.

**Note:** if you ran step 3 with `-seed`, that sample data
is still in `worklog.db`. Delete the file to start clean with your real data.

### How HTMX works
Normally, submitting a form reloads the whole page. With HTMX you add
attributes to normal HTML, and only **part** of the page is replaced:
```html
<button hx-delete="/entries/5" hx-target="#entry-table" hx-swap="outerHTML"
        hx-confirm="Delete this entry?">Delete</button>
```
1. When clicked, HTMX sends `DELETE /entries/5`.
2. The Go handler deletes the entry and answers with **just the table's HTML**.
3. HTMX puts that HTML where `#entry-table` was.

The server still renders all the HTML; there's no JSON and no JavaScript
code of our own. That's why it fits Go's `html/template` so well.

| Attribute | Meaning |
|---|---|
| `hx-get`, `hx-post`, `hx-put`, `hx-delete` | send this kind of request to the URL |
| `hx-target="#id"` / `"closest tr"` | which element to replace (default: the element itself) |
| `hx-swap="outerHTML"` | replace the whole element (default `innerHTML` replaces only its inside) |
| `hx-include="closest tr"` | also send the inputs in that element (rows can't contain a `<form>`) |
| `hx-confirm="..."` | ask before sending |
| `hx-swap-oob="true"` | in a **response**: also replace the page element with the same id |

Two server-side tricks used here:
- **Out-of-band swap:** after adding an entry, the response is a fresh form
  **plus** the table marked `hx-swap-oob="true"`, so one request updates two
  places.
- **Response headers:** when an edit is invalid, the handler sets
  `HX-Retarget: #entry-row-5`, so HTMX puts the error into that row instead
  of replacing the whole table.

### HTTP methods and status codes
- `GET` reads, `POST` creates, `PUT` updates, `DELETE` deletes. Routes like
  `"PUT /entries/{id}"` pick the handler by method **and** path.
- `200 OK`: it worked. `422 Unprocessable Entity`: the form has mistakes.
  `404 Not Found`, `400 Bad Request`, `500 Internal Server Error`.
- HTMX ignores 4xx/5xx answers by default. The `htmx-config` line in
  `layout.html` tells it to show 422 answers (the form with error messages).

### Validation: strings in, Entry out (`forms.go`)
The browser always sends text. `readEntryForm` collects it as strings, and
`validate` converts and checks it:
```go
form := readEntryForm(r)
entry, valid := form.validate(names)
if !valid {
    // show the form again, with form.Errors and what they typed
}
```
- Keeping the raw strings means the user's input survives a mistake.
- **Never trust the browser.** `required` and `min="0.25"` in the HTML are
  only conveniences, because anyone can send any request. The server checks
  everything again.
- **The NaN trap:** `strconv.ParseFloat("NaN", 64)` works, and every
  comparison with NaN is false. So `if h <= 0 || h > 24 { error }` lets NaN
  through, but `if !(h > 0 && h <= 24) { error }` catches it. There's a test
  for it.

### Sentinel errors and `errors.Is`
```go
var ErrNotFound = errors.New("not found")   // in store.go

err := a.store.DeleteProfile(id)
switch {
case errors.Is(err, ErrProfileHasEntries):   // like `except ProfileHasEntries:`
    // show a friendly message
case err != nil:
    serverError(w, err)
}
```
`errors.Is` also finds the error when it has been wrapped with `%w`:
`fmt.Errorf("%w (%d)", ErrProfileHasEntries, n)` is still
`ErrProfileHasEntries`, with extra detail in the message.

### Interfaces
```go
type scanner interface {
    Scan(dest ...any) error
}
func scanEntry(row scanner) (Entry, error) { ... }
```
An interface is a list of methods. **Any** type that has those methods can be
used as one, without saying so anywhere. `*sql.Row` and `*sql.Rows` both have
`Scan`, so `scanEntry` works for one row (`GetEntry`) and many (`Entries`).
You've already used interfaces without knowing it: `http.ResponseWriter` and
`error` are interfaces too.

### Struct embedding
```go
type entryRow struct {
    Entry              // no field name: embedded
    ProfileName string
}
row.Hours              // works: Entry's fields are "promoted"
```
This is Go's alternative to inheritance: an `entryRow` **has** an `Entry`,
and you can use its fields directly.

### Smaller things you'll spot
- **The "comma ok" idiom:** `name, ok := names[id]`. `ok` is false if the key
  isn't in the map.
- **`switch` with no value** is a tidier `if / else if` chain.
- **Anonymous structs:** `struct{ Form formView; Table tableView }{f, t}` is a
  one-off type, used to pass two things to one template.
- **Named results:** `func filterParam(...) (filter int, ok bool)` names what
  is returned, as documentation.
- **`bytes.Buffer`:** `render` writes the template into memory first, so a
  template error can't send half a page.
- **`http.NewServeMux()`** is the app's own router instead of the global one,
  which keeps tests independent.
- **Template functions:** `template.FuncMap{"hours": formatHours}` lets
  templates call `{{hours .Hours}}`.

### Testing handlers with `httptest`
```go
req := httptest.NewRequest("POST", "/entries", body)
rec := httptest.NewRecorder()
a.routes().ServeHTTP(rec, req)
// rec.Code is the status, rec.Body.String() is the HTML
```
There's no server and no browser; the handler runs directly. `TestCreateEntry`
is a **table-driven test**: a slice of cases, each run with `t.Run`. It's
the most common test style in Go. Run one case with
`go test -run 'TestCreateEntry/bad_hours' -v ./...`.

### Why `static/` has its own copy of HTMX and Pico
The page loads `/static/htmx-2.0.11.min.js` from our own server instead of a
CDN, so it works on networks that block CDNs, and offline. The files were
downloaded from npm's registry and checked against their published
checksums. The version is in the file name, so it's clear what you have.

### Try it yourself (optional)
1. Add a validation rule: the date can't be more than 7 days in the future.
   (Hint: `time.Now().AddDate(0, 0, 7)` and `date.After(...)`.) Add a case for
   it to the table in `TestCreateEntry`.
2. Show the day of the week next to each date in the table
   (`"Mon 2006-01-02"`).
3. Make the description cell show at most 80 characters. Write a template
   function `truncate` and register it in the `FuncMap`.
4. In your browser's developer tools (F12 → Network tab), click **Edit**, then
   **Save**, and look at the requests HTMX sends and the HTML that comes back.

---

## Step 5 — CSV import for the backfill

**Files:** `importcsv.go` (new: reading and checking the CSV),
`store.go` (`ImportEntries`), `handlers.go` (import handlers),
`forms.go` (`parseHours` moved out so both forms and import use it),
`templates/import.html` (new), `importcsv_test.go` (new)

### Use it
1. Put your 3 months in Excel with a header row:
   `date | person | hours | category | description`. Spanish column names
   work too.
2. In Excel use **Save As → CSV UTF-8**, or select the cells (header
   included) and copy them.
3. Open **Import**, choose the file (or paste the cells), pick the date
   format Excel used, and click **Check file**.
4. Read the preview: number of entries, hours, new people, rows already
   saved. If something's wrong you get line numbers, and **nothing** is saved.
5. Click **Confirm import**.

Importing the same file again is safe: rows already saved are skipped. You
can download an example file from the page (**What should the file look
like?**).

### `encoding/csv`
```go
reader := csv.NewReader(strings.NewReader(text))
reader.Comma = ';'          // a rune (one character), not a string
reader.FieldsPerRecord = -1 // allow lines with more or fewer fields
for {
    record, err := reader.Read()     // record is a []string
    if errors.Is(err, io.EOF) {
        break                        // end of the file
    }
    ...
}
```
- `io.EOF` ("end of file") is how Go readers say "no more data". It's an
  error value, but an expected one. Python's `for row in reader:` hides it.
- `reader.FieldPos(0)` gives the line number of the record just read, for
  error messages.
- **Writing** CSV: `csv.NewWriter(w).WriteAll(rows)`. It quotes fields with
  commas or quotes for you (see `/import/example.csv`).

### Things Excel does that the code handles
| Excel does | We handle it in `parseImport` |
|---|---|
| Starts UTF-8 files with an invisible **BOM** (`\uFEFF`) | `strings.TrimPrefix(text, "\uFEFF")` |
| Uses `;` in countries with a decimal comma | `detectDelimiter` counts `\t`, `;` and `,` in line 1 |
| Copy-paste gives **tab**-separated text | same `detectDelimiter` |
| Writes dates in your regional format | the user picks the format, and Go layouts `2/1/2006` accept `3/9/2026` and `03/09/2026` |
| Adds empty `;;;;` lines at the end | `isBlank` skips them |
| Writes hours as `1,5` | `parseHours` (shared with the form) |

### Transactions: all or nothing
```go
tx, err := s.db.Begin()
if err != nil { return result, err }
defer tx.Rollback()        // undo everything... unless we Commit first

tx.Exec("INSERT ...")      // use tx, not s.db, inside the transaction
tx.Exec("INSERT ...")

return result, tx.Commit() // save everything at once
```
- If anything fails halfway, the early `return` triggers the deferred
  `Rollback` and the database is as it was. No half imports.
- After a successful `Commit`, `Rollback` does nothing, so `defer
  tx.Rollback()` right after `Begin` is the standard Go pattern.
- **The preview trick:** with `dryRun=true`, `ImportEntries` does all the
  inserts and then returns without committing, so they're rolled back. The
  preview counts (new people, skipped rows) come from the exact same code as
  the real import, so they can't disagree.
- Python's `sqlite3` uses `with con:` for the same idea.

### `errors.As`: checking an error's type
```go
var parseErr *csv.ParseError
if errors.As(err, &parseErr) {
    // it IS a CSV parse error, and parseErr.Line is available
}
```
- `errors.Is(err, ErrNotFound)` asks: is it **this exact error value**?
- `errors.As(err, &target)` asks: is it **this type of error**? If so, it
  fills in `target` so you can read its fields.
- Python equivalent: `except csv.Error as parse_err:`.

### Uploads
```go
r.Body = http.MaxBytesReader(w, r.Body, 5<<20) // refuse more than 5 MB
r.ParseMultipartForm(5 << 20)
file, _, err := r.FormFile("file")             // a multipart.File
data, err := io.ReadAll(file)                  // []byte
text := string(data)                           // []byte -> string
```
- File uploads use **multipart** encoding. In HTMX you set
  `hx-encoding="multipart/form-data"` on the form.
- `5 << 20` is a **bit shift**: 5 × 2²⁰ = 5 MB. It's a common way to write
  sizes in Go.
- `io.Reader` is the interface behind files, uploads, network connections
  and `strings.NewReader`. Anything that has `Read` works with `io.ReadAll`,
  `csv.NewReader` and so on.

### Smaller things you'll spot
- **Slice expressions:** `rows[:10]` is the first 10 items, like Python.
  Unlike Python, it **panics** if the slice is shorter, which is why the code
  uses `rows[:min(len(rows), 10)]`. `min` is built in since Go 1.21.
- **`strings.Cut(s, "\n")`** splits at the first separator:
  `before, after, found`.
- **Runes:** `';'` (single quotes) is a `rune`, one Unicode character.
  `";"` (double quotes) is a `string`.
- **Package-level `var`s** like `columnAliases` and `importDateFormats` are
  set up once when the program starts. Treat them as read-only.
- **`hx-disabled-elt="find button"`** disables the button while the request
  runs, so a double click doesn't send twice.

### Try it yourself (optional)
1. Export a week from your calendar or write it in Excel, import it, then
   import the same file again and watch the "already saved" count.
2. Add a `"tiempo"` alias for hours in `columnAliases`, and a test line for it.
3. Add a check that refuses dates in the future (useful for the backfill).
   Where should it go: `parseImport` or `ImportEntries`? Why?
4. Read `TestImportEntries` and explain to yourself why the preview and the
   real import give the same numbers.

---

## Step 6 — The summary for your boss

**Files:** `summary.go` (new: the calculations), `summary_test.go` (new),
`store.go` (`EntriesBetween`), `handlers.go` (summary handlers),
`templates/summary.html` (new), `static/app.css` (number columns, print
styles), `templates/layout.html` (menu link)

### Use it
Open **Summary**. By default it covers the 1st of the month 3 months ago
until today, grouped by month. Choose dates and **Week** or **Month**, then
**Update**.
- **Overview:** total hours, and each person's hours and share.
- **Hours by month or week:** one row per period, one column per person.
  Periods with no hours are listed too, so gaps in the log are visible.
- **Hours by category:** the same, per category, biggest first.
- **Show the activities of each period:** adds the entries under each
  period, for a detailed report.
- **Print** (or Ctrl+P) hides the menu and the form. Choose "Save as PDF"
  in the print dialog to get a PDF to email.
- **Download CSV:** the entries in the range, in the same format the import
  reads, so it doubles as a backup.

The URL holds your choices (`/summary?from=2026-09-01&to=2026-11-30&by=week`),
so you can bookmark a report.

### Pure functions are easy to test
`buildSummary(entries, profiles, from, to, by)` doesn't use the database or
HTTP. Entries go in and a `Summary` comes out. So `TestBuildSummary` just
builds a few `Entry` values by hand and checks the numbers, with no database
and no server. When you can, put the "thinking" in pure functions and keep
the database and HTTP code thin around them.

### Working with dates
```go
d.Weekday()                  // time.Sunday (0) ... time.Saturday (6)
d.AddDate(0, 0, -3)          // 3 days earlier (years, months, days)
d.AddDate(0, 1, 0)           // next month
year, week := d.ISOWeek()    // ISO week number; weeks start on Monday
time.Date(2026, 12-3, 1, ...)  // month 9; and month 0 or -2 roll back into the previous year
a.After(b), a.Before(b), a.Equal(b)   // compare: don't use == on time.Time
to.Sub(from)                 // a time.Duration (to - from)
```
- **Monday-based weeks:** `(int(d.Weekday()) + 6) % 7` is "days since
  Monday". Sunday gives 6, so a Sunday belongs to the week that started six
  days earlier.
- **Careful with `AddDate(0, 1, 0)`** on the 31st: January 31 + 1 month =
  March 3, because Go rolls February 31 over. The code only adds months to
  the **1st** of a month, where that can't happen.
- **Don't use `time.Time` as a map key.** Two values for the same moment can
  differ inside (time zone, a hidden clock reading), so they'd be different
  keys. The code uses the date **text** (`"2026-09-01"`) as the key.

### Lined-up slices for tables
A table with one column per person is easiest to render when each row
holds a slice in the same order as the header:
```go
People: [Ana, Carlos, Humberto]
Row:    Hours: [4, 0, 1.5]
```
The template loops over `People` for the header and over `.Hours` for each
row, and the columns line up. `column[profileID]` (a map) says which
position belongs to whom while adding up.

### Pointers into slices
```go
p := &s.Periods[i]   // a pointer to the row INSIDE the slice
p.Total += e.Hours   // changes the real row
```
`row := s.Periods[i]` would give you a **copy**, and changes would be lost.
This is the step 2 lesson about copies again, this time with slice items.
`for _, row := range s.Periods` also gives copies.

### Sorting with a tie-breaker
```go
sort.Slice(s.Categories, func(i, j int) bool {
    if a.Total != b.Total {
        return a.Total > b.Total   // biggest first
    }
    return a.Name < b.Name         // same total: alphabetical
})
```
Without the tie-breaker, categories with equal hours could swap places
between page loads, which looks like a bug in a report.

### Plain GET forms
The summary form uses `method="get"` and no HTMX. The browser puts the
fields in the URL and loads the page. That's the right tool here, because
the result is a whole page you want to bookmark, print and share. HTMX
pays off for small changes inside a page, like steps 4 and 5.

### Print styles
```css
@media print {
  header, .no-print { display: none !important; }
}
```
CSS inside `@media print` only applies when printing. `window.print()` (the
Print button) opens the browser's print dialog.

### Try it yourself (optional)
1. Add a **Quarter** option to "Group by". Add a case to `periodStart`,
   `nextPeriod` and `periodLabel` (hint: `(month-1)/3*3 + 1` is the
   quarter's first month), and a test.
2. Add a "Person" filter to the summary, so you can print one team
   member's report.
3. Show the average hours per working day for each person. Count the
   weekdays in the range with a loop and `Weekday()`.
4. Change the default range to "the 6 months starting today", for the
   future-logging part of the request.

---

## Where to go from here

You've built a complete web app in Go: HTTP routing, HTML templates,
SQLite, forms, HTMX, file upload, CSV, transactions and tests. Some ideas
for further practice, roughly from easy to harder:

- **One-file program with `embed`:** add `//go:embed templates static` and
  `embed.FS` so `templates/` and `static/` are built into the program. Then
  `go build` gives one file that runs from any folder.
- **Build for another OS:** `GOOS=windows GOARCH=amd64 go build` makes a
  `worklog.exe` on Linux. Go cross-compiles with no extra tools.
- **Packages:** move `store.go` into its own `store/` package and see what
  has to become exported (capitalized).
- **`context.Context`:** use `db.QueryContext(r.Context(), ...)` so queries
  stop when the browser cancels a request.
- **Graceful shutdown:** use `http.Server` and `signal.NotifyContext` so
  Ctrl+C finishes running requests and closes the database cleanly.
- **Logging:** try `log/slog` for structured logs.
