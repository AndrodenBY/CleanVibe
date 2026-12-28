# Scan benchmark evidence (CV-SCAN-4, known problem G3)

Runs of 18 Dec 2026 on a 12-core laptop (Intel i5-1235U: 2 P-cores, 8 E-cores, 12 logical CPUs), Windows 11, Go 1.27.

## Summary

- **Other programs took most of the CPU.** While the traced benchmark ran, other processes took 64% of all CPU samples.
- **Defender did not scan the fixture.** Defender opened 0 fixture files. The scan reads only metadata, so Defender has nothing to scan. G3's "Defender noise" theory is wrong for the scan.
- **The "cold" rounds are not cold.** Each benchmark leaf runs a counted op first, and that op warms the tree before the timed op.
- **The scan cost is kernel time.** Of the benchmark's CPU samples, 73% are in `ntoskrnl.exe` and only 19% are Go user code. pprof sees only the 19%.
- **Rounds of the same leaf differ by up to 4.5x.** With this noise, 3 rounds are not enough.
- **Real profiles cost 6x more per file than the synthetic tree.** Real shape: ~8.7 µs/file. Synthetic tree: ~1.3 µs/file.
- **A real `scan` is 2.7 times faster since CV-SCAN-5** (28 Dec 2026). See the CV-SCAN-5 section.

## Background

The CV-SCAN-4 benchmark numbers varied up to 2x between runs (G3 in `docs/known-problems.md`). To find out why, we added these tools:

| Tool | What it does |
|---|---|
| `BenchmarkScan_DirSize`, `BenchmarkScan_Detect` (`scan_bench_test.go`) | `testing.B` benchmarks that benchstat can read. They report exact work counters per op: dirs, files, `dirSize` calls, owner lookups, ns/file. |
| `BenchmarkScan_Shape` (`scan_shape_test.go`) | Replays the folder shape of a real `LOCALAPPDATA`/`APPDATA` (811,125 files) with hashed names and sparse files. |
| `TestScan_HotPathAllocs` (`alloc_gate_test.go`) | A normal test that fails when hot paths allocate more than their limit. |
| `scripts/bench.ps1` | Pins to the P-cores, runs base and new binaries in turn (A B A B), runs benchstat. |
| `scripts/bench_cold.ps1` | Detaches a VHDX between rounds to drop the file cache. Optional Dev Drive (ReFS). |
| `scripts/bench_trace.ps1` | Records one benchmark run with WPR (CPU samples with stacks, file I/O, minifilter, disk). |

## Method

1. `bench_cold.ps1` ran 25 leaves of `BenchmarkScan_DirSize` and `BenchmarkScan_Detect`, 3 rounds each, with one VHDX attach per leaf.
   - NTFS volume: 8 GB fixed-size VHDX.
   - Dev Drive: 50 GB VHDX (ReFS, trusted, WdFilter attached). 50 GB is the Dev Drive minimum.
   - The fixture: big, small, deep and appdata trees, about 420,000 files.
2. `bench_trace.ps1` traced one `BenchmarkScan_Detect` run on the NTFS VHDX: `wpr` GeneralProfile + FileIO + Minifilter, 33 s.
3. `tracerpt` turned the trace into a 16.5 GB CSV. A small Go program summed:
   - CPU samples per process and per kernel module,
   - minifilter pre- and post-op time per driver,
   - file operations per process and volume,
   - disk reads.
4. `Get-MpPreference` and `fsutil devdrv query` gave the Defender settings.

The trace slows file operations. Under the trace, `clDetectItems` took 0.532 s and `bareWalkDir` 1.018 s, against medians of 0.284 s and 0.366 s without the trace. So this report uses the trace's **shares**, not its absolute times.

## Finding 1: other processes took most of the CPU

In the 7 s the benchmark ran (1.0 s to 7.7 s of the trace), the benchmark process got 36% of the CPU samples. Other processes got 64%. One sample is about 1 ms of one core.

CPU samples per process over the whole 33 s trace (Idle left out):

