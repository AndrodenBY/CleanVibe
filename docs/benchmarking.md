# Benchmarking

Benchmark results on the dev laptop (i5-1235U: 2 P-cores, 8 E-cores) can vary up to 2x between
runs (known problem G3). Use `scripts/bench.ps1` for every before/after comparison. Do not compare
two separate `go test -bench` runs by eye.

## Run it

Install benchstat once:

```powershell
go install golang.org/x/perf/cmd/benchstat@latest
```

Compare your working tree with `main`:

```powershell
scripts/bench.ps1 -Base main
```

Other options:

| Option | Default | Meaning |
|---|---|---|
| `-Base <ref>` | none | Git ref to compare with. Without it, the script measures only the current tree. |
| `-Bench <regex>` | `^BenchmarkScan_\|^BenchmarkDenied$` | Benchmarks to run. |
| `-Count <n>` | 6 | Measured rounds per binary. Use 10 or more for changes under 5%. |
| `-BenchTime <d>` | Go default (1s) | Passed as `-test.benchtime`, for example `3s` or `1000x`. |
| `-Affinity <mask>` | detected P-cores | CPU mask, hex (`0xF`) or decimal (`15`). |
| `-AllCores` | off | No pinning. |
| `-BinDir <dir>` | `%LOCALAPPDATA%\cleanvibe-bench` | Where the test binaries go. |
| `-SelfTest` | | Checks the pure helpers and the PS 5.1 parse. Runs no benchmark. |

What the script does:

1. It builds `new.test.exe` from the current tree. With `-Base`, it builds `base.test.exe` from the
   ref in a temporary `git worktree`, and removes that worktree at the end.
2. It pins the runs to the P-cores (the cores with the highest EfficiencyClass). The test binary
   inherits the mask at start, so Go sets GOMAXPROCS to the number of pinned CPUs.
3. It runs one warm-up round and discards it.
4. It runs the binaries interleaved: base, new, base, new, and so on. A slow minute (a Defender
   scan, a thermal limit, another build) then hits both sides, not only one.
5. It calls benchstat and saves everything to `reports/bench-<timestamp>/`.

Each binary runs in the tree it was built from, so tests that read files relative to the
working folder see the right version.

## Before you run

- Connect the charger. On battery the CPU throttles, and the script prints a warning.
- Close builds, test runs and other benchmarks. Parallel sessions on the same machine add noise.
- Optional: an admin shell can exclude the binary folder from Defender scans. The binaries
  always have the same path, so one exclusion is enough:

  ```powershell
  Add-MpPreference -ExclusionPath "$env:LOCALAPPDATA\cleanvibe-bench"
  ```

## Read benchstat

Example: an A/A run (`-Base HEAD`, the same code on both sides) while four other sessions
loaded the machine:

```
         |   base.txt   |            new.txt            |
         |    sec/op    |    sec/op     vs base         |
Denied-4   325.5n ± 11%   380.0n ± 20%  ~ (p=0.132 n=6)
```

- `325.5n ± 11%`: the median and the spread (95% confidence interval as a percent of the
  median). A spread above about 5% means the run was noisy. Run again on a quiet machine or
  with a larger `-Count`.
- `~`: no proven difference. Here the medians differ by 17% with the same code: that is noise.
  When the difference is proven, benchstat prints the change of the median, for example
  `-11.07%`. A minus sign is faster for sec/op, B/op and allocs/op.
- `p=0.132`: the chance that a difference this large comes from noise alone. benchstat prints
  `~` when p is above 0.05.
- `n=6`: samples used for each side. benchstat can drop outliers.
- The `-4` suffix is GOMAXPROCS. Base and new always get the same value in one run.

## Output files

`reports/bench-<timestamp>/` contains:

| File | Content |
|---|---|
| `meta.txt` | The metadata header (see below). |
| `base.txt`, `new.txt` | The measured rounds, in Go benchmark format. benchstat reads these. |
| `raw-<side>-<round>.txt` | The output of each single run. Round 00 is the warm-up. |
| `benchstat.txt` | The metadata header and the benchstat table. |

Metadata lines:

| Line | Meaning |
|---|---|
| `new`, `base` | The commits measured. "uncommitted changes" means the tree was dirty. |
| `affinity` | The CPU mask, the number of pinned CPUs, and why (detected, override, all cores). |
| `gomaxprocs` | The Go scheduler width. It equals the pinned CPU count. |
| `power source` | AC or battery. Compare only AC runs. |
| `power scheme` | The Windows power plan. Compare runs with the same plan. |
| `defender` | Defender real-time protection state. ON adds file-scan noise to I/O benchmarks. |
| `bin dir` | The binary folder, and whether it has a Defender exclusion. |
| `go`, `cpu`, `os`, `shell` | Tool and machine versions. |

Compare two report folders only when their metadata matches.
