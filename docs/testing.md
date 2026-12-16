# Testing

All tests live in one Go package (`package main`). The test name tells the feature (CV-QA-7).

## Naming

`Test<Feature>_<Case>` and `Fuzz<Feature>_<Case>`. Features:

| Feature | Covers | Filter |
|---|---|---|
| Move | `move`, `undo`, journal, copy, junction, recovery, e2e move tests | `go test -run '^(Test\|Fuzz)Move_' .` |
| Clean | `clean`, safety list, recycle bin, Chromium | `go test -run '^(Test\|Fuzz)Clean_' .` |
| Apps | `apps`, installs, snapshots, Steam, owners | `go test -run '^(Test\|Fuzz)Apps_' .` |
| Orphans | `orphans`, `orphans --clean` | `go test -run '^(Test\|Fuzz)Orphans_' .` |
| Scan | the shared scan and its output | `go test -run '^(Test\|Fuzz)Scan_' .` |
| Rules | `rules.json`, rules command, rule docs | `go test -run '^(Test\|Fuzz)Rules_' .` |
| CLI | arguments, usage, version, exit codes | `go test -run '^(Test\|Fuzz)CLI_' .` |
| Shared | tests that fit no single feature (state the reason in a comment) | `go test -run '^(Test\|Fuzz)Shared_' .` |

(The `\|` is only for this table. Type `|` in the shell.)

The ticket key stays in a comment above the test. A `// CV-QA-7: was <old name>` line gives the name from before the rename.
`TestShared_TestNamesHaveFeaturePrefix` fails when a test has no feature prefix.

## Commands

- Full suite (about 250 s): `go test -count=1 ./...`
- Short suite (about 35 s): `go test -short ./...`
- One feature: use the filter in the table, for example `go test -run '^TestMove_' .`
- List all test names: `go test -list '.*' .`
- Full local check: `scripts/check.ps1`

A name filter finds tests only by name. It does not prove that other features still work. Run the short suite after it.