| Process | Samples | What it is |
|---|---:|---|
| `node.exe` | 83,230 | Claude app and its agents. Peak of about 7 cores at 12–14 s. |
| `WmiPrvSE.exe` | 29,771 | WMI provider |
| `cleanvibe.test.exe` | 25,921 | A parallel session's move tests: 24,137 creates and 1,943 deletes on C: |
| `MsMpEng.exe` | 23,512 | Defender, scanning the other test run's files on C: |
| `cleanvibe-bench-port.test.exe` | 20,656 | **The benchmark** |
| `svchost.exe` | 17,363 | |
| `FluentSearch.exe` | 14,558 | Search indexer |
| `powershell.exe` | 8,254 | |

A separate A/A run of `bench.ps1` (same code on both sides, `BenchmarkDenied`) confirms the noise:

| Run | Base | New | benchstat |
|---|---|---|---|
| count 6 | 325.5 ns ± 11% | 380.0 ns ± 20% | `~` (p=0.132) |
| count 10, sibling sessions idle | 379.1 ns ± 29% | 434.8 ns ± 23% | `~` (p=0.684) |

Windows showed 100% CPU load after the second run. The heaviest processes were `node`, a Citrix client, FluentSearch and Teams. **With this background load, a difference under about ±25% is noise.**

## Finding 2: Defender did not touch the fixture

- `MsMpEng.exe` opened 8,438 files during the trace. All of them were on C: (HarddiskVolume3). It opened **none** on the benchmark VHDX (HarddiskVolume236).
- The benchmark lists folders and reads metadata. It does not open file contents, so Defender has no file to scan.
- Defender was busy with the other test run's new files on C:.
- Defender performance mode was off (`PerformanceModeStatus=1`). So the Dev Drive got the same Defender treatment as NTFS. The Dev Drive rounds compare ReFS with NTFS, not async Defender with sync Defender.

## Finding 3: the scan cost is kernel time

CPU samples of the benchmark process, by the module that holds the sampled instruction:

| Module | Samples | Share |
|---|---:|---:|
| `ntoskrnl.exe` | 15,057 | 73.5% |
| (user mode, Go code) | 3,883 | 18.9% |
| `Ntfs.sys` | 959 | 4.7% |
| `FLTMGR.SYS` | 448 | 2.2% |
| `WdFilter.sys` (Defender) | 64 | 0.3% |
| `fileinfo.sys` | 49 | 0.2% |
| `storport.sys` | 34 | 0.2% |

- pprof sees only the user-mode 19%. That is why pprof could not explain the gap between a bare walk and `clDetectItems`.
- A perfect Go-code optimization can save at most about 19% of the CPU.
- The trace has stack walks, but this analysis did not read them. WPA can show which `ntoskrnl` paths these are (memory manager, object manager, I/O manager, lock waits).

### Code check

`dirSize` (`util.go`), the detect walk (`clean.go`) and `clOpts.eat` (`clean_safe.go`) read file sizes and times through `ReadDir` / `d.Info()`. On Windows, Go fills these from the directory listing. So the scan probably does **not** open each file, and per-file opens are probably not the reason for the 73%.

Candidate cause, **not proven**: `clDetectItems` allocates about 145 MB and 1.1M objects per op. New heap pages cause demand-zero page faults, which run in `ntoskrnl`. `bareWalkDir` allocates 65 MB and 860k objects per op. Two cheap checks:
- Compare the kernel share with `GOGC=off` and with the default.
- Compare the kernel share of `clDetectItems` with that of `bareWalkDir`.

## Finding 4: filter-driver delay

Minifilter pre- and post-op time for the benchmark's operations, summed over all threads. The pool runs 8 to 16 walks at once, so the sum is more than wall time.

| Driver | Operations | Time (ms) | Share |
|---|---:|---:|---:|
| `fileinfo.sys` (Windows file metadata) | 249,280 | 6,888.6 | 66.1% |
| `Wof.sys` (compressed files) | 109,555 | 1,537.1 | 14.7% |
| `WdFilter.sys` (Defender) | 77,321 | 1,179.2 | 11.3% |
| `bfs.sys` | 36,183 | 450.5 | 4.3% |
| `UCPD.sys` | 18,145 | 301.0 | 2.9% |
| `luafv.sys` | 2,038 | 27.3 | 0.3% |
| `bindflt.sys` | 2,020 | 23.5 | 0.2% |
| `storqosflt.sys` | 1,194 | 11.0 | 0.1% |
| `WinSetupMon.sys` | 434 | 3.7 | <0.1% |

