// HTTP handlers.
//
// Step 4 adds HTMX. The idea: instead of reloading the whole page, a
// button sends a request and the server answers with a small piece of
// HTML (a "fragment"), which HTMX puts in place of part of the page.
// So most handlers here render a named piece of a template, not a page.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// app holds everything the handlers need.
type app struct {
	store *Store
	tmpl  *template.Template
}

// newApp loads the templates and builds the app.
// It's separate from main() so the tests can create an app too.
func newApp(store *Store, templateGlob string) (*app, error) {
	// A FuncMap adds our own functions to templates: {{hours .Hours}}.
	funcs := template.FuncMap{
		"hours": formatHours,
	}
	tmpl, err := template.New("").Funcs(funcs).ParseGlob(templateGlob)
	if err != nil {
		return nil, fmt.Errorf("load templates: %w", err)
	}
	return &app{store: store, tmpl: tmpl}, nil
}

// routes says which handler answers which URL.
//
// http.NewServeMux creates our own router instead of using the global
// default one (http.HandleFunc), which keeps tests independent from each
// other. It's the usual style in real Go apps.
//
// The verbs: GET reads, POST creates, PUT updates, DELETE deletes.
// Plain HTML forms can only send GET and POST; HTMX can send all four.
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()

	// Serve the files in ./static (htmx, CSS) at /static/...
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	mux.HandleFunc("GET /{$}", a.home)

	mux.HandleFunc("GET /entries", a.entryTable)
	mux.HandleFunc("POST /entries", a.createEntry)
	mux.HandleFunc("GET /entries/{id}/edit", a.editEntry)
	mux.HandleFunc("PUT /entries/{id}", a.updateEntry)
	mux.HandleFunc("DELETE /entries/{id}", a.deleteEntry)

	mux.HandleFunc("GET /profiles", a.profilesPage)
	mux.HandleFunc("POST /profiles", a.createProfile)
	mux.HandleFunc("PUT /profiles/{id}", a.renameProfile)
	mux.HandleFunc("DELETE /profiles/{id}", a.deleteProfile)

	return mux
}

// ---------------------------------------------------------------------------
// Data for the templates
// ---------------------------------------------------------------------------

// entryRow is one row of the table.
//
// "Entry" without a field name is EMBEDDING: entryRow gets all of Entry's
// fields as if they were its own, so templates can write {{.Hours}} instead
// of {{.Entry.Hours}}. It's a bit like inheriting from a class, but Go
// calls it composition: an entryRow HAS an Entry inside it.
type entryRow struct {
	Entry
	ProfileName string
	Filter      int // which person the page is filtered to, 0 = everyone
}

// tableView is the data for the "entry-table" template.
type tableView struct {
	Rows       []entryRow
	Filter     int
	TotalHours float64
	OOB        bool // true = send it as an "out of band" swap (see createEntry)
}

// formView is the data for the "entry-form" and "entry-edit-row" templates.
type formView struct {
	ID         int // 0 for a new entry
	Form       entryForm
	Profiles   []Profile
	Categories []string
	Filter     int
}

// indexPage is the data for the whole entries page.
type indexPage struct {
	Profiles []Profile
	Filter   int
	Form     formView
	Table    tableView
}

// profileRow is one person on the People page, with their entry count.
type profileRow struct {
	Profile
	Entries int
}

// profilesView is the data for the "profiles-section" template.
type profilesView struct {
	Profiles []profileRow
	NewName  string // keeps what was typed in "Add person" if it failed
	Error    string
}

// loadTable reads the entries (for one person or everyone) for the table.
func (a *app) loadTable(filter int) (tableView, error) {
	entries, err := a.store.Entries(filter)
	if err != nil {
		return tableView{}, err
	}
	names, err := a.store.ProfileNames()
	if err != nil {
		return tableView{}, err
	}

	// make([]T, 0, n) = an empty slice with room for n items, so append
	// doesn't have to grow it again and again. Just an optimisation.
	rows := make([]entryRow, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, entryRow{Entry: e, ProfileName: names[e.ProfileID], Filter: filter})
	}
	return tableView{Rows: rows, Filter: filter, TotalHours: TotalHours(entries)}, nil
}

// loadForm gets the extra data a form needs (the people and categories).
func (a *app) loadForm(id int, form entryForm, filter int) (formView, error) {
	profiles, err := a.store.Profiles()
	if err != nil {
		return formView{}, err
	}
	categories, err := a.store.Categories()
	if err != nil {
		return formView{}, err
	}
	return formView{ID: id, Form: form, Profiles: profiles, Categories: categories, Filter: filter}, nil
}

