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