Defender's filter is third, at 11% of the filter delay. `fileinfo.sys` is the largest.

Disk: the benchmark read 47.5 MB in 9,150 reads from the VHDX. So the first pass of the setup read the disk cold, as the attach and detach intends.

## Finding 5: rounds vary up to 4.5x, and "cold" is still warm

- Each leaf ran on a fresh VHDX attach. But each leaf first runs a counted op that reads the same tree, and Detect also computes a reference result. So **the timed op is warm.**
- The spread is most likely noise from the busy machine, not a cold-versus-warm effect.
- Widest gap: Dev Drive `deep/3passNoCache`: 49 ms, 73 ms and 223 ms.

Medians of 3 rounds (run 2), in ms:

| Leaf | NTFS | Dev Drive |
|---|---:|---:|
| `Detect/clDetectItems` | 283.8 | 385.3 |
| `Detect/detectPar8` | 294.3 | 249.4 |
| `Detect/detectPar16` | 228.4 | 191.7 |
| `Detect/bareWalkDir` | 366.0 | 627.3 |
| `DirSize/small/serial1` | 406.4 | 527.4 |
| `DirSize/small/recursive16` | 76.1 | 103.2 |
| `DirSize/small/dirSizes8Many` | 160.5 | 128.9 |
| `DirSize/small/3passNoCache` | 1,290.2 | 1,686.4 |
| `DirSize/small/3passCache16` | 149.1 | 124.6 |

With this noise, the medians do not show a real NTFS/Dev Drive difference. The work counters were the same in every round (for example, Detect: 1,500 dirs, 210,000 files and 600 owner lookups per op).

## Finding 6: real profiles cost 6x more per file

| Fixture | Files | `clDetectItems` | Per file |
|---|---:|---:|---:|
| Synthetic appdata (300 identical apps) | 210,000 | 0.28 s | ~1.3 µs |
| Real shape (replayed profile, 16.97 GB sparse) | 811,125 | 7.07 s | ~8.7 µs |

On the real shape, a serial `WalkDir` with `Info` took 16.5 s. Detect took 7.07 s, because it walks in a pool of 8. It found 356 items.

The synthetic tree hides this per-file cost. Possible causes, none checked yet:
- larger directories,
- deeper paths,
- the owner lookups,
- a tree too large for the file cache.

## CV-SCAN-5: where a real scan spends its time (28 Dec 2026)

Same laptop, on AC power. Base is `main` at `fa936b9`. One command at a time, old and new build in turn, three rounds.

**The computer was not idle.** No `go test`, benchmark or `robocopy` process ran before any of these runs. But other programs (node, WMI, Teams, Defender and others) used 5.5 to 6.8 of the 12 logical CPUs during every run. CPU load just before a run was 27% to 81%. They were not stopped, because they belong to the user. The old and the new build had the same conditions.

| Command | Before, 3 runs (s) | After, 3 runs (s) | Median | Factor |
|---|---|---|---|---:|
| `scan` | 94.2, 80.0, 83.0 | 29.8, 34.8, 30.5 | 83.0 → 30.5 | 2.7 |
| `scan --json` | 82.7, 85.8, 91.4 | 29.6, 29.1, 36.8 | 85.8 → 29.6 | 2.9 |
| `clean` (dry run) | 67.4, 66.4, 73.1 | 28.0, 32.6, 26.0 | 67.4 → 28.0 | 2.4 |

Average cores busy: 0.93 to 1.04 before, 3.04 to 3.68 after.

The old numbers (18 Dec: 42 s, 48 s, 46 s) and the CV-SCAN-6 numbers (Temp alone about 120 s) used other data. On 28 Dec the Temp folder had no sparse files. It had 87,000 files in 231,000 folders. 158,000 of these folders are empty leftovers in `%TEMP%\cleanvibe-shape-7e69da9d2f96`, a fixture of this repo. After the change, `scan` is faster than the 42 s of 18 Dec, but the two numbers are not comparable.

### Phases before the change

`TestScan_Phases` with the timing marks added to the old code, 104.4 s in total:

