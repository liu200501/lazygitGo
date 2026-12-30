# Large-repository performance evidence

## Scope and outcome

Baseline: `45cc31a3224f4de6020306f52c592eeadd01271e` (`main`). Benchmarks were committed separately as `1e3408a`, then only measured performance paths were changed:

- `69d9b89`: stream NUL-delimited numstat records and reject canceled cache waiters before another Git read;
- `20f5d27`: cancel obsolete worktree/commit reads, reject A-B-A publications with request tokens, and skip rebuilding an unchanged quiet textual patch.

There is deliberately **no** new Snapshot or Session caching layer, no general pagination/session rewrite, no sparse-view semantic rewrite, and no principal-list renderer replacement. A proposed combined `git diff --raw --numstat` CommitFiles read was benchmarked and reverted because it did not improve time and increased allocated bytes. It is not present in the final code.

The historical repository comparisons below are on this checkout's Linux/amd64 host (Intel Core Ultra 7 265), Go 1.27.3, Git 2.43.0. They are **local comparisons, not cross-machine speed claims**. Benchmarks have no hard latency or percentage-improvement CI assertions.

## Real fixture and stage boundaries

The opt-in benchmarks use an ordinary non-bare Git repository, not a fake filesystem or synthetic Session:

- 12,000 tracked files beneath `tree/`, plus `history.txt` and `long.go` (the root `CommitFiles` result has 12,002 entries);
- 512 ordinary subsequent history commits, then one long-hunk commit (514 commits including the root and long commit);
- an edit to every one of the 12,000 `tree/` files for `CoreSnapshot` status/numstat;
- 8,000 generated Go declarations per side in `long.go`, with a real **1,309,914-byte** patch and one large hunk.

`LAZYGITAPP_PERF_REPO` points at a reusable fixture. If it names a non-existent repository, the benchmark creates it; if unset, it uses a temporary repository. The measured loops reuse exactly the same stored fixture for old and new code. If supplying an existing path, it must have the fixture shape described above, since benchmarks select its root, latest commit, and dirty worktree by content.

Costs are intentionally separate:

| Stage | Final after median | What it includes |
| --- | ---: | --- |
| `LongHunk_GitReadOnly` | 6.44 ms | `Session.CommitFileDiff` and real Git output only |
| app `ParsePatchOnly` | 0.474 ms | `editor.ParsePatch` only |
| repository `MyGoSetPatchOnly` | 1.94 ms | MyGo buffers, ropes and `DiffState.SetPatch`, no `ParsePatch` |
| app `BuildDiffState_ParsePlusMyGo` | 3.34 ms | `ParsePatch`, `SetPatch`, moved-line annotations and app setup; do not add its stages again |
| repository `MyGoScrollingFrame` | 2.04 ms | headless MyGo rendering of an already-built state, 1,800 DIP viewport |
| `QuietRefreshSamePatch_GitExcluded` | 1.06 us | actual `requestQuietFileDiff`, immediate Session response, no Git wall time, unchanged state and no repaint |

The quiet benchmark reports `diff_bytes` as context but no MB/s, because the reuse path does not parse that byte stream. The Git-read benchmark remains separate: skipping a rebuild does not remove the required Git read.

## Benchmark order and statistical semantics

Baseline logs use `-benchtime=5x -count=3` for repository variants and `-benchtime=5x -count=3` for the initial app capture. Final app/quiet controls use `20x`, so raw allocations or timings across different warm-up counts are not treated as exact paired deltas.

Decision comparisons are:

1. **Parser component pair:** `split_original` then `streaming`, same real 300,031-byte / 12,002-numstat-file output, within the final benchmark. The original split implementation exists only in `_test.go` as a benchmark control.
2. **Saved old/new binaries:** A is a test binary built at `45cc31a` plus benchmark-only `1e3408a`; B contains the final production changes. `A1 B1 A2 B2 A3 B3` runs the same variants, each with `-test.count=3`.
3. **Core order control:** `A1 B1 B2 A2 A3 B3 B4 A4` (ABBA twice), three benchmark repetitions in each run, to balance predecessor/order effects.
4. **Quiet after-only product-path benchmark:** it is compared with the original complete builder cost control, not represented as a full old/new Git+UI end-to-end ratio. Git is excluded explicitly.
5. `same_position_control` precedes `scroll_distinct`; it demonstrates cache/no-op cost but is not a scroll-speed result.

Reported medians are sample medians, ranges include every sample; they are not confidence intervals. Repeated noisy captures with concurrent unrelated Go suites were rejected for decision-making. The final interleaved logs were captured without another active Go test process.

## What changed and what did not

### Numstat and Snapshot reads

Same real 12k-file numstat component, final three-run pair:

| Variant | Median ns/op | Range | B/op | allocs/op |
| --- | ---: | --- | ---: | ---: |
| original strings split | 1,244,358 | 1,193,795–1,405,565 | 2,082,163 | 12,086 |
| streaming NUL scanner | 844,093 | 718,937–874,864 | 1,308,328 | 81 |

This is direct evidence for the retained parser change. It reduces temporary record allocation without changing binary/rename/path handling, order, or values.

End-to-end Git wall time is not given an invented improvement percentage:

- Baseline `CoreSnapshot`: 648 ms median (599–742 ms); final capture: 587 ms (585–612 ms). Those runs had different surrounding load, so they are not a causal speedup claim.
- Balanced ABBA `CoreSnapshot`: A 557 ms median (546–586 ms), B 567 ms (528–582 ms), 12 samples each. Ranges overlap; the correct conclusion is **no clear wall-time advantage or regression**, while streaming reduces parser cost and allocation work.
- `DetailsSnapshot` cold numstat stayed approximately 71 ms.
- Interleaved root `CommitFiles`: A 30.45 ms median, B 30.82 ms, with overlapping ranges. Allocated bytes in the final interleave changed from about 6.68 MB to 5.91 MB and allocations from about 24.4k to 12.4k. The combined-read alternative was removed because its time did not improve and its bytes rose to about 8.2 MB.

