// Step 2: HTTP handlers that render HTML templates.
package main

import (
	"html/template"
	"log"
	"net/http"
	"strconv"
)

// app holds everything the handlers need. Making the handlers methods
// on app means they can use a.store and a.tmpl without global variables.
type app struct {
	store *Store
	tmpl  *template.Template
}

// indexPage is the data we hand to templates/index.html.
// Inside the template, {{.Entries}} refers to the Entries field, etc.
type indexPage struct {
	Profiles        []Profile
	ProfileNames    map[int]string
	Entries         []Entry
	SelectedProfile int // 0 = everyone
	TotalHours      float64
}

// home shows the list of entries, optionally for one profile: /?profile=2
func (a *app) home(w http.ResponseWriter, r *http.Request) {
	// Read the ?profile=... query parameter. If it's missing, Get returns
	// "" (the zero value for strings), not an error.
	selected := 0
	if param := r.URL.Query().Get("profile"); param != "" {
		// strconv.Atoi = "ASCII to integer", like Python's int("2").
		// It returns TWO values: the number and an error. This is the
		// standard Go way to handle things that can fail.
		id, err := strconv.Atoi(param)
		if err != nil {
			http.Error(w, "profile must be a number", http.StatusBadRequest)
			return // stop here; don't render the page
		}
		selected = id
	}

	entries := a.store.Entries(selected)

	data := indexPage{
		Profiles:        a.store.Profiles(),
		ProfileNames:    a.store.ProfileNames(),
		Entries:         entries,
		SelectedProfile: selected,
		TotalHours:      TotalHours(entries),
	}

	// Fill the template with data and write the HTML to the browser.
	// Note the "if init; condition" form: err only exists inside this if.
	if err := a.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("render index: %v", err)
	}
}
