# worklog
A tool to log work activities for reports.

Built with Go (backend) and HTMX (frontend). No Node/npm required, and no
CDN: HTMX and Pico.css are served from `static/`.
Data is stored in a local SQLite file (`worklog.db`) using a pure-Go driver,
so no C compiler is needed either.

## Run
```bash
go run .            # start with an empty database
go run . -seed      # add sample data (only if the database is empty)
go run . -help      # all options (-db, -addr, -seed)
```
Then open http://localhost:8080. Add people on the **People** page first,
then log work on **Entries**, or load many entries at once from a CSV
file or Excel on the **Import** page. The **Summary** page shows hours per
person, per week or month and per category, ready to print or save as PDF.

Run it from the project folder: it reads `templates/` and `static/` from there.

Requires Go 1.22 or newer.

## Test
```bash
go test ./...
```

## Learning
This project is also a Go learning exercise. See [LEARNING.md](LEARNING.md)
for notes on each step.
