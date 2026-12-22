# Scan benchmark evidence (CV-SCAN-4, known problem G3)

Runs of 18 Dec 2026 on a 12-core laptop (Intel i5-1235U: 2 P-cores, 8 E-cores, 12 logical CPUs), Windows 11, Go 1.27.

## Summary

- **Other programs took most of the CPU.** While the traced benchmark ran, other processes took 64% of all CPU samples.
- **Defender did not scan the fixture.** Defender opened 0 fixture files. The scan reads only metadata, so Defender has nothing to scan. G3's "Defender noise" theory is wrong for the scan.
- **The "cold" rounds are not cold.** Each benchmark leaf runs a counted op first, and that op warms the tree before the timed op.
- **The scan cost is kernel time.** Of the benchmark's CPU samples, 73% are in `ntoskrnl.exe` and only 19% are Go user code. pprof sees only the 19%.
- **Rounds of the same leaf differ by up to 4.5x.** With this noise, 3 rounds are not enough.
- **Real profiles cost 6x more per file than the synthetic tree.** Real shape: ~8.7 µs/file. Synthetic tree: ~1.3 µs/file.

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
