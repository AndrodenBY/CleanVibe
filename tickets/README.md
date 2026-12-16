# CleanVibe tickets

One file per ticket: `tickets/CV-<AREA>-<N>.md`. Copy `TEMPLATE.md`. Do not change the template.

## Areas and owners

Each feature area has one owner session. An owner edits only its own files.

| Area | Key | Owner files | Reports to use |
|---|---|---|---|
| Move | `CV-MOVE-n` | `move.go`, `move_test.go`, new `move_*.go` | `reports/freemove.md`, `reports/steammover.md` |
| Clean and scan | `CV-CLEAN-n`, `CV-SCAN-n` | `clean.go`, new `clean_*.go`, `rules.json` | `reports/bleachbit.md` |
| Apps and orphans | `CV-APPS-n`, `CV-ORPH-n` | `apps.go`, new `apps_*.go`, `orphans.go` | `reports/bcuninstaller.md`, `reports/steammover.md` |

Shared files: `main.go` (command dispatch), `util.go` (helpers). Only add to them.
Add a new command with one `case` line in `main.go`. Put new helpers in your own file.

## Workflow

1. Write the tickets first. Save them in `tickets/`. Set Status to `To Do`.
2. Implement one ticket at a time, highest priority first. Set Status to `In Progress`, then `Done`.
3. Keep the package compiling after each save. Other sessions build the same package.
4. Fill in "Implementation notes" when a ticket is done.
5. Do not commit. Do not edit another area's files.

## Parallel work

Sessions that run at the same time follow `docs/parallel-work.md`. Two fields matter for the scripts in `scripts/par/`: `Files` (paths only, no prose) and `Wave` (a number the plan sets). Old tickets outside an open wave keep their current fields.
