// Step 2: the program's entry point.
//
// Every Go file starts by saying which package it belongs to.
// "package main" is special: it means "this is a program you can run",
// and Go will look for a function called main() as the starting point.
// (Python comparison: like the code under `if __name__ == "__main__":`.)
//
// The other files (models.go, handlers.go) are also "package main", so
// everything they define can be used here directly.
package main

import (
	"html/template"
	"log"
	"net/http"
)

func main() {
	addr := ":8080"

	// Build the in-memory store and fill it with example data.
	store := NewStore()
	seedSampleData(store)

	// Load the HTML templates from the templates/ folder.
	// template.Must stops the program right away if a template has a
	// syntax error, which is better than finding out on the first request.
	tmpl := template.Must(template.ParseGlob("templates/*.html"))

	// &app{...} creates an app and gives us a pointer to it.
	a := &app{store: store, tmpl: tmpl}

	// a.home is a "method value": the home method already bound to a,
	// so the handler can use a.store and a.tmpl.
	http.HandleFunc("GET /{$}", a.home)

	log.Printf("Worklog running at http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
