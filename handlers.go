// HTTP handlers.
//
// Step 4 adds HTMX. The idea: instead of reloading the whole page, a
// button sends a request and the server answers with a small piece of
// HTML (a "fragment"), which HTMX puts in place of part of the page.
// So most handlers here render a named piece of a template, not a page.
package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"html/template"
	"io"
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
		"hours":       formatHours,
		"hoursOrDash": hoursOrDash,
		"percent":     percent,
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

	mux.HandleFunc("GET /import", a.importPage)
	mux.HandleFunc("POST /import", a.importCSV)
	mux.HandleFunc("GET /import/example.csv", a.importExample)

	mux.HandleFunc("GET /summary", a.summaryPage)
	mux.HandleFunc("GET /summary/entries.csv", a.summaryCSV)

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

// ---------------------------------------------------------------------------
// Import (step 5)
// ---------------------------------------------------------------------------

// maxUploadBytes limits uploads to 5 MB, far more than 9 months of work.
// 5 << 20 is 5 * 2^20 (bit shifting), a common way to write megabytes.
const maxUploadBytes = 5 << 20

// importView is the data for the import page and its result section.
type importView struct {
	DateFormats []dateFormat
	DateLayout  string // the chosen format, kept between requests

	// Filled after the user submits:
	Problems []importProblem
	Preview  []ImportRow // the first rows, to show what was understood
	RowCount int
	Result   ImportResult
	Done     bool   // true = imported; false = only checked (preview)
	CSV      string // the text, sent back with "Confirm import"
}

func (a *app) importPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "import.html", importView{
		DateFormats: importDateFormats,
		DateLayout:  importDateFormats[0].Layout,
	})
}

// importCSV handles both buttons on the import page:
//   - "Check file" (confirm is empty): read, check and preview, save nothing
//   - "Confirm import" (confirm=1): the same, but really save
func (a *app) importCSV(w http.ResponseWriter, r *http.Request) {
	// MaxBytesReader stops reading if the client sends more than the limit,
	// so a huge upload can't fill the memory.
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)

	// File uploads use "multipart" encoding. The Confirm button sends a
	// normal form instead, which gives ErrNotMultipart; that's fine.
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		http.Error(w, "The upload is too big or broken (max 5 MB).", http.StatusBadRequest)
		return
	}

	view := importView{
		DateFormats: importDateFormats,
		DateLayout:  r.FormValue("date_format"),
	}
	if !validDateLayout(view.DateLayout) {
		http.Error(w, "unknown date format", http.StatusBadRequest)
		return
	}

	text, err := uploadedText(r)
	if err != nil {
		serverError(w, err)
		return
	}
	if strings.TrimSpace(text) == "" {
		view.Problems = []importProblem{{Message: "Choose a file or paste some rows first."}}
		a.render(w, http.StatusUnprocessableEntity, "import-result", view)
		return
	}

	rows, problems := parseImport(text, view.DateLayout)
	if len(problems) > 0 {
		view.Problems = problems
		a.render(w, http.StatusUnprocessableEntity, "import-result", view)
		return
	}

	confirm := r.FormValue("confirm") == "1"
	result, err := a.store.ImportEntries(rows, !confirm) // !confirm = dry run
	if err != nil {
		serverError(w, err)
		return
	}

	view.Result = result
	view.Done = confirm
	view.RowCount = len(rows)
	view.CSV = text
	// rows[:n] is a SLICE EXPRESSION: the first n items (Python: rows[:n]).
	// min() is built in since Go 1.21.
	view.Preview = rows[:min(len(rows), 10)]
	a.render(w, http.StatusOK, "import-result", view)
}

// uploadedText returns the uploaded file's text, or else the pasted text.
func uploadedText(r *http.Request) (string, error) {
	file, _, err := r.FormFile("file")
	if errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart) {
		return r.FormValue("csv"), nil // nothing uploaded: use the textarea
	}
	if err != nil {
		return "", err
	}
	defer file.Close()

	// io.ReadAll reads everything from an io.Reader. io.Reader is one of
	// Go's most used interfaces: files, network connections, strings and
	// uploads all have a Read method, so the same code works for all of them.
	data, err := io.ReadAll(file)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return r.FormValue("csv"), nil // an empty file was chosen
	}
	return string(data), nil // []byte -> string conversion
}