| Phase | Seconds | Share |
|---|---:|---:|
| rule `temp-user` | 73.8 | 70.7% |
| detect: find folders | 9.1 | 8.7% |
| rule `nuget-packages` | 8.1 | 7.8% |
| rule `npm-cache` | 4.7 | 4.5% |
| rule `go-mod-cache` | 3.5 | 3.4% |
| detect: measure and owner programs | 3.1 | 2.9% |
| all other phases | 2.1 | 2.0% |

### What the time is

- **Opening folders, not reading files.** One folder costs about 0.2 to 0.5 ms, also when it is empty. The open is the largest part (0.06 to 0.18 ms). About 90% of the CPU time is kernel time. The disk was almost not read (0 to 1 MB per walk).
- **One worker did it all.** A rule walked its folder with one goroutine, so Temp took 74 s on one core.
- **Work done twice.** The detect step searched folders that a rule had already measured, and then dropped the hits.

### Ideas from the ticket

| Idea | Result |
|---|---|
| One large folder that a pool of top-level folders cannot split | True, and the largest cost. Fixed: walks now split at every folder (`fanOut`). |
| The same folder walked by a rule and by detect | True. Fixed: detect does not enter a folder that a rule covers. |
| `FindFirstFileEx` with `FindExInfoBasic` and large fetch | No gain. 0.23 to 0.37 ms per folder against 0.17 to 0.44 ms for `os.ReadDir`, inside the noise. Not used. |

### Why it stays below 4 cores

More workers do not help. `scan --only temp-user` with other numbers of extra goroutines (67 s before the change, one run each unless noted):

| Extra goroutines | Wall (s) | Cores busy |
|---:|---:|---:|
| 8 | 21.3 | 3.25 |
| 16 | 23.0 | 3.47 |
| 32 (two runs) | 23.4, 27.2 | 3.41, 3.06 |
| 64 | 21.7 | 3.95 |

A bare walk in a separate program (only open, list, close) also stayed at 1.9 to 3.5 cores with 4 to 24 extra goroutines. In a sample of one scan, 2.5 CPUs were still idle. So the goroutines wait inside Windows, not in CleanVibe code. Which lock or filter driver they wait for is not known: that needs a kernel trace on an idle computer.

### Each timing run

"others" is the CPU use of all other programs during the run. The last field is the idle check before the run.

```
09:39:53 base-scan      wall    94.2 s  cpu    87.8 s (kernel 89%)  cores 0.93  load before 36%  others 6.8 cores  test/bench/robocopy: none
09:40:26 new-scan       wall    29.8 s  cpu   106.3 s (kernel 87%)  cores 3.57  load before 32%  others 5.9 cores  test/bench/robocopy: none
09:41:52 base-json      wall    82.7 s  cpu    85.4 s (kernel 89%)  cores 1.03  load before 44%  others 5.6 cores  test/bench/robocopy: none
09:42:24 new-json       wall    29.6 s  cpu   100.6 s (kernel 88%)  cores 3.40  load before 37%  others 6.4 cores  test/bench/robocopy: none
09:43:35 base-clean     wall    67.4 s  cpu    66.0 s (kernel 90%)  cores 0.98  load before 63%  others 5.6 cores  test/bench/robocopy: none
09:44:06 new-clean      wall    28.0 s  cpu    99.3 s (kernel 89%)  cores 3.55  load before 61%  others 6.2 cores  test/bench/robocopy: none
09:45:29 base-scan      wall    80.0 s  cpu    82.4 s (kernel 90%)  cores 1.03  load before 73%  others 5.8 cores  test/bench/robocopy: none
09:46:07 new-scan       wall    34.8 s  cpu   109.5 s (kernel 88%)  cores 3.14  load before 62%  others 6.7 cores  test/bench/robocopy: none
09:47:36 base-json      wall    85.8 s  cpu    86.1 s (kernel 89%)  cores 1.00  load before 42%  others 6.3 cores  test/bench/robocopy: none
09:48:08 new-json       wall    29.1 s  cpu   107.1 s (kernel 88%)  cores 3.68  load before 81%  others 6.3 cores  test/bench/robocopy: none
09:49:17 base-clean     wall    66.4 s  cpu    65.7 s (kernel 90%)  cores 0.99  load before 57%  others 5.5 cores  test/bench/robocopy: none
09:49:53 new-clean      wall    32.6 s  cpu    98.9 s (kernel 88%)  cores 3.04  load before 27%  others 6.7 cores  test/bench/robocopy: none
09:51:19 base-scan      wall    83.0 s  cpu    86.6 s (kernel 89%)  cores 1.04  load before 59%  others 6.0 cores  test/bench/robocopy: none
09:51:52 new-scan       wall    30.5 s  cpu   103.1 s (kernel 87%)  cores 3.38  load before 36%  others 6.3 cores  test/bench/robocopy: none
09:53:27 base-json      wall    91.4 s  cpu    90.1 s (kernel 89%)  cores 0.99  load before 46%  others 6.7 cores  test/bench/robocopy: none
09:54:07 new-json       wall    36.8 s  cpu   115.8 s (kernel 87%)  cores 3.15  load before 41%  others 6.7 cores  test/bench/robocopy: none
09:55:23 base-clean     wall    73.1 s  cpu    71.9 s (kernel 89%)  cores 0.98  load before 70%  others 6.0 cores  test/bench/robocopy: none
09:55:52 new-clean      wall    26.0 s  cpu    84.1 s (kernel 88%)  cores 3.24  load before 39%  others 6.5 cores  test/bench/robocopy: none
```