### RecentCommits / requestMoreCommits

Warm-total reads (so numstat cache hits do not hide the log read) still use the existing `limit+skip` behavior. Final samples were approximately 12.6 ms at skip 0 and 17.8 ms at skip 480. Interleaved A/B ranges overlap. The measured allocation growth with skip is real, but the upstream `GetCommitsOptions` at the pinned Lazygit revision has no paging `Skip` field. Replacing the loader's all-ref filters, rebase handling, hash pools and ordering merely to chase that allocation would be a broad session rewrite, not a narrow evidence-backed change. **No RecentCommits production optimization was retained.** Existing page order, totals and `EndReached` behavior remain under their original tests.

### Principal commit list / lazy-visible statistics

The real app view is benchmarked with 20,000 commits and a 1,800 DIP-high viewport. `scroll_distinct` walks non-adjacent screens with stride 997; it is not a short-screen, same-frame cached benchmark. Both baseline and final report `lazy_visible_rows=29` and `total_commits=20000` on the final viewport. A same-position control costs roughly 0.77 ms and must not be substituted for scrolling.

Final interleaved `scroll_distinct` results: A 10.289 ms median (9.459–10.894 ms), B 10.219 ms (9.337–10.579 ms), nine samples each. This is parity, not a renderer speedup. Focused baseline pprof attributed most list time to text shaping/layout and normal visible row construction; there was no sufficient evidence for a special principal-list paint rewrite, so no such rewrite was retained.

### Cancellation, ABA and no repaints

The old behavior had publication guards but did not cancel obsolete CommitFiles/CommitFileDiff reads and could accept an old result after selection A-B-A because only hash/path identities were compared. Worktree diff publication already had generations, but replacement did not cancel the previous read.

The final code uses request-scoped contexts plus monotonic tokens. Selecting a new commit/file or resetting details cancels obsolete work. Even a Session that ignores cancellation cannot publish an old A result into a new A selection. Stale/canceled callbacks return `false` through `updateChanged`, so they do not request a full repaint. A directory selection also cancels its former diff read.

Before the change, four tests failed (missing cancellation, CommitFiles ABA and CommitDiff ABA), while the same-patch/no-repaint guard already passed. The final tests pass both normally and under `-race`. Commit activities and ordinary repository writes were not changed.

### Quiet unchanged patches / long hunks

Originally, quiet worktree refresh called `buildDiffState` before its UI publication callback compared the raw patch and discarded identical output. `RepeatedBuildSamePatch` remains as an explicit two-build cost control (about 6.81 ms for two final builds). The final `QuietRefreshSamePatch_GitExcluded` runs the actual request path and waits every publication, costing about 1.06 us, preserving the exact state pointer and all 1,309,914 patch bytes, with no repaint.

The shortcut is narrow: quiet mode, same key/generation and same kind/full patch bytes, with an existing textual `DiffState`. Binary/media and patchless paths keep their original behavior. Initial builds, moved-line annotations, scrolling geometry, hunk order, old/new buffers and patch export bytes were not changed.

There was no `SparseBuildDiffState` symbol at baseline. The measured initial builder and long-hunk scroll path did not justify introducing a new sparse public state model with lazy-geometry semantics. **No speculative `SparseBuildDiffState` rewrite or lazy-visible diff annotation change was added.**

## Implementation and regression-test entry points

