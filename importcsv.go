// Step 5: reading a CSV file (or cells pasted from Excel) into entries.
//
// This file only READS and CHECKS. Saving happens in store.go
// (ImportEntries), so that the same rows can be previewed first and
// saved only when you confirm.
package main

import (
	"encoding/csv" // the standard library's CSV reader, like Python's csv module
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ImportRow is one valid line from the file. The person is still a NAME
// here; the store turns names into profile IDs (creating new people if
// needed).
type ImportRow struct {
	Line        int // line number in the file, for messages
	Person      string
	Date        time.Time
	Hours       float64
	Category    string
	Description string
}

// importProblem is something wrong with one line of the file.
type importProblem struct {
	Line    int // 0 = about the whole file
	Message string
}

// dateFormat is one of the date styles the import accepts.
type dateFormat struct {
	Layout string // Go layout; "2" and "1" accept 1 or 2 digits (3 or 03)
	Label  string // what the user sees
}

// importDateFormats are the choices in the import form. Excel writes dates
// in the style of your computer's regional settings, which is why you get
// to choose.
var importDateFormats = []dateFormat{
	{Layout: "2006-1-2", Label: "YYYY-MM-DD (2026-11-28)"},
	{Layout: "2/1/2006", Label: "DD/MM/YYYY (28/11/2026)"},
	{Layout: "1/2/2006", Label: "MM/DD/YYYY (11/28/2026)"},
}

// validDateLayout reports whether layout is one of importDateFormats.
// (Never use a layout that came from the browser without checking it.)
func validDateLayout(layout string) bool {
	for _, f := range importDateFormats {
		if f.Layout == layout {
			return true
		}
	}
	return false
}

// columnAliases maps the header names we understand to our column names.
// Matching is case-insensitive, and Spanish names work too.
var columnAliases = map[string]string{
	"date": "date", "day": "date", "fecha": "date", "día": "date", "dia": "date",
	"person": "person", "name": "person", "profile": "person", "persona": "person", "nombre": "person",
	"hours": "hours", "hour": "hours", "duration": "hours", "horas": "hours",
	"category": "category", "project": "category", "categoría": "category", "categoria": "category", "proyecto": "category",
	"description": "description", "activity": "description", "descripción": "description", "descripcion": "description", "actividad": "description",
}

// requiredColumns must be in the header. "category" is optional.
var requiredColumns = []string{"date", "person", "hours", "description"}

// maxProblems stops the list of problems from getting huge when, say,
// the wrong date format was chosen and every line fails.
const maxProblems = 50

// parseImport reads CSV text and returns the valid rows and the problems.
// If problems is not empty, nothing should be imported.
func parseImport(text, dateLayout string) ([]ImportRow, []importProblem) {
	// Excel often starts UTF-8 files with an invisible "byte order mark"
	// (\uFEFF). Left in, the first header would be "\uFEFFdate" and not match.
	text = strings.TrimPrefix(text, "\uFEFF")

	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = detectDelimiter(text) // a rune: one character, like ';'
	reader.FieldsPerRecord = -1          // don't fail if a line has more or fewer fields
	reader.TrimLeadingSpace = true

	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, []importProblem{{Message: "The file is empty."}}
	}
	if err != nil {
		return nil, []importProblem{{Line: 1, Message: describeCSVError(err)}}
	}

	columns, problems := mapColumns(header)
	if len(problems) > 0 {
		return nil, problems
	}

	// get returns the value of a column in this record, or "" if the line
	// is too short. A closure: it can use `columns` from the outer function.
	get := func(record []string, column string) string {
		i, ok := columns[column]
		if !ok || i >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[i])
	}

	var rows []ImportRow
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break // end of file: the normal way out of this loop
		}
		if err != nil {
			problems = append(problems, importProblem{Message: describeCSVError(err)})
			break // after a broken quote the rest can't be trusted
		}
		line, _ := reader.FieldPos(0)

		if isBlank(record) {
			continue // Excel likes to add empty ";;;;" lines at the end
		}

		row := ImportRow{
			Line:        line,
			Person:      get(record, "person"),
			Category:    get(record, "category"),
			Description: get(record, "description"),
		}
		// addProblem is a small helper so each check stays one line.
		addProblem := func(msg string) {
			problems = append(problems, importProblem{Line: line, Message: msg})
		}

		if row.Person == "" {
			addProblem("Person is empty.")
		}

		rawDate := get(record, "date")
		if d, err := time.Parse(dateLayout, rawDate); err != nil {
			addProblem(fmt.Sprintf("Date %q doesn't match the chosen date format.", rawDate))
		} else {
			row.Date = d
		}

		if h, problem := parseHours(get(record, "hours")); problem != "" {
			addProblem(problem)
		} else {
			row.Hours = h
		}

		if row.Description == "" {
			addProblem("Description is empty.")
		}

		rows = append(rows, row)

		if len(problems) >= maxProblems {
			problems = append(problems, importProblem{Message: "Too many problems; stopped checking here."})
			break
		}
	}

	if len(problems) == 0 && len(rows) == 0 {
		problems = append(problems, importProblem{Message: "The file has a header but no entries."})
	}
	return rows, problems
}

// mapColumns finds which position each of our columns is at, from the
// header line. For "Fecha;Persona;Horas;Descripción" it returns
// {"date": 0, "person": 1, "hours": 2, "description": 3}.
func mapColumns(header []string) (map[string]int, []importProblem) {
	columns := make(map[string]int)
	for i, name := range header {
		column, ok := columnAliases[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			continue // unknown columns are ignored
		}
		if _, seen := columns[column]; !seen { // first match wins
			columns[column] = i
		}
	}

	var problems []importProblem
	for _, required := range requiredColumns {
		if _, ok := columns[required]; !ok {
			problems = append(problems, importProblem{
				Line:    1,
				Message: fmt.Sprintf("Missing column %q. The first line must name the columns: date, person, hours, category, description.", required),
			})
		}
	}
	return columns, problems
}

// detectDelimiter guesses the separator from the first line:
//   - tab: cells copied from Excel and pasted
//   - ';': CSV saved by Excel in countries that use a decimal comma
//   - ',': everywhere else
func detectDelimiter(text string) rune {
	firstLine, _, _ := strings.Cut(text, "\n") // Cut splits at the first "\n"
	best, bestCount := ',', 0
	for _, d := range []rune{'\t', ';', ','} {
		if n := strings.Count(firstLine, string(d)); n > bestCount {
			best, bestCount = d, n
		}
	}
	return best
}

// isBlank reports whether every field is empty.
func isBlank(record []string) bool {
	for _, field := range record {
		if strings.TrimSpace(field) != "" {
			return false
		}
	}
	return true
}

// describeCSVError turns an error from the csv package into a message.
//
// errors.As is the partner of errors.Is: instead of asking "is it this
// exact error?", it asks "is it this TYPE of error?" and, if so, fills in
// parseErr so we can read its fields (here, the line number).
// Python equivalent: `except csv.Error as parse_err:`
func describeCSVError(err error) string {
	var parseErr *csv.ParseError
	if errors.As(err, &parseErr) {
		return fmt.Sprintf("Line %d isn't valid CSV (%v). Check for a stray quote character.", parseErr.Line, parseErr.Err)
	}
	return err.Error()
}
