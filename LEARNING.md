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