The retained streaming readers are in
[`internal/repository/commit_stats.go`](../internal/repository/commit_stats.go)
and [`internal/repository/session.go`](../internal/repository/session.go);
cache/cancellation and parser regressions are checked in
[`internal/repository/commit_stats_test.go`](../internal/repository/commit_stats_test.go).
The request cancellation, monotonic A-B-A guards, and quiet unchanged-patch
reuse are in [`internal/app/actions.go`](../internal/app/actions.go) and
[`internal/app/view_history.go`](../internal/app/view_history.go), with
publication/state regressions in
[`internal/app/performance_regression_test.go`](../internal/app/performance_regression_test.go).
These links identify the measured code paths; they do not widen the benchmark
results above into a general application or `CoreSnapshot` speed claim. For
the ordinary History/Graph/Changes behavior, see
[Large repositories and refresh](guide.md#large-repositories-and-refresh).

## Opening a very large repository

The benchmarks above measure synthetic fixtures. This section measures the
loads a person waits for when opening a real, very large history.

**Subject.** The Linux kernel repository, cloned from
`https://github.com/torvalds/linux.git` at commit `15e8f9651c2027eaee7a0db01a8a219876f47287`:
1,509,958 commits, 97,399 tracked files, 957 tags, `.git` 6.6 GB.

**Build tested.** lazygitGo v1.39.1 plus commit `e9f4c7fd` ("read the History
list in Git's default order and use graph order only for the Graph"). Git
2.56.0, Go 1.27.3, macOS 27.2.1 on an Apple M3 Pro (12 cores, 18 GB of memory). Times are medians
of five runs in one process with the repository's files already in the
operating system's cache, so they are warm-cache figures. Cold-cache times
depend on the disk and are not given.

**Repeat it.**

```sh
git clone https://github.com/torvalds/linux.git
git -C linux commit-graph write --reachable   # what `git gc` does; a fresh clone has none
LAZYGITGO_BENCH_REPO=$PWD/linux go test ./internal/repository \
  -run TestLargeRepoTimings -v -count=1
```

The test, [`large_repo_bench_test.go`](../internal/repository/large_repo_bench_test.go),
only reads. It opens the repository through the same session the app uses,
with commit line counts deferred as the window does, and prints the first,
median and worst time of each step. Set `LAZYGITGO_BENCH_RUNS` to change the
five repetitions.

| Step | v1.39.1 | After `e9f4c7fd` |
| --- | ---: | ---: |
| Open the repository | 28 ms | 30 ms |
| Full snapshot (status, branches, tags, first commits) | 1.45 s | 0.81 s |
| First 300 commits | 735 ms | 79 ms |
| Next 300 commits (scroll) | 740 ms | 81 ms |
| 300 commits at depth 5,000 | 785 ms | 132 ms |
| Commits, files and first diff of the newest commit | 859 ms | 205 ms |
| First 300 commits in graph order (opening the Graph) | 730 ms | 753 ms |
| Search commit messages | 73 ms | 79 ms |
| Tip of every branch | 30 ms | 30 ms |
| File history of `Makefile`, first 300, without `--follow` | | 115 ms |
| File history of `Makefile`, first 300, with `--follow` | | 1.14 s |

The Go heap of the test process stayed at 13 to 26 MiB; Git runs as separate
processes whose memory is not counted. The "v1.39.1" column was measured with
the same test on the v1.39.1 code, with a commit-graph file present.

**What is timed.** The test calls the repository session the app uses, so each
step is the `git` process plus lazygitGo's parsing of its output. It does not
include drawing the window. Plain `git` on the equivalent command (median of five
runs, same machine): first 300 commits 60 ms, 300 at depth 5,000 44 ms,
`--topo-order` 758 ms, `git log -300 -- Makefile` 79 ms. The rows after
`e9f4c7fd` were measured at commit `4d0ba8f2`; the file history rows are new.

**File history.** The drawer no longer uses `--follow`, which loses older names
where branches cross and took 400 s for one renamed documentation file. It opens
with the exact-path log and, in the background, traces the file's earlier names
and logs all of them together. On a Linux kernel clone of 1.5 million commits
that second read took 4 to 12 s for the files tried (macOS, one run each).
The two `Makefile` rows above were measured before this change.

**What dominated.** Git has to walk the whole history to put every parent
after its children (`--topo-order`). That walk, not parsing or drawing, was
the cost: 730 ms with a commit-graph file, against 79 ms for the same
command in Git's default newest-first order (on a 20-core Linux machine it was
2.1 s against 30 ms, and 9.4 s without a commit-graph file). The lists and
snapshots now read in the default order. Opening the Graph switches the
session to graph order and re-reads the pages already loaded, so the Graph
still pays that cost, once per repository session.

**Limits.** In the default order, a commit dated earlier than its parent (a
skewed clock) is listed after that parent in the History list. The Graph always
uses graph order. One repository on one machine is not a claim about any
other; a repository with thousands of branches or very wide trees will spend
its time elsewhere.

### macOS and Windows, December 2026

Kernel checkouts on two machines: the median of five runs after one warm-up, with a warm cache.

| | macOS | Windows |
| --- | --- | --- |
| Machine | MacBook, Apple M3 Pro (12 cores, 18 GB), macOS 27.2.1 | PC, AMD Ryzen 7 9800X3D (8 cores, 32 GB), Windows 11 |
| lazygitGo | `2811a02c`; Flit `6f896f34` with the `FLT3` index changes | `bd6f4a4a`; memory table `584821ae`; Flit `0aa002bc` |
| Git, Go | 2.56.0, 1.27.3 | 2.51.0, 1.27.3 |
| Kernel commit | `ce2a5e4ba8a6` (1,513,565 commits, 97,555 tracked files); Flit `19ccdec18fd3` (98,370 tracked files) | `204d9a62039b` (1,528,142 commits, 98,139 tracked files) |
| Commit-graph | `git commit-graph write --reachable` | `git commit-graph write --reachable` |

The two columns differ in lazygitGo version and kernel commit as well as in system, so they do not compare the systems alone.

**Load times.** From asking the repository layer for the data to having it parsed and ready to show. Drawing the window is not included.

| Step | macOS | Windows |
| --- | ---: | ---: |
| Open the repository | 25 ms | 121 ms |
| Load the first 300 commits in History | 31 ms | 113 ms |
| Scroll to the next 300 commits | 31 ms | 114 ms |
| Load 300 commits at depth 5,000 | 140 ms | 267 ms |
| Search commit messages | 64 ms | 75 ms |
| Load the newest commit, its files and the first file’s diff | 165 ms | 270 ms |
| Open the Graph (300 commits in topological order, first open) | 726 ms | 1.02 s |
| Load the first 300 commits for `Makefile` | 150 ms | 263 ms |

**Fewer waits on Windows (2026-12-25).** The same Windows machine and test, on kernel commit `a79543c10b20` (1,531,081 commits), before and after two changes: reads that do not depend on each other run side by side, and the Graph starts from `HEAD` and the refs not merged into it instead of from every ref. The two builds ran alternately, twice each; the figures are from the first of the runs.

| Step | `e6e3565f` | After |
| --- | ---: | ---: |
| Open the repository | 123 ms | 77 ms |
| Full snapshot, median | 795 ms | 402 ms |
| First 300 commits, first read | 193 ms | 114 ms |
| First 300 commits, read again | 118 ms | 41 ms |
| Open the Graph, first open | 1.02 s | 263 ms |
| `Makefile` history under all its names, first read | 1.97 s | 1.67 s |

To put parents after their children, Git walks down to the oldest commit it starts from, and an old release tag is very old. Leaving out the merged tags gives the same list. This needs a commit-graph file and Git 2.41 or later. A repository with an old branch that was never merged still pays for the long walk.

**Memory.** The same repository, driven through the app's own pages in a test window with the app's garbage-collector setting (`GOGC=50`). The figure is what the status bar shows: the Go heap, stacks and runtime of the lazygitGo process, without the `git` processes it starts.

| Step | macOS | Windows |
| --- | ---: | ---: |
| Overview, with contributors and activity | 88 MB | 31 MB |
| Repository open (Code page, last file restored) | 96 MB | 79 MB |
| History, first page | 99 MB | 88 MB |
| History scrolled to 351,200 commits | 142 MB | 117 MB |
| History scrolled to 851,200 commits | 142 MB | 118 MB |
| After leaving History for Code | 103 MB | 90 MB |

Each page of history reads only the commits after the ones shown. Leaving History or the Graph stops the read at once, keeps the newest 1,000 rows and gives the rest back, so the memory drops within seconds.

## Bulk changes with the Safety Journal, December 2026

How long the bulk actions of the Changes page take on 3,000 changed files, with
the Safety Journal off and at its Full level, and how long undoing each takes.

**Subject.** A Linux kernel checkout at `19ccdec18fd3` with 98,370 tracked
files. Before every action 2,400 files under `drivers/` are edited and 600
untracked files are added. Host: Apple M3 Pro, 18 GB, macOS 27.2, Git 2.56.0,
local APFS disk.

"Before" is the code before `20728a33`, "after" is that commit. Times are in
seconds.

| Action | Off, before | Off, after | Full, before | Full, after | Undo, before | Undo, after |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Stage all | 1.83 | 0.50 | 2.28 | 0.93 | 0.22 | 0.21 |
| Stage 3,000 chosen files | 3.08 | 1.76 | 3.47 | 2.15 | 0.22 | 0.21 |
| Unstage 3,000 chosen files | 2.11 | 2.28 | 2.64 | 2.83 | 0.22 | 0.22 |
| Discard | 1.00 | 1.02 | 35.06 | **10.42** | 30.33 | **5.51** |
| Discard, all staged | 3.27 | 3.42 | 33.45 | **10.66** | 30.23 | **5.78** |
| Stash 3,000 chosen files | 36.93 | **2.01** | 67.74 | **9.10** | 30.62 | **5.58** |
| Stash everything | 3.56 | 1.76 | 34.79 | **9.18** | 30.21 | **5.64** |
| Pop the stash | 1.57 | 1.44 | 34.55 | **10.20** | 27.31 | **6.67** |
| Commit | 1.21 | 1.72 | 34.74 | **7.06** | 13.04 | **5.08** |

Each figure is **one run**, not a median. Differences of a second or so are not
evidence of a change: the command behind Stage all, for one, is the same before
and after. The bold figures are the ones the changes below account for.

What took the time, and what changed:

- **A recovery point read every file.** Hashing all 98,370 took about 15 s. Git
  now says which files differ from the index, in about 0.1 s, and only those are
  read. A file that a filter, line-ending or encoding rule converts is still
  read, as are all of them when `core.autocrlf` is on.
- **An undo touched every file.** It set each file's mode, changed or not, and
  rebuilt the index from empty, so Git then read the whole repository again. It
  now changes only what differs. Restored files are written in parallel and
  still synced; on macOS the drive's cache is flushed once rather than per file.
- **Stashing chosen files ran one `git hash-object` per file**, with the journal
  off too. One process now hashes them all.
- **The same facts were read again** within one action: saved index objects,
  symbolic links and the recovery point just written. They are now remembered.
- **Thousands of paths went on the command line** when staging, unstaging or
  stashing chosen files. They now go to Git in a file, since Windows allows a
  command line only 32 KB.

What remains at the Full level is mostly looking through the whole repository
twice before the action and twice after it. The second look each time catches a
file that another program changed while it was being saved, so it was kept.

These figures do not cover Windows, Linux or SSH workspaces. Over SSH, files are
still examined one at a time. They also leave out the window's own refresh after
an action.

To repeat the measurement, give it a **throwaway copy**: it resets the
repository and removes its untracked files. On APFS, `cp -c` copies without
using more space.

```sh
cp -cR ../linux /tmp/linux-journal
LAZYGITAPP_JOURNAL_REPO=/tmp/linux-journal LAZYGITAPP_JOURNAL_SCALE=3000 \
  go test ./internal/repository -run '^TestSafetyJournalScale$' -count=1 -v -timeout 30m
```

`LAZYGITAPP_JOURNAL_ONLY="discard files"` limits it to the actions whose name
contains that text.

## Flit code search

Measured on 2026-12-24 with Go 1.27.3 on an Apple M3 Pro running macOS 27.2.1. The tested working tree was based on `6f896f34` and included the uncommitted `FLT3` index changes. Times are medians of five measured runs after one warm-up per operation.

| Fixture | Indexed files | Build to ready | Cache | Peak process RSS |
| --- | ---: | ---: | ---: | ---: |
| Linux kernel | 98,218 | 12.67 s | 123.0 MB | 530.8 MiB |
| 14 logs of about 150 MiB each | 14 | 2.66 s | 34.9 MB | 138.8 MiB |
| Single-line JSON, about 150 MiB | 1 | 421 ms | 2.61 MB | 99.7 MiB |

### Linux kernel queries

| Query | Case | Matches | Files | First 500 | All results |
| --- | --- | ---: | ---: | ---: | ---: |
| `spin_lock_irqsave` | match | 16,019 | 3,455 | 13.4 ms | 71.1 ms |
| `dma_alloc_coherent` | match | 2,009 | 848 | 33.9 ms | 51.1 ms |
| `TODO` | match | 6,484 | 3,205 | 13.1 ms | 62.4 ms |
| `prompt` | ignore | 1,122 | 333 | 219.9 ms | 278.6 ms |
| `properties` | ignore | 38,914 | 9,095 | 16.6 ms | 249.4 ms |
| `内存管理` | ignore | 47 | 24 | — | 11.6 ms |
| `错误` | ignore | 513 | 110 | 12.3 ms | 13.0 ms |
| `CPU 的` | ignore | 9 | 8 | — | 10.7 ms |
| `müller` | ignore | 4 | 3 | — | 10.3 ms |
| `привет` | ignore | 0 | 0 | — | 9.6 ms |
| `spin_(lock\|unlock)_irqsave` | match, regex | 16,019 | 3,455 | 14.7 ms | 118.2 ms |
| `static .*_probe\(` | match, regex | 11,195 | 9,844 | 25.5 ms | 259.3 ms |
| `错误\|内存` | match, regex | 1,970 | 189 | 11.9 ms | 16.1 ms |

The kernel worktree at `19ccdec18fd3` had 98,264 tracked regular paths, and Git reported 13 modified paths. The total indexed includes 11 files with block indexes. This run used the engine directly without the editor's optional folder exclusions.

Separate `git grep` literal searches that ignored case gave the same match and file totals for `TODO` (8,750 in 3,621 files), `prompt`, `properties`, `内存管理`, `错误` and `CPU 的`.

The first engine (`FLT1`) was measured with `FLT2` on the same machine and checkout, ignoring case except for `spin_lock_irqsave`. Both engines returned the same totals.

| Query | `FLT1`: all results | `FLT2`: all results |
| --- | ---: | ---: |
| `spin_lock_irqsave` | 119.5 ms | 69.1 ms |
| `TODO` | 1,991.3 ms | 102.5 ms |
| `prompt` | 422.7 ms | 275.4 ms |
| `properties` | 1,759.3 ms | 242.5 ms |
| `内存管理` | 4,610.4 ms | 11.0 ms |
| `内存` | 3,836.4 ms | 13.2 ms |
| `错误` | 3,830.9 ms | 12.3 ms |
| `CPU 的` | 3,822.8 ms | 10.2 ms |

The `FLT1` index took 104.8 MB on this checkout.

`FLT3` folds every letter with another case, not only ASCII, and tests a regular expression only on lines that hold its fixed text. `FLT2`, as committed in `6f896f34`, was measured with the same test. Both returned the same totals.

| Query | `FLT2`: all results | `FLT3`: all results |
| --- | ---: | ---: |
| `müller`, ignoring case | 685.7 ms | 10.3 ms |
| `привет`, ignoring case, no matches | 6,182.5 ms | 9.6 ms |
| `spin_(lock\|unlock)_irqsave`, regex | 266.7 ms | 118.2 ms |
| `static .*_probe\(`, regex | 436.0 ms | 259.3 ms |
| `错误\|内存`, regex | 2,450.2 ms | 16.1 ms |
| `Timeout[A-Z]xception`, regex, 2.05 GiB of logs | 3,150.3 ms | 41.1 ms |

After a search, comparing the size and times of all 98,264 files with the index took **120 ms** in the background, with the OS cache warm.

### Large-file queries and append refresh

| Fixture | Hits | Match case | Ignore case |
| --- | ---: | ---: | ---: |
| 2.05 GiB of logs | 14 | 25.3 ms | 112.7 ms |
| Single-line JSON | 1 | 0.35 ms | 2.98 ms |

Refreshing the first log after a 1 MiB append took **73.3 ms**. The index reuses unchanged filters but still reads the file to verify each block. Refresh time therefore depends on the existing log size as well as the append size.

### Windows results

Measured on 2026-12-24 with Go 1.27.3 and `CGO_ENABLED=0` on an AMD Ryzen 7 9800X3D (8 cores, 32 GB) running Windows 11, at `0aa002bc` (`FLT3`). The kernel worktree was at `204d9a62039b`, with 98,139 tracked regular paths, 13 of them reported as modified by Git. Defender real-time protection was reported as off, and ordinary desktop applications were open. The method is the same as on macOS, but the machine and kernel commit differ, so the results do not compare the systems alone.

| Fixture | Indexed files | Build to ready | Cache | Peak working set |
| --- | ---: | ---: | ---: | ---: |
| Linux kernel | 98,091 | 19.31 s | 119.6 MB | 515 MiB |
| 14 logs of about 150 MiB each | 14 | 3.01 s | 34.9 MB | 129.8 MiB |
| Single-line JSON, about 150 MiB | 1 | 418 ms | 2.61 MB | 80.6 MiB |

| Query | Case | Matches | Files | First 500 | All results |
| --- | --- | ---: | ---: | ---: | ---: |
| `spin_lock_irqsave` | match | 16,000 | 3,456 | 23.8 ms | 207.4 ms |
| `dma_alloc_coherent` | match | 2,010 | 849 | 70.8 ms | 139.3 ms |
| `TODO` | match | 6,467 | 3,201 | 21.1 ms | 218.4 ms |
| `prompt` | ignore | 1,118 | 329 | 390.2 ms | 513.2 ms |
| `properties` | ignore | 38,831 | 9,076 | 25.9 ms | 456.3 ms |
| `内存管理` | ignore | 45 | 23 | — | 18.1 ms |
| `错误` | ignore | 511 | 108 | 16.7 ms | 22.9 ms |
| `CPU 的` | ignore | 9 | 8 | — | 17.2 ms |
| `müller` | ignore | 4 | 3 | — | 16.9 ms |
| `привет` | ignore | 0 | 0 | — | 14.7 ms |
| `spin_(lock\|unlock)_irqsave` | match, regex | 16,000 | 3,456 | 23.5 ms | 224.1 ms |
| `static .*_probe\(` | match, regex | 11,189 | 9,837 | 47.6 ms | 461.8 ms |
| `错误\|内存` | match, regex | 1,960 | 187 | 14.7 ms | 31.8 ms |

Separate `git grep` searches with the same case setting gave the same match and file totals for all 13 queries.

| Fixture | Hits | Match case | Ignore case |
| --- | ---: | ---: | ---: |
| 2.05 GiB of logs | 14 | 35.6 ms | 96.3 ms |
| Single-line JSON | 1 | 2.00 ms | 3.62 ms |

The regex `Timeout[A-Z]xception` took **46.2 ms** over the logs. Refreshing the first log after a 1 MiB append took **90.2 ms**. The background check of file sizes and times after a search took **1.12 s**.

The first engine (`FLT1`, `7994e33e`) was measured earlier on the same PC and kernel commit. Its index was ready in 21.3 s and took 100.8 MB.

| Query | `FLT1`: first 500 | `FLT3`: first 500 | `FLT1`: all results | `FLT3`: all results |
| --- | ---: | ---: | ---: | ---: |
| `spin_lock_irqsave` | 23.5 ms | 23.8 ms | 271.1 ms | 207.4 ms |
| `dma_alloc_coherent` | 81.6 ms | 70.8 ms | 169.2 ms | 139.3 ms |
| `TODO` | 270.4 ms | 21.1 ms | 3,224.4 ms | 218.4 ms |
| `prompt` | 597.0 ms | 390.2 ms | 796.3 ms | 513.2 ms |

### Reproducing the measurements

The opt-in [TestFlitPerformance](https://github.com/FleetingEcho/flit/blob/main/performance_test.go) runs in a separate test process per fixture. On macOS, run these commands at the root of the [flit](https://github.com/FleetingEcho/flit) repository with the Linux checkout in `../linux`. Allow about 3 GiB of free space for generated data in addition to Go's build cache. The kernel checkout is only read.

```sh
export FLIT_ROOT="$(cd ../linux && pwd -P)"
export GIT_OPTIONAL_LOCKS=0
work=$(mktemp -d)
CGO_ENABLED=0 GOWORK=off go test -c -o "$work/flit.test" .
for fixture in kernel logs json; do
  FLIT_PERF="$fixture" /usr/bin/time -l "$work/flit.test" \
    -test.run '^TestFlitPerformance$' -test.v -test.count=1 -test.timeout=5m
done
```

On Windows, run the same test in PowerShell with the checkout in `..\linux`. This does not record peak memory.

```powershell
$env:FLIT_ROOT = (Resolve-Path ..\linux).Path
$env:GIT_OPTIONAL_LOCKS = '0'; $env:CGO_ENABLED = '0'; $env:GOWORK = 'off'
$test = Join-Path $env:TEMP 'flit.test.exe'
go test -c -o $test .
foreach ($fixture in 'kernel', 'logs', 'json') {
  $env:FLIT_PERF = $fixture
  & $test '-test.run=^TestFlitPerformance$' '-test.v' '-test.count=1' '-test.timeout=8m'
}
```

- **Build.** Start with an empty index directory for each build. Time the main build, opening and validating the live index, and waiting for all block indexes. File enumeration and fixture generation happen before timing. The OS file cache stays warm. Cache size sums file lengths in the index directory after the last build, including the manifest and all block indexes. MB means 1,000,000 bytes.
- **Query.** Use the live index with default relevance ranking and no editor boosts. Time to the first 500 includes verification, ranking and row construction. Total time starts at the same point and ends when all ranked rows are ready. Typing delay, rendering and count checks are outside the timer. The test checks per-file counts across runs. The kernel table says which queries match case. The synthetic queries use `ConnectionTimeoutException` with case matching and `connectiontimeoutexception` with case folding.
- **Large files.** Each synthetic file contains one `ConnectionTimeoutException` after 74 MiB of filler. The logs repeat a 32-byte line. The single-line JSON contains a string of repeated `x` characters. These sparse hits on repetitive input favor block filtering. A common term, or a regex without fixed text, can require reading most or all of a file.
- **Append.** Append 1 MiB to the first log before each refresh, including warm-up. Time from marking the change through publication of the refreshed blocks. This includes reading and verifying the old prefix. File writing and watcher debounce are outside the timer.
- **Memory.** Peak RSS is the maximum resident set size from macOS `/usr/bin/time -l`, converted from bytes to MiB. On Windows it is the peak working set of the test process (`PeakWorkingSet64`), read every 100 ms until exit. It covers the entire test process, including fixture generation, all builds, queries and any refreshes. It cannot isolate the memory cost of a single query.

<details>
<summary>Measured samples in run order: macOS</summary>

```text
kernel
build median=12.674935459s samples=[12.658736708s 12.765598333s 12.695402708s 12.665361s 12.674935459s]
fixture=kernel regular=98264 indexed=98218 blocks_files=11 cache_bytes=123014915
spin_lock_irqsave all median=71.148791ms samples=[71.112625ms 71.638584ms 72.024208ms 70.153375ms 71.148791ms]
spin_lock_irqsave matches=16019 files=3455 first500=13.445334ms samples=[13.445334ms 14.107ms 13.223667ms 13.420792ms 13.495875ms]
dma_alloc_coherent all median=51.060792ms samples=[50.464542ms 52.594333ms 50.723791ms 51.060792ms 52.045333ms]
dma_alloc_coherent matches=2009 files=848 first500=33.90525ms samples=[33.819542ms 34.834083ms 33.90525ms 33.656667ms 34.266708ms]
TODO all median=62.387916ms samples=[62.331417ms 62.473792ms 62.431958ms 62.387916ms 62.296875ms]
TODO matches=6484 files=3205 first500=13.084958ms samples=[13.256042ms 13.202875ms 13.084958ms 12.828375ms 12.7045ms]
prompt all median=278.563916ms samples=[274.427583ms 280.922375ms 278.563916ms 278.890667ms 271.872125ms]
prompt matches=1122 files=333 first500=219.923125ms samples=[215.317916ms 222.522375ms 219.923125ms 220.557583ms 212.463083ms]
properties all median=249.447166ms samples=[253.429875ms 246.720875ms 244.784ms 249.447166ms 252.499083ms]
properties matches=38914 files=9095 first500=16.597208ms samples=[17.416083ms 16.563125ms 16.633583ms 16.597208ms 16.3325ms]
内存管理 all median=11.588667ms samples=[11.789209ms 11.525167ms 11.374417ms 11.72375ms 11.588667ms]
内存管理 matches=47 files=24
错误 all median=12.981334ms samples=[12.981334ms 12.90275ms 13.219625ms 13.057292ms 12.853625ms]
错误 matches=513 files=110 first500=12.3155ms samples=[12.3155ms 12.19825ms 12.565917ms 12.381208ms 12.156667ms]
CPU 的 all median=10.663208ms samples=[10.377416ms 10.364334ms 11.335834ms 10.84475ms 10.663208ms]
CPU 的 matches=9 files=8
müller all median=10.262542ms samples=[10.250792ms 10.37925ms 10.262542ms 10.186333ms 10.618542ms]
müller matches=4 files=3
привет all median=9.582291ms samples=[9.582291ms 9.533375ms 9.764417ms 9.638542ms 9.550833ms]
привет matches=0 files=0
re:spin_(lock|unlock)_irqsave all median=118.16125ms samples=[118.916542ms 117.953333ms 118.283417ms 117.512584ms 118.16125ms]
re:spin_(lock|unlock)_irqsave matches=16019 files=3455 first500=14.653584ms samples=[14.653584ms 14.951417ms 15.305209ms 14.401792ms 14.568917ms]
re:static .*_probe\( all median=259.321ms samples=[259.162ms 259.321ms 262.06925ms 260.364542ms 256.873292ms]
re:static .*_probe\( matches=11195 files=9844 first500=25.519208ms samples=[25.026208ms 25.602792ms 25.948917ms 25.138ms 25.519208ms]
re:错误|内存 all median=16.067875ms samples=[15.717ms 16.621375ms 15.782041ms 16.11125ms 16.067875ms]
re:错误|内存 matches=1970 files=189 first500=11.934583ms samples=[11.934583ms 11.698042ms 12.174916ms 11.622917ms 12.115958ms]
check after a search median=119.593ms samples=[121.843875ms 119.593ms 119.200083ms 119.700958ms 119.274417ms]
556548096  maximum resident set size (bytes)

logs
build median=2.659333583s samples=[2.653237958s 2.6559335s 2.659333583s 2.66012075s 2.662275541s]
fixture=logs regular=14 indexed=14 blocks_files=14 cache_bytes=34871234
ConnectionTimeoutException all median=25.345166ms samples=[26.000333ms 25.345166ms 25.365417ms 25.336292ms 25.213292ms]
ConnectionTimeoutException matches=14 files=14
connectiontimeoutexception all median=112.669417ms samples=[112.483375ms 112.669417ms 112.734334ms 112.779458ms 112.046333ms]
connectiontimeoutexception matches=14 files=14
re:Timeout[A-Z]xception all median=41.071292ms samples=[42.111291ms 41.060625ms 41.337291ms 41.071292ms 41.033958ms]
re:Timeout[A-Z]xception matches=14 files=14
append refresh median=73.259333ms samples=[72.457666ms 72.7105ms 73.259333ms 73.68825ms 74.169833ms]
145522688  maximum resident set size (bytes)

json
build median=420.779542ms samples=[420.88075ms 421.1265ms 420.261333ms 419.780833ms 420.779542ms]
fixture=json regular=1 indexed=1 blocks_files=1 cache_bytes=2612770
ConnectionTimeoutException all median=353.833µs samples=[250.75µs 353.833µs 379.333µs 847.375µs 279.958µs]
ConnectionTimeoutException matches=1 files=1
connectiontimeoutexception all median=2.982333ms samples=[3.14925ms 2.982333ms 2.9355ms 3.396375ms 2.950459ms]
connectiontimeoutexception matches=1 files=1
104497152  maximum resident set size (bytes)
```

</details>

<details>
<summary>Measured samples in run order: Windows</summary>

```text
kernel
build median=19.3050394s samples=[19.3050394s 19.3502445s 19.3698657s 19.2857251s 19.2629336s]
fixture=kernel regular=98139 indexed=98091 blocks_files=11 cache_bytes=119648506
spin_lock_irqsave all median=207.4316ms samples=[208.3623ms 209.7109ms 204.5911ms 204.8354ms 207.4316ms]
spin_lock_irqsave matches=16000 files=3456 first500=23.7633ms samples=[23.9371ms 23.7633ms 21.7766ms 22.2385ms 25.1067ms]
dma_alloc_coherent all median=139.3473ms samples=[139.3473ms 138.7334ms 140.588ms 139.3698ms 135.3417ms]
dma_alloc_coherent matches=2010 files=849 first500=70.8115ms samples=[72.3107ms 72.1366ms 70.3602ms 70.8115ms 69.6244ms]
TODO all median=218.4137ms samples=[218.4137ms 217.0298ms 216.5721ms 218.8358ms 218.9523ms]
TODO matches=6467 files=3201 first500=21.0602ms samples=[22.3512ms 20.4952ms 21.0602ms 19.61ms 21.53ms]
prompt all median=513.22ms samples=[506.2645ms 522.7299ms 509.1672ms 513.22ms 516.6643ms]
prompt matches=1118 files=329 first500=390.2166ms samples=[390.2166ms 402.6462ms 390.1429ms 387.932ms 400.7388ms]
properties all median=456.2647ms samples=[466.2614ms 456.2647ms 450.1446ms 459.5185ms 455.2654ms]
properties matches=38831 files=9076 first500=25.9363ms samples=[25.9363ms 25.9006ms 24.7517ms 27.5922ms 27.5908ms]
内存管理 all median=18.0577ms samples=[17.173ms 19.0837ms 17.5586ms 18.0577ms 18.2275ms]
内存管理 matches=45 files=23
错误 all median=22.8744ms samples=[23.6924ms 24.3555ms 20.6381ms 22.8744ms 21.5773ms]
错误 matches=511 files=108 first500=16.7229ms samples=[18.0511ms 17.8453ms 15.5309ms 16.7229ms 15.4184ms]
CPU 的 all median=17.2229ms samples=[16.9747ms 17.482ms 17.2229ms 17.559ms 16.0746ms]
CPU 的 matches=9 files=8
müller all median=16.8893ms samples=[16.8893ms 17.1384ms 16.2947ms 16.3339ms 17.1527ms]
müller matches=4 files=3
привет all median=14.7065ms samples=[16.5327ms 14.6728ms 14.7065ms 14.5176ms 17.1519ms]
привет matches=0 files=0
re:spin_(lock|unlock)_irqsave all median=224.0731ms samples=[225.9529ms 223.4311ms 221.2883ms 226.6991ms 224.0731ms]
re:spin_(lock|unlock)_irqsave matches=16000 files=3456 first500=23.4866ms samples=[25.4277ms 22.6158ms 21.4425ms 25.5377ms 23.4866ms]
re:static .*_probe\( all median=461.7615ms samples=[461.1455ms 462.7892ms 472.1933ms 461.7615ms 459.0729ms]
re:static .*_probe\( matches=11189 files=9837 first500=47.5874ms samples=[47.0014ms 49.5957ms 46.8639ms 49.7022ms 47.5874ms]
re:错误|内存 all median=31.8238ms samples=[29.4451ms 29.5664ms 33.3846ms 32.9429ms 31.8238ms]
re:错误|内存 matches=1960 files=187 first500=14.6991ms samples=[14.6991ms 14.0211ms 14.7753ms 16.449ms 14.5423ms]
check after a search median=1.1199274s samples=[1.118199s 1.1223486s 1.1291674s 1.1199274s 1.1182093s]
peak working set 515 MiB

logs
build median=3.0097206s samples=[3.0264754s 3.0097206s 2.9866175s 3.0025649s 3.0170706s]
fixture=logs regular=14 indexed=14 blocks_files=14 cache_bytes=34870827
ConnectionTimeoutException all median=35.6304ms samples=[35.6499ms 35.6304ms 36.8855ms 33.7532ms 34.5879ms]
ConnectionTimeoutException matches=14 files=14
connectiontimeoutexception all median=96.3282ms samples=[95.046ms 97.2846ms 96.3282ms 94.9788ms 98.7763ms]
connectiontimeoutexception matches=14 files=14
re:Timeout[A-Z]xception all median=46.1566ms samples=[48.1933ms 45.2416ms 48.3189ms 45.1765ms 46.1566ms]
re:Timeout[A-Z]xception matches=14 files=14
append refresh median=90.2361ms samples=[89.8119ms 89.6901ms 90.2361ms 91.2296ms 91.5529ms]
peak working set 129.8 MiB

json
build median=417.7335ms samples=[421.7614ms 414.9174ms 418.9685ms 417.7335ms 416.6366ms]
fixture=json regular=1 indexed=1 blocks_files=1 cache_bytes=2612726
ConnectionTimeoutException all median=2.0043ms samples=[999.5µs 2.1126ms 1.3899ms 2.0043ms 2.0624ms]
ConnectionTimeoutException matches=1 files=1
connectiontimeoutexception all median=3.6192ms samples=[4.1039ms 3.618ms 3.6192ms 4.154ms 3.5928ms]
connectiontimeoutexception matches=1 files=1
peak working set 80.6 MiB
```

</details>

## Verification

Final successful checks:

```sh
go test ./... -skip 'SSH|OpenSSH' -count=1 -timeout=300s
go test -race ./internal/app ./internal/repository -run '<targeted cancellation/ABA/cache/publication tests>' -count=1 -timeout=120s
go tool mygo vet .
```

The all-package non-SSH suite passed, including existing behavior suites for snapshot files, CommitFiles/numstat totals, commit ordering/pagination, commit activities, diff hunk/state behavior and UI publication. The targeted race suite passed. MyGo vet passed.

An earlier unfiltered repository run reached four credential-dependent failures in `TestOpenSSHWorkspaceVisualRebasePlanRealOpenSSH`, `TestOpenSSHWorkspaceRealOpenSSH`, `TestOpenSSHWorkspaceRecoveryRealOpenSSH`, and `TestSSHUnbornBranchHistoryIsEmpty`, all during local OpenSSH handshake authentication. They are not represented as passing; final all-package verification explicitly excludes SSH/OpenSSH integration. No production SSH code was changed.
