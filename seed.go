// Sample data, so you can see the app working before entering real data.
// It's only added when you run with the -seed flag AND the database has
// no profiles yet, so it never mixes with your real data.
package main

import (
	"log"
	"time"
)

func seedSampleData(s *Store) error {
	count, err := s.CountProfiles()
	if err != nil {
		return err
	}
	if count > 0 {
		log.Println("seed: database already has data, skipping sample data")
		return nil
	}

	// Add the people. A slice of strings, then a map from name to Profile.
	people := make(map[string]Profile)
	for _, name := range []string{"Humberto", "Ana", "Carlos"} {
		p, err := s.AddProfile(name)
		if err != nil {
			return err
		}
		people[name] = p
	}

	day := func(year int, month time.Month, d int) time.Time {
		return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
	}

	samples := []Entry{
		{ProfileID: people["Humberto"].ID, Date: day(2026, time.September, 2), Hours: 1, Category: "Meeting", Description: "Sprint planning"},
		{ProfileID: people["Humberto"].ID, Date: day(2026, time.September, 2), Hours: 5.5, Category: "Development", Description: "Invoice export feature"},
		{ProfileID: people["Ana"].ID, Date: day(2026, time.October, 14), Hours: 3, Category: "Support", Description: "Customer ticket triage"},
		{ProfileID: people["Carlos"].ID, Date: day(2026, time.November, 20), Hours: 2, Category: "Development", Description: "Code review for payments module"},
		{ProfileID: people["Humberto"].ID, Date: day(2026, time.November, 28), Hours: 4, Category: "Documentation", Description: "Wrote deployment guide"},
	}
	for _, e := range samples {
		if _, err := s.AddEntry(e); err != nil {
			return err
		}
	}

	log.Printf("seed: added %d profiles and %d sample entries", len(people), len(samples))
	return nil
}
