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
| Corral | `corral --scan` | `go test -run '^(Test\|Fuzz)Corral_' .` |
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

## One feature plus a regression gate (CV-QA-8)

```powershell
scripts/test.ps1 -Feature move          # scope, gate, touch report
scripts/test.ps1 -Feature move -Full    # the same, then the full suite (no -short)
scripts/test.ps1 -Feature move -DryRun  # print the go commands only
scripts/test.ps1 -SelfTest              # check the script itself
```

1. **Scope:** `go test -run '^(Test|Fuzz)Move_'` with a coverage profile.
2. **Gate:** `go test -short -skip '^(Test|Fuzz)Move_'`. This runs every other test.
3. **Touch report:** lists files of other features that the scoped tests ran, and changed files (`git diff` plus new files) that belong to another feature.

The script exits with a non-zero code when stage 1, 2 or the full run fails, or when the feature name is unknown (it then prints the valid names and runs nothing).
The feature-to-file map is by file name prefix (`move*.go` is Move). It lives at the top of `scripts/test.ps1`. The touch report is a hint, not a proof.

## Two-volume tests (CV-CI-6)

`scripts/twovol.ps1` (elevated) mounts a temporary VHDX as a second drive and runs the tests with `-tags twovol` (`twovol_test.go`, names `Test*_TwoVol_*`). It always detaches and deletes the VHDX. A run that was killed leaves its VHDX; the next elevated run removes it first. Not elevated: prints "needs admin" and exits with code 2 (skipped). `-Drive D:` uses an existing NTFS fixed drive. `scripts/check.ps1` and CI run it.