// loadProfiles gets the data for the People section.
func (a *app) loadProfiles() (profilesView, error) {
	profiles, err := a.store.Profiles()
	if err != nil {
		return profilesView{}, err
	}
	counts, err := a.store.EntryCounts()
	if err != nil {
		return profilesView{}, err
	}
	rows := make([]profileRow, 0, len(profiles))
	for _, p := range profiles {
		rows = append(rows, profileRow{Profile: p, Entries: counts[p.ID]})
	}
	return profilesView{Profiles: rows}, nil
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

// render runs a template into a buffer first and only then sends it. If
// the template fails halfway, the user gets a clean error instead of half
// a page.
func (a *app) render(w http.ResponseWriter, status int, name string, data any) {
	var buf bytes.Buffer
	if err := a.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// serverError logs the real problem for you and shows a generic message
// (never show raw database errors in a web page).
func serverError(w http.ResponseWriter, err error) {
	log.Printf("ERROR: %v", err)
	http.Error(w, "Something went wrong, check the server log.", http.StatusInternalServerError)
}

// filterParam reads ?profile=N (0 if missing). On a bad value it answers
// 400 itself and returns ok=false, so the handler just needs to return.
func filterParam(w http.ResponseWriter, r *http.Request) (filter int, ok bool) {
	// Named results: filter and ok are variables that already exist, and
	// a bare "return" would return them. Here they mostly document what
	// the two values mean.
	param := r.URL.Query().Get("profile")
	if param == "" {
		return 0, true
	}
	id, err := strconv.Atoi(param)
	if err != nil {
		http.Error(w, "profile must be a number", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

// pathID reads the {id} part of URLs like /entries/{id}.
func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "id must be a number", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

// ---------------------------------------------------------------------------
// Entries
// ---------------------------------------------------------------------------

// home shows the full entries page: filter links, add form and table.
func (a *app) home(w http.ResponseWriter, r *http.Request) {
	filter, ok := filterParam(w, r)
	if !ok {
		return
	}

	table, err := a.loadTable(filter)
	if err != nil {
		serverError(w, err)
		return
	}
	// A new form starts with today's date and, if the page is filtered to
	// one person, that person already chosen.
	blank := entryForm{Date: time.Now().Format(dateLayout), ProfileID: filter}
	form, err := a.loadForm(0, blank, filter)
	if err != nil {
		serverError(w, err)
		return
	}

	a.render(w, http.StatusOK, "index.html", indexPage{
		Profiles: form.Profiles,
		Filter:   filter,
		Form:     form,
		Table:    table,
	})
}

// entryTable returns just the table (used by the Cancel button).
func (a *app) entryTable(w http.ResponseWriter, r *http.Request) {
	filter, ok := filterParam(w, r)
	if !ok {
		return
	}
	table, err := a.loadTable(filter)
	if err != nil {
		serverError(w, err)
		return
	}
	a.render(w, http.StatusOK, "entry-table", table)
}

// createEntry handles the "Add entry" form.
//
// The form replaces itself (hx-swap="outerHTML"), so we always answer with
// a form:
//   - if something is wrong: the same form with the user's input and the
//     error messages, and status 422 ("Unprocessable Entity")
//   - if it worked: a fresh form, PLUS the updated table marked as
//     hx-swap-oob ("out of band"), which tells HTMX "also swap this into
//     the element with the same id somewhere else on the page"
func (a *app) createEntry(w http.ResponseWriter, r *http.Request) {
	filter, ok := filterParam(w, r)
	if !ok {
		return
	}
	names, err := a.store.ProfileNames()
	if err != nil {
		serverError(w, err)
		return
	}

	form := readEntryForm(r)
	entry, valid := form.validate(names)
	if !valid {
		view, err := a.loadForm(0, form, filter)
		if err != nil {
			serverError(w, err)
			return
		}
		a.render(w, http.StatusUnprocessableEntity, "entry-form", view)
		return
	}

	if _, err := a.store.AddEntry(entry); err != nil {
		serverError(w, err)
		return
	}

	// The next form keeps the date, person and category, and clears hours
	// and description. That makes logging several things from the same day
	// quick, which helps a lot with the 3-month backfill.
	next := entryForm{Date: form.Date, ProfileID: form.ProfileID, Category: form.Category}
	view, err := a.loadForm(0, next, filter)
	if err != nil {
		serverError(w, err)
		return
	}
	table, err := a.loadTable(filter)
	if err != nil {
		serverError(w, err)
		return
	}
	table.OOB = true

	// An anonymous struct: a one-off struct type with no name, handy for
	// passing two things to one template.
	a.render(w, http.StatusOK, "entry-created", struct {
		Form  formView
		Table tableView
	}{view, table})
}

// editEntry turns a table row into a row of inputs.
func (a *app) editEntry(w http.ResponseWriter, r *http.Request) {
	filter, ok := filterParam(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	entry, err := a.store.GetEntry(id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	view, err := a.loadForm(id, entryFormFrom(entry), filter)
	if err != nil {
		serverError(w, err)
		return
	}
	a.render(w, http.StatusOK, "entry-edit-row", view)
}

// updateEntry saves an edited row and returns the refreshed table.
func (a *app) updateEntry(w http.ResponseWriter, r *http.Request) {
	filter, ok := filterParam(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	names, err := a.store.ProfileNames()
	if err != nil {
		serverError(w, err)
		return
	}

	form := readEntryForm(r)
	entry, valid := form.validate(names)
	if !valid {
		view, err := a.loadForm(id, form, filter)
		if err != nil {
			serverError(w, err)
			return
		}
		// The Save button targets the whole table, but on an error we only
		// want to redraw this one row with the messages in it. These
		// response headers tell HTMX to change its target and swap style.
		w.Header().Set("HX-Retarget", fmt.Sprintf("#entry-row-%d", id))
		w.Header().Set("HX-Reswap", "outerHTML")
		a.render(w, http.StatusUnprocessableEntity, "entry-edit-row", view)
		return
	}

	entry.ID = id
	err = a.store.UpdateEntry(entry)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	a.entryTable(w, r)
}

// deleteEntry deletes an entry and returns the refreshed table.
func (a *app) deleteEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	// If it was already deleted (ErrNotFound), that's fine: the goal was
	// for it to be gone, and it is. Any other error is a real problem.
	if err := a.store.DeleteEntry(id); err != nil && !errors.Is(err, ErrNotFound) {
		serverError(w, err)
		return
	}
	a.entryTable(w, r)
}

// ---------------------------------------------------------------------------
// Profiles (the People page)
// ---------------------------------------------------------------------------

func (a *app) profilesPage(w http.ResponseWriter, r *http.Request) {
	view, err := a.loadProfiles()
	if err != nil {
		serverError(w, err)
		return
	}
	a.render(w, http.StatusOK, "profiles.html", view)
}

// renderProfiles redraws the People section, with an error message if
// there is one. An error means status 422, so HTMX knows it "failed"
// (we tell HTMX to swap 422 answers anyway; see layout.html).
func (a *app) renderProfiles(w http.ResponseWriter, newName, errMsg string) {
	view, err := a.loadProfiles()
	if err != nil {
		serverError(w, err)
		return
	}
	view.NewName = newName
	view.Error = errMsg

	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	a.render(w, status, "profiles-section", view)
}

func (a *app) createProfile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		a.renderProfiles(w, "", "Enter a name.")
		return
	}
	_, err := a.store.AddProfile(name)
	if errors.Is(err, ErrDuplicateName) {
		a.renderProfiles(w, name, fmt.Sprintf("There is already someone called %q.", name))
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	a.renderProfiles(w, "", "")
}

func (a *app) renameProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		a.renderProfiles(w, "", "A name can't be empty.")
		return
	}

	err := a.store.RenameProfile(id, name)
	// A switch on conditions keeps several error cases tidy.
	switch {
	case errors.Is(err, ErrDuplicateName):
		a.renderProfiles(w, "", fmt.Sprintf("There is already someone called %q.", name))
	case errors.Is(err, ErrNotFound):
		a.renderProfiles(w, "", "That person no longer exists.")
	case err != nil:
		serverError(w, err)
	default:
		a.renderProfiles(w, "", "")
	}
}

func (a *app) deleteProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	err := a.store.DeleteProfile(id)
	switch {
	case errors.Is(err, ErrProfileHasEntries):
		a.renderProfiles(w, "", "This person still has entries. Delete their entries first, so no logged work is lost.")
	case errors.Is(err, ErrNotFound):
		a.renderProfiles(w, "", "") // already gone
	case err != nil:
		serverError(w, err)
	default:
		a.renderProfiles(w, "", "")
	}
}
