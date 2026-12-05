// Step 6: the summary for your boss.
//
// buildSummary takes a list of entries and adds them up by period (week or
// month), by person and by category. It doesn't touch the database or the
// web: entries go in, a Summary comes out. Functions like that ("pure"
// functions) are the easiest to test; see summary_test.go.
package main

import (
	"fmt"
	"sort"
	"time"
)

// Grouping choices.
const (
	byWeek  = "week"
	byMonth = "month"
)

// Summary is everything the summary page shows.
//
// Hours per person are stored in slices LINED UP with People: if People is
// [Ana, Luis], then Hours is [Ana's hours, Luis's hours]. That makes the
// template simple: one loop over People for the header, one loop over
// Hours for each row, and the columns match.
type Summary struct {
	From, To   time.Time // two fields of the same type can share one line
	By         string    // byWeek or byMonth
	People     []Profile // only people with hours in the range
	PersonHrs  []float64 // total per person, lined up with People
	Total      float64
	EntryCount int
	Periods    []PeriodRow
	Categories []CategoryRow
}

// PeriodRow is one week or month.
type PeriodRow struct {
	Label   string
	Start   time.Time
	Hours   []float64 // per person, lined up with Summary.People
	Total   float64
	Entries []entryRow // the activities, for "show activities"
}

// CategoryRow is one category.
type CategoryRow struct {
	Name  string
	Hours []float64 // per person, lined up with Summary.People
	Total float64
}

// noCategory is shown for entries without a category.
const noCategory = "(no category)"

// periodStart returns the first day of the week (Monday) or month that d
// falls in.
func periodStart(d time.Time, by string) time.Time {
	// Start from midnight UTC on that day, ignoring any time of day.
	day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)

	if by == byMonth {
		return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	}

	// time.Weekday counts Sunday=0, Monday=1 ... Saturday=6.
	// We want weeks to start on Monday, so: how many days since Monday?
	// (Sunday gives (0+6)%7 = 6, Monday gives (1+6)%7 = 0.)
	daysSinceMonday := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -daysSinceMonday)
}

// nextPeriod returns the start of the period after the one starting at start.
func nextPeriod(start time.Time, by string) time.Time {
	if by == byMonth {
		return start.AddDate(0, 1, 0) // safe: start is always the 1st
	}
	return start.AddDate(0, 0, 7)
}

// periodLabel names a period: "2026-W37 · Sep 7–13" or "September 2026".
func periodLabel(start time.Time, by string) string {
	if by == byMonth {
		return start.Format("January 2006")
	}
	end := start.AddDate(0, 0, 6)
	// ISOWeek returns TWO values: the year and the week number. (Around
	// New Year, the ISO year can differ from the calendar year.)
	year, week := start.ISOWeek()
	if start.Month() == end.Month() {
		return fmt.Sprintf("%d-W%02d · %s–%d", year, week, start.Format("Jan 2"), end.Day())
	}
	return fmt.Sprintf("%d-W%02d · %s – %s", year, week, start.Format("Jan 2"), end.Format("Jan 2"))
}

// buildSummary adds up the entries. profiles is the list of all people
// (sorted by name); entries must be between from and to.
func buildSummary(entries []Entry, profiles []Profile, from, to time.Time, by string) Summary {
	s := Summary{From: from, To: to, By: by, EntryCount: len(entries)}

	// 1. Which people have hours in this range? Keep the profiles order.
	hasHours := make(map[int]bool)
	for _, e := range entries {
		hasHours[e.ProfileID] = true
	}
	// column maps a profile ID to its position in the lined-up slices.
	column := make(map[int]int)
	names := make(map[int]string)
	for _, p := range profiles {
		names[p.ID] = p.Name
		if hasHours[p.ID] {
			column[p.ID] = len(s.People)
			s.People = append(s.People, p)
		}
	}
	s.PersonHrs = make([]float64, len(s.People)) // a slice of zeros

	// 2. One row for EVERY period in the range, even empty ones, so gaps
	//    in the log are easy to spot. The map finds a period's row by its
	//    start date. The key is the date as TEXT, not a time.Time: two
	//    time.Time values for the same moment can still differ (time zone,
	//    internal clock reading), which makes them unreliable map keys.
	periodIndex := make(map[string]int)
	for start := periodStart(from, by); !start.After(to); start = nextPeriod(start, by) {
		periodIndex[start.Format(dateLayout)] = len(s.Periods)
		s.Periods = append(s.Periods, PeriodRow{
			Label: periodLabel(start, by),
			Start: start,
			Hours: make([]float64, len(s.People)),
		})
	}

	// 3. Add every entry to its period, its category and its person.
	categoryIndex := make(map[string]int)
	for _, e := range entries {
		col := column[e.ProfileID]

		// &s.Periods[i] is a POINTER to the row inside the slice, so the
		// changes below update the row itself, not a copy of it.
		i, ok := periodIndex[periodStart(e.Date, by).Format(dateLayout)]
		if ok { // always true when entries are inside from..to
			p := &s.Periods[i]
			p.Hours[col] += e.Hours
			p.Total += e.Hours
			p.Entries = append(p.Entries, entryRow{Entry: e, ProfileName: names[e.ProfileID]})
		}

		name := e.Category
		if name == "" {
			name = noCategory
		}
		j, ok := categoryIndex[name]
		if !ok {
			j = len(s.Categories)
			categoryIndex[name] = j
			s.Categories = append(s.Categories, CategoryRow{Name: name, Hours: make([]float64, len(s.People))})
		}
		c := &s.Categories[j]
		c.Hours[col] += e.Hours
		c.Total += e.Hours

		s.PersonHrs[col] += e.Hours
		s.Total += e.Hours
	}

	// 4. Biggest categories first; equal totals sorted by name so the
	//    order never changes randomly between page loads.
	sort.Slice(s.Categories, func(i, j int) bool {
		a, b := s.Categories[i], s.Categories[j]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.Name < b.Name
	})

	return s
}
