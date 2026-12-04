package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestParseImport(t *testing.T) {
	t.Run("comma separated, ISO dates", func(t *testing.T) {
		text := "date,person,hours,category,description\n" +
			"2026-09-01,Ana,1.5,Meeting,Planning\n" +
			"2026-9-2,Luis,2,,\"Review, with a comma\"\n"
		rows, problems := parseImport(text, "2006-1-2")
		if len(problems) > 0 {
			t.Fatalf("unexpected problems: %+v", problems)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d rows, want 2", len(rows))
		}
		if rows[1].Description != "Review, with a comma" || rows[1].Line != 3 || rows[1].Date.Day() != 2 {
			t.Errorf("row 2 = %+v", rows[1])
		}
	})

	t.Run("Excel in Spanish: BOM, semicolons, decimal comma, DD/MM/YYYY", func(t *testing.T) {
		text := "\uFEFFFecha;Persona;Horas;Categoría;Descripción\r\n" +
			"28/11/2026;Ana;1,5;Soporte;Llamada con cliente\r\n" +
			";;;;\r\n" + // blank line Excel adds
			"3/12/2026;Ana;2;;Documentación\r\n"
		rows, problems := parseImport(text, "2/1/2006")
		if len(problems) > 0 {
			t.Fatalf("unexpected problems: %+v", problems)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d rows, want 2", len(rows))
		}
		r := rows[0]
		if r.Hours != 1.5 || r.Category != "Soporte" || r.Date.Format(dateLayout) != "2026-11-28" {
			t.Errorf("row 1 = %+v", r)
		}
		if got := rows[1].Date.Format(dateLayout); got != "2026-12-03" {
			t.Errorf("row 2 date = %s, want 2026-12-03", got)
		}
	})

	t.Run("pasted from Excel (tabs), columns in another order", func(t *testing.T) {
		text := "Description\tHours\tPerson\tDate\nStandup\t0.25\tAna\t2026-10-01\n"
		rows, problems := parseImport(text, "2006-1-2")
		if len(problems) > 0 || len(rows) != 1 || rows[0].Person != "Ana" || rows[0].Hours != 0.25 {
			t.Fatalf("rows %+v, problems %+v", rows, problems)
		}
	})

	t.Run("problems are reported with line numbers", func(t *testing.T) {
		text := "date,person,hours,description\n" +
			"2026-09-01,Ana,1,ok\n" +
			"01/09/2026,Ana,1,wrong date format\n" +
			"2026-09-03,,99,\n"
		_, problems := parseImport(text, "2006-1-2")
		want := map[int][]string{
			3: {"doesn't match the chosen date format"},
			4: {"Person is empty", "at most 24", "Description is empty"},
		}
		got := make(map[int]string)
		for _, p := range problems {
			got[p.Line] += p.Message + " | "
		}
		for line, messages := range want {
			for _, m := range messages {
				if !strings.Contains(got[line], m) {
					t.Errorf("line %d: want a problem containing %q, got %q", line, m, got[line])
				}
			}
		}
	})

	t.Run("missing column", func(t *testing.T) {
		_, problems := parseImport("date,person,description\n2026-09-01,Ana,x\n", "2006-1-2")
		if len(problems) != 1 || !strings.Contains(problems[0].Message, `"hours"`) {
			t.Errorf("problems = %+v", problems)
		}
	})

	t.Run("empty file", func(t *testing.T) {
		if _, problems := parseImport("", "2006-1-2"); len(problems) != 1 {
			t.Errorf("problems = %+v", problems)
		}
	})
}

func TestImportEntries(t *testing.T) {
	s := newTestStore(t)
	ana, _ := s.AddProfile("Ana")
	s.AddEntry(Entry{ProfileID: ana.ID, Date: date("2026-09-01"), Hours: 1, Description: "Planning"})

	rows := []ImportRow{
		{Line: 2, Person: "ana", Date: date("2026-09-01"), Hours: 1, Description: "Planning"}, // already saved
		{Line: 3, Person: "Luis", Date: date("2026-09-02"), Hours: 2, Description: "Review"},  // new person
		{Line: 4, Person: "Luis", Date: date("2026-09-02"), Hours: 2, Description: "Review"},  // repeated in file: kept
	}

	// Dry run: same numbers, but nothing saved.
	preview, err := s.ImportEntries(rows, true)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Imported != 2 || preview.Skipped != 1 || len(preview.NewPeople) != 1 || preview.TotalHours != 4 {
		t.Errorf("preview = %+v", preview)
	}
	if n, _ := s.CountProfiles(); n != 1 {
		t.Errorf("dry run created people: %d profiles, want 1", n)
	}
	if all, _ := s.Entries(0); len(all) != 1 {
		t.Errorf("dry run saved entries: %d, want 1", len(all))
	}

	// Real import gives the same result as the preview.
	result, err := s.ImportEntries(rows, false)
	if err != nil {
		t.Fatal(err)
	}
	// Comparing structs that contain slices needs a field-by-field check.
	if result.Imported != preview.Imported || result.Skipped != preview.Skipped {
		t.Errorf("result %+v differs from preview %+v", result, preview)
	}
	if all, _ := s.Entries(0); len(all) != 3 {
		t.Errorf("after import: %d entries, want 3", len(all))
	}

	// Importing the same rows again skips them all.
	again, err := s.ImportEntries(rows, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.Imported != 0 || again.Skipped != 3 {
		t.Errorf("second import = %+v, want 0 imported, 3 skipped", again)
	}
}

func TestImportHandler(t *testing.T) {
	a, s := newTestApp(t)

	// Build a multipart request, exactly what a browser sends for a file
	// upload. multipart.Writer writes it into a bytes.Buffer.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("date_format", "2006-1-2")
	fw, _ := mw.CreateFormFile("file", "backfill.csv")
	fw.Write([]byte("date,person,hours,description\n2026-09-01,Ana,1,Planning\n"))
	mw.Close()

	req := httptest.NewRequest("POST", "/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Confirm import") {
		t.Fatalf("check: status %d, body:\n%s", rec.Code, rec.Body.String())
	}
	if n, _ := s.CountProfiles(); n != 0 {
		t.Fatal("checking the file must not save anything")
	}

	// Confirm: the page sends the text back as a normal form.
	rec = send(t, a, "POST", "/import", url.Values{
		"date_format": {"2006-1-2"},
		"confirm":     {"1"},
		"csv":         {"date,person,hours,description\n2026-09-01,Ana,1,Planning\n"},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Imported 1 entries") {
		t.Fatalf("confirm: status %d, body:\n%s", rec.Code, rec.Body.String())
	}
	if all, _ := s.Entries(0); len(all) != 1 {
		t.Errorf("got %d entries, want 1", len(all))
	}

	// A bad file: 422 and a list of problems.
	rec = send(t, a, "POST", "/import", url.Values{
		"date_format": {"2006-1-2"},
		"csv":         {"date,person,hours,description\nnope,Ana,1,x\n"},
	})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Nothing was imported") {
		t.Errorf("bad file: status %d", rec.Code)
	}

	// A date format the server doesn't offer is refused.
	rec = send(t, a, "POST", "/import", url.Values{"date_format": {"%Y"}, "csv": {"x"}})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad date format: status %d, want 400", rec.Code)
	}

	// The example file downloads as CSV, and can itself be imported.
	rec = send(t, a, "GET", "/import/example.csv", nil)
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Errorf("example content type %q", rec.Header().Get("Content-Type"))
	}
	if _, problems := parseImport(rec.Body.String(), "2006-1-2"); len(problems) > 0 {
		t.Errorf("example file has problems: %+v", problems)
	}
}
