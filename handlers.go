// HTTP handlers that render HTML templates.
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

// serverError logs the real problem for you, and shows the user a generic
// message (never show raw database errors in a web page).
func serverError(w http.ResponseWriter, err error) {
	log.Printf("ERROR: %v", err)
	http.Error(w, "Something went wrong, check the server log.", http.StatusInternalServerError)
}

// home shows the list of entries, optionally for one profile: /?profile=2
func (a *app) home(w http.ResponseWriter, r *http.Request) {
	selected := 0
	if param := r.URL.Query().Get("profile"); param != "" {
		id, err := strconv.Atoi(param)
		if err != nil {
			http.Error(w, "profile must be a number", http.StatusBadRequest)
			return
		}
		selected = id
	}

	// Step 3: each store call can now fail, so each one gets an
	// `if err != nil` check. This is the most common shape of Go code.
	entries, err := a.store.Entries(selected)
	if err != nil {
		serverError(w, err)
		return
	}
	profiles, err := a.store.Profiles()
	if err != nil {
		serverError(w, err)
		return
	}
	names, err := a.store.ProfileNames()
	if err != nil {
		serverError(w, err)
		return
	}

	data := indexPage{
		Profiles:        profiles,
		ProfileNames:    names,
		Entries:         entries,
		SelectedProfile: selected,
		TotalHours:      TotalHours(entries),
	}

	if err := a.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("render index: %v", err)
	}
}
