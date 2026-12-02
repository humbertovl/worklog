// Step 1: a minimal web server.
//
// Every Go file starts by saying which package it belongs to.
// "package main" is special: it means "this is a program you can run",
// and Go will look for a function called main() as the starting point.
// (Python comparison: like the code under `if __name__ == "__main__":`.)
package main

// import lists the packages we use. These are all from Go's standard
// library, so nothing needs to be downloaded.
import (
	"fmt"      // formatted printing, like Python's print() / f-strings
	"log"      // printing messages with timestamps, and stopping on fatal errors
	"net/http" // the built-in web server
)

// main is where the program starts.
func main() {
	// := declares a new variable AND assigns it in one go.
	// Go infers the type (here: string), just like Python does.
	// After this line, addr can only ever hold a string.
	addr := ":8080"

	// Register "routes": which function handles which URL.
	// Since Go 1.22 you can put the HTTP method in the pattern ("GET /").
	// Note: "/" alone matches EVERY path, so we use "/{$}" to mean
	// "exactly the root page and nothing else".
	http.HandleFunc("GET /{$}", homeHandler)
	http.HandleFunc("GET /hello/{name}", helloHandler)

	log.Printf("Worklog running at http://localhost%s", addr)

	// ListenAndServe blocks (runs forever) until something goes wrong.
	// If it returns, it returns an error, and log.Fatal prints it and exits.
	log.Fatal(http.ListenAndServe(addr, nil))
}

// homeHandler answers requests to "/".
//
// Every HTTP handler in Go has this exact signature:
//   - w is where we WRITE the response (what the browser receives)
//   - r is the REQUEST the browser sent (URL, form data, headers...)
//
// Types come AFTER the names in Go: "w http.ResponseWriter" means
// "a parameter called w of type http.ResponseWriter".
// The * in *http.Request means "a pointer to" a Request; for now just
// read it as "the request" (pointers are explained in LEARNING.md).
func homeHandler(w http.ResponseWriter, r *http.Request) {
	// Fprintln = "print a line into w" (F = to a writer/file).
	fmt.Fprintln(w, "Hello from your worklog app!")
	fmt.Fprintln(w, "Try visiting /hello/YourName")
}

// helloHandler shows how to read a value from the URL.
// For the URL /hello/Humberto, r.PathValue("name") returns "Humberto".
func helloHandler(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	// Fprintf works like Python's "Hello, %s!" % name
	// %s = string, %d = integer, %v = "any value, default format".
	fmt.Fprintf(w, "Hello, %s! Ready to log some work?\n", name)
}
