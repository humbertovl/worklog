// The program's entry point.
//
// "package main" + func main() = a program you can run.
// The other files (models.go, store.go, handlers.go, seed.go) are also
// "package main", so everything they define can be used here directly.
package main

import (
	"flag" // command-line options, like Python's argparse
	"html/template"
	"log"
	"net/http"
)

func main() {
	// Command-line flags. Each returns a POINTER (*string, *bool) that
	// gets its value when flag.Parse() runs. Use them as *dbPath, *seed.
	// Try: go run . -help
	dbPath := flag.String("db", "worklog.db", "path to the SQLite database file")
	addr := flag.String("addr", ":8080", "address to listen on")
	seed := flag.Bool("seed", false, "add sample data if the database is empty")
	flag.Parse()

	store, err := OpenStore(*dbPath)
	if err != nil {
		log.Fatal(err) // prints the error and exits the program
	}
	// defer = "run this when main() returns". A good habit for anything
	// you open. (log.Fatal exits right away and skips deferred calls,
	// which is fine here: the OS cleans up when the program exits.)
	defer store.Close()

	if *seed {
		if err := seedSampleData(store); err != nil {
			log.Fatal(err)
		}
	}

	// template.Must stops the program right away if a template has a
	// syntax error, which is better than finding out on the first request.
	tmpl := template.Must(template.ParseGlob("templates/*.html"))

	a := &app{store: store, tmpl: tmpl}

	http.HandleFunc("GET /{$}", a.home)

	log.Printf("Worklog running at http://localhost%s (database: %s)", *addr, *dbPath)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
