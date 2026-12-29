# CleanVibe guides

Written 2026-12-17 from `main` at `7958790`. Guides 01, 02, 04 and 05 were updated on 2026-12-28 for `82c8eec` (CV-DOC-6). Guide 03 still describes the state of 2026-12-17, except for the rule count.

| Guide | Read it to learn |
|---|---|
| [01-architecture.md](01-architecture.md) | How the system is built: layers, files, data flow per command, safety layers, state files, tests, the process system |
| [02-abilities.md](02-abilities.md) | What every command and flag does today, the 35 built-in rules, scripts, and what the tool cannot do |
| [03-plans.md](03-plans.md) | Ticket scoreboard of 2026-12-17, phases, open decisions, next steps, process plan |
| [04-improvements.md](04-improvements.md) | Proposed directions, with the finished ones marked: safety, performance, features, architecture, quality, docs |
| [05-known-problems.md](05-known-problems.md) | Open problems with severity, status and source, doc errors, triage order |

Older sources these guides build on: `README.md`, `docs/move.md`, `docs/corral.md`, `docs/rules.md`, `docs/testing.md`, `docs/audit-plan.md`, `docs/parallel-work.md`, `docs/known-problems.md`.

How to read the evidence marks: **verified** means checked in the code or repo, on 2026-12-17 or for the update of 2026-12-28. **Reported** means a session wrote it and it was not re-checked. **Proposal** means an idea, not a plan.

For the update, the documented examples ran as dry runs or read-only commands. No real clean, move, undo or corral was run on user data.
