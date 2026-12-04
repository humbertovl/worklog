// Step 4: reading and checking the entry form.
//
// What the browser sends is always TEXT ("1.5", "2026-11-28", "3"), and it
// can be wrong or empty. So the form is read into a struct of strings
// first, then validate() turns it into a real Entry or collects error
// messages to show next to the form.
package main

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// entryForm holds what the user typed, exactly as typed, so that if
// something is wrong we can show the form again with their input still in
// it (nobody likes retyping a long description).
type entryForm struct {
	Date        string
	ProfileID   int
	Hours       string
	Category    string
	Description string
	Errors      []string // messages to show the user; empty = no problems
}

// readEntryForm pulls the fields out of a submitted form.
// r.FormValue works for both POST and PUT bodies (and ?query=values).
func readEntryForm(r *http.Request) entryForm {
	// Atoi fails on "" or "abc" and returns 0. We ignore the error on
	// purpose (with _) because validate() rejects profile 0 anyway.
	profileID, _ := strconv.Atoi(r.FormValue("profile_id"))

	return entryForm{
		Date:        strings.TrimSpace(r.FormValue("date")),
		ProfileID:   profileID,
		Hours:       strings.TrimSpace(r.FormValue("hours")),
		Category:    strings.TrimSpace(r.FormValue("category")),
		Description: strings.TrimSpace(r.FormValue("description")),
	}
}

// entryFormFrom fills a form from an existing entry (for the Edit button).
func entryFormFrom(e Entry) entryForm {
	return entryForm{
		Date:        e.Date.Format(dateLayout),
		ProfileID:   e.ProfileID,
		Hours:       formatHours(e.Hours),
		Category:    e.Category,
		Description: e.Description,
	}
}

// validate checks the form. If everything is fine it returns the Entry
// and true. Otherwise it fills f.Errors and returns false.
//
// It has a POINTER receiver (*entryForm) because it changes f.Errors;
// remember step 2: without the *, it would change a copy.
//
// profileNames is used to check that the chosen person really exists.
func (f *entryForm) validate(profileNames map[int]string) (Entry, bool) {
	e := Entry{
		ProfileID:   f.ProfileID,
		Category:    f.Category,
		Description: f.Description,
	}

	// The "comma ok" idiom: looking up a map key returns the value AND a
	// bool that says whether the key was there. Python: `if id in names`.
	if _, ok := profileNames[f.ProfileID]; !ok {
		f.Errors = append(f.Errors, "Choose a person.")
	}

	date, err := time.Parse(dateLayout, f.Date)
	if err != nil {
		f.Errors = append(f.Errors, "Enter a valid date.")
	}
	e.Date = date

	hours, problem := parseHours(f.Hours)
	if problem != "" {
		f.Errors = append(f.Errors, problem)
	}
	e.Hours = hours

	if f.Description == "" {
		f.Errors = append(f.Errors, "Describe what you did.")
	}

	return e, len(f.Errors) == 0
}

// parseHours turns text like "1.5" or "1,5" into a number of hours.
// It returns a message for the user if the text isn't valid, or "" if it is.
// Step 5 moved this out of validate() so the CSV import can use it too.
func parseHours(s string) (float64, string) {
	// Accept "1,5" as well as "1.5", for keyboards that use a decimal comma.
	hours, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
	// A switch with no value works like a chain of if / else if.
	switch {
	case err != nil:
		return 0, "Hours must be a number, like 1.5."
	// Written as !(a && b) on purpose: ParseFloat also accepts "NaN", and
	// every comparison with NaN is false, so "hours <= 0 || hours > 24"
	// would let NaN through. This way, NaN fails the check.
	case !(hours > 0 && hours <= 24):
		return 0, "Hours must be more than 0 and at most 24."
	}
	return hours, ""
}

// formatHours shows 1.5 as "1.5" and 2 as "2" (not "2.000000").
// Rounding to 2 decimals hides float noise like 0.1+0.2 = 0.30000000000000004.
func formatHours(h float64) string {
	return strconv.FormatFloat(math.Round(h*100)/100, 'f', -1, 64)
}