### Phase check after the change

Two more runs of `TestScan_Phases`, other programs at about 9 cores (this includes the second scan of the test): 30.9 s and 46.4 s in total, `temp-user` 23.5 s (76%) and 30.0 s (65%). The phases add up to the wall time of the scan that they measure. The same test also runs `cleanvibe scan` as its own process. That took 55.5 s and 41.0 s. The difference goes in both directions, so it is background load, not a missing phase.

## What to do next

Ordered by value. Items 1–3 make the next measurements valid. Items 4–5 are investigations to do after items 1–3, on a quiet machine.

1. **Correct G3.** Remove "Defender noise" as the cause. Name the real cause: other processes took 64% of the CPU. Remove the Defender exclusion step and the Dev Drive comparison from the plan, because they cannot change the scan numbers.
2. **Make `bench.ps1` refuse a busy machine.**
   - Sample total CPU for about 3 s before the run. Stop the run, or mark it, when the load is above about 15%.
   - Write the top 5 processes by CPU into `meta.txt`.
   - Add a `cpu-ns/op` metric (user + kernel time from `GetProcessTimes`) next to wall time.
3. **Make the cold rounds cold.** With `CLEANVIBE_BENCH_COLD=1`, skip the counted op and the reference result, so the single timed op reads a cold tree.
4. **Find the kernel time.** Open `detect-ntfs.etl` in WPA: CPU Usage (Sampled) → Utilization by Process → Stack, under the benchmark process. Run the `GOGC=off` check. Do this before you write an optimization ticket.
5. **Explain the 6x per-file gap.** First compare the exact work counters (dirs, files and owners per op) between the synthetic and the real-shape fixture. The counters have no noise, so this check is free.
6. **Use more rounds.** Use `-Count 10` or more and benchstat. Compare the exact counters before you compare times.
7. **Dev Drive (optional).** A real Dev Drive comparison needs Defender performance mode on. That is a Defender security setting, so the machine owner decides.

## Files on disk

| File | Size | State | Value |
|---|---|---|---|
| `%TEMP%\cleanvibe-benchcold-ntfs.vhdx` | 8 GB | Kept | NTFS volume with the built fixture. Saves about 6 minutes of fixture build per `bench_cold.ps1` / `bench_trace.ps1` run. `bench_cold.ps1 -Fresh` rebuilds it. |
| `detect-ntfs.etl` (session scratchpad) | 3 GB | Kept | The kernel trace. Needed only for the WPA stack check (item 4). The scratchpad can be cleared, so copy it out to keep it. |
| `%TEMP%\cleanvibe-benchcold-devdrive.vhdx` | 50 GB | Deleted | `bench_cold.ps1 -DevDrive` makes it again (about 13 minutes with 3 rounds). |
| `dump.csv` (tracerpt text dump) | 16.5 GB | Deleted | Its sums are in a 190 KB `agg.json`. |