// importExample sends a small example CSV file to download.
func (a *app) importExample(w http.ResponseWriter, r *http.Request) {
	// Content-Disposition: attachment makes the browser download it
	// instead of showing it.
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="worklog-example.csv"`)

	// csv.Writer handles quoting for us: a description containing a comma
	// or a quote is written correctly.
	cw := csv.NewWriter(w)
	err := cw.WriteAll([][]string{
		{"date", "person", "hours", "category", "description"},
		{"2026-09-01", "Humberto", "1", "Meeting", "Sprint planning"},
		{"2026-09-01", "Humberto", "5.5", "Development", "Invoice export, part 1"},
		{"2026-09-02", "Ana", "2", "Support", `Customer call about "late invoices"`},
	})
	// WriteAll also flushes. If it fails, the response has already started,
	// so we can only log the problem.
	if err != nil {
		log.Printf("write example csv: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Summary (step 6)
// ---------------------------------------------------------------------------

// maxSummaryDays keeps the date range sensible (and the page fast).
const maxSummaryDays = 3 * 366

// summaryPage is the data for templates/summary.html.
type summaryPage struct {
	S       Summary
	From    string // the dates as typed in the form, "2006-01-02"
	To      string
	By      string
	Details bool
	Error   string
}

// summaryParams reads ?from=...&to=...&by=... from the URL.
// Missing values get defaults: from the 1st of the month 3 months ago,
// until today, grouped by month. problem is "" when everything is fine.
func summaryParams(r *http.Request) (from, to time.Time, by, problem string) {
	q := r.URL.Query()
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	// time.Date is fine with "month - 3" going below January: it rolls
	// back into the previous year by itself (month 0 = December before).
	from = time.Date(today.Year(), today.Month()-3, 1, 0, 0, 0, 0, time.UTC)
	to = today
	by = byMonth

	if v := q.Get("from"); v != "" {
		d, err := time.Parse(dateLayout, v)
		if err != nil {
			return from, to, by, "The start date isn't a valid date."
		}
		from = d
	}
	if v := q.Get("to"); v != "" {
		d, err := time.Parse(dateLayout, v)
		if err != nil {
			return from, to, by, "The end date isn't a valid date."
		}
		to = d
	}
	if v := q.Get("by"); v != "" {
		by = v
	}

	switch {
	case by != byWeek && by != byMonth:
		return from, to, byMonth, "Group by must be week or month."
	case from.After(to):
		return from, to, by, "The start date is after the end date."
	case to.Sub(from) > maxSummaryDays*24*time.Hour:
		// to.Sub(from) is a time.Duration (nanoseconds). Multiplying by
		// time.Hour turns our number of days into a Duration to compare.
		return from, to, by, "Choose a range of 3 years or less."
	}
	return from, to, by, ""
}

func (a *app) summaryPage(w http.ResponseWriter, r *http.Request) {
	from, to, by, problem := summaryParams(r)
	page := summaryPage{
		From:    from.Format(dateLayout),
		To:      to.Format(dateLayout),
		By:      by,
		Details: r.URL.Query().Get("details") == "1",
	}
	if problem != "" {
		page.Error = problem
		a.render(w, http.StatusBadRequest, "summary.html", page)
		return
	}

	entries, err := a.store.EntriesBetween(from, to)
	if err != nil {
		serverError(w, err)
		return
	}
	profiles, err := a.store.Profiles()
	if err != nil {
		serverError(w, err)
		return
	}

	page.S = buildSummary(entries, profiles, from, to, by)
	a.render(w, http.StatusOK, "summary.html", page)
}

// summaryCSV downloads the entries in the range, in the same format the
// import reads, so the file can also be used as a backup.
func (a *app) summaryCSV(w http.ResponseWriter, r *http.Request) {
	from, to, _, problem := summaryParams(r)
	if problem != "" {
		http.Error(w, problem, http.StatusBadRequest)
		return
	}
	entries, err := a.store.EntriesBetween(from, to)
	if err != nil {
		serverError(w, err)
		return
	}
	names, err := a.store.ProfileNames()
	if err != nil {
		serverError(w, err)
		return
	}

	// Build all the rows first; only start sending once nothing can fail.
	records := [][]string{{"date", "person", "hours", "category", "description"}}
	for _, e := range entries {
		records = append(records, []string{
			e.Date.Format(dateLayout),
			names[e.ProfileID],
			formatHours(e.Hours),
			e.Category,
			e.Description,
		})
	}

	filename := fmt.Sprintf("worklog-%s-to-%s.csv", from.Format(dateLayout), to.Format(dateLayout))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	if err := csv.NewWriter(w).WriteAll(records); err != nil {
		log.Printf("write summary csv: %v", err)
	}
}

// hoursOrDash shows empty cells as "–" so the numbers stand out.
func hoursOrDash(h float64) string {
	if h == 0 {
		return "–"
	}
	return formatHours(h)
}

// percent shows part as a percentage of total: percent(3, 12) = "25%".
func percent(part, total float64) string {
	if total == 0 {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", part/total*100) // %% prints a literal %
}
