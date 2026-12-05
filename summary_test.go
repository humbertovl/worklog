package main

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"
)

func TestPeriodStart(t *testing.T) {
	tests := []struct {
		day, by, want string
	}{
		{"2026-11-30", byWeek, "2026-11-30"},  // a Monday stays
		{"2026-12-03", byWeek, "2026-11-30"},  // Thursday -> Monday before
		{"2026-12-06", byWeek, "2026-11-30"},  // Sunday is the END of the week
		{"2026-01-01", byWeek, "2025-12-29"},  // crosses into the previous year
		{"2026-12-03", byMonth, "2026-12-01"}, // month
	}
	for _, tt := range tests {
		got := periodStart(date(tt.day), tt.by).Format(dateLayout)
		if got != tt.want {
			t.Errorf("periodStart(%s, %s) = %s, want %s", tt.day, tt.by, got, tt.want)
		}
	}
}

func TestPeriodLabel(t *testing.T) {
	if got := periodLabel(date("2026-09-01"), byMonth); got != "September 2026" {
		t.Errorf("month label = %q", got)
	}
	if got := periodLabel(date("2026-09-07"), byWeek); got != "2026-W37 · Sep 7–13" {
		t.Errorf("week label = %q", got)
	}
	if got := periodLabel(date("2026-09-28"), byWeek); got != "2026-W40 · Sep 28 – Oct 4" {
		t.Errorf("week across months = %q", got)
	}
}

func TestBuildSummary(t *testing.T) {
	ana := Profile{ID: 1, Name: "Ana"}
	luis := Profile{ID: 2, Name: "Luis"}
	zoe := Profile{ID: 3, Name: "Zoe"} // no entries: must not get a column
	profiles := []Profile{ana, luis, zoe}

	entries := []Entry{
		{ProfileID: 1, Date: date("2026-09-01"), Hours: 2, Category: "Meeting"},
		{ProfileID: 2, Date: date("2026-09-15"), Hours: 3, Category: "Dev"},
		{ProfileID: 1, Date: date("2026-11-20"), Hours: 4, Category: "Dev"},
		{ProfileID: 2, Date: date("2026-11-21"), Hours: 1, Category: ""},
	}

	s := buildSummary(entries, profiles, date("2026-09-01"), date("2026-11-30"), byMonth)

	if s.Total != 10 || s.EntryCount != 4 {
		t.Errorf("Total = %v, EntryCount = %d", s.Total, s.EntryCount)
	}
	if len(s.People) != 2 || s.People[0].Name != "Ana" || s.People[1].Name != "Luis" {
		t.Fatalf("People = %+v", s.People)
	}
	if s.PersonHrs[0] != 6 || s.PersonHrs[1] != 4 {
		t.Errorf("PersonHrs = %v, want [6 4]", s.PersonHrs)
	}

	// September, October (empty, but still listed) and November.
	if len(s.Periods) != 3 {
		t.Fatalf("got %d periods, want 3", len(s.Periods))
	}
	sep, oct, nov := s.Periods[0], s.Periods[1], s.Periods[2]
	if sep.Label != "September 2026" || sep.Total != 5 || sep.Hours[0] != 2 || sep.Hours[1] != 3 {
		t.Errorf("September = %+v", sep)
	}
	if oct.Total != 0 || len(oct.Entries) != 0 {
		t.Errorf("October should be empty, got %+v", oct)
	}
	if nov.Total != 5 || len(nov.Entries) != 2 || nov.Entries[0].ProfileName != "Ana" {
		t.Errorf("November = %+v", nov)
	}

	// Categories, biggest first: Dev 7, Meeting 2, (no category) 1.
	var got []string
	for _, c := range s.Categories {
		got = append(got, c.Name)
	}
	if strings.Join(got, ",") != "Dev,Meeting,"+noCategory {
		t.Errorf("category order = %v", got)
	}
	if dev := s.Categories[0]; dev.Total != 7 || dev.Hours[0] != 4 || dev.Hours[1] != 3 {
		t.Errorf("Dev = %+v", dev)
	}
}

func TestBuildSummaryWeeks(t *testing.T) {
	// From a Wednesday to the next-next Tuesday: 3 weeks starting on Mondays.
	s := buildSummary(nil, nil, date("2026-11-18"), date("2026-12-01"), byWeek)
	if len(s.Periods) != 3 {
		t.Fatalf("got %d weeks, want 3", len(s.Periods))
	}
	if first := s.Periods[0].Start.Format(dateLayout); first != "2026-11-16" {
		t.Errorf("first week starts %s, want 2026-11-16", first)
	}
}

func TestSummaryHandlers(t *testing.T) {
	a, s := newTestApp(t)
	ana, _ := s.AddProfile("Ana")
	s.AddEntry(Entry{ProfileID: ana.ID, Date: date("2026-10-05"), Hours: 2.5, Category: "Dev", Description: "Report, part 1"})
	s.AddEntry(Entry{ProfileID: ana.ID, Date: date("2027-01-05"), Hours: 9, Description: "outside the range"})

	rec := send(t, a, "GET", "/summary?from=2026-10-01&to=2026-10-31&by=week&details=1", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{"2.5 hours", "2026-W41", "Report, part 1", "Hours by week"} {
		if !strings.Contains(body, want) {
			t.Errorf("summary page doesn't contain %q", want)
		}
	}
	if strings.Contains(body, "outside the range") {
		t.Error("an entry outside the range was included")
	}

	// Defaults (no parameters) must work too.
	if rec := send(t, a, "GET", "/summary", nil); rec.Code != http.StatusOK {
		t.Errorf("default summary: status %d", rec.Code)
	}

	for _, bad := range []string{
		"/summary?from=nope",
		"/summary?from=2026-12-01&to=2026-01-01",
		"/summary?by=year",
		"/summary?from=2020-01-01&to=2026-01-01",
	} {
		if rec := send(t, a, "GET", bad, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", bad, rec.Code)
		}
	}

	// The CSV download contains only the range, and can be read back.
	rec = send(t, a, "GET", "/summary/entries.csv?from=2026-10-01&to=2026-10-31", nil)
	// Save the text first: reading rec.Body uses it up, like reading a file.
	text := rec.Body.String()
	records, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[1][1] != "Ana" || records[1][4] != "Report, part 1" {
		t.Errorf("csv = %v", records)
	}
	rows, problems := parseImport(text, "2006-1-2")
	if len(problems) > 0 || len(rows) != 1 {
		t.Errorf("exported CSV can't be imported back: rows %+v, problems %+v", rows, problems)
	}
}
