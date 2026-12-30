# How Flit works

Flit is lazygitGo's built-in code search engine. It is written in Go, runs on Windows, macOS and Linux, and has no dependency on another search tool. Workspace search (`Ctrl+Shift+F`) uses Flit, for local repositories and SSH workspaces. This page explains what it does, why the index is small, and what happens between typing a query and seeing a result.

[中文版](flit-CN.md) · [Back to the README](../README.md#flit-code-search)

## The idea in one paragraph

Flit narrows the search before checking exact matches. Trigram lists rule out ordinary files. For text over 8 MiB, a separate index can rule out individual blocks. The matcher reads candidate content from disk and computes line numbers and byte columns. Unsaved tabs are searched in memory and shadow their on-disk files.

```text
Ordinary text (≤ 8 MiB) → trigram index → candidate files  ┐
Large file, literal     → block index   → candidate blocks ├→ verify → merge and rank
Large file, regex       → block filter → complete lines ───┤
Unsaved tab             → editor buffer ───────────────────┘
```

## 1. Trigrams

A trigram is any three consecutive bytes. The text `spin_lock` contains `spi`, `pin`, `in_`, `n_l`, `_lo`, `loc` and `ock`. If a file contains `spin_lock`, it must contain all seven of those trigrams, so any file missing one of them can be ruled out without being read.

All trigrams are stored case-folded under Unicode’s simple case folding: `A` and `a`, `É` and `é`, `Ж` and `ж`, `Σ`, `σ` and `ς` are each stored as one letter. One index therefore serves both case-sensitive and case-insensitive searches. The case-sensitive search checks the exact case later, in the matcher.

## 2. Keeping the index small

A classic trigram index stores a list of files for every trigram in the repository. That is large. Flit stores far less, in two tiers.

**Main tier: the rarest trigram per window.** For every window of seven bytes in a file, Flit looks at the five trigrams inside it and keeps only the one that is least common in the repository. A query is split into the same windows and picks the same trigram, so a long literal is found through a few very selective lists instead of dozens of common ones. The frequency table is built from a sample of the repository's own files when the index is created and is stored in the index, so a query always chooses the same trigram a file did.

**Short tier: complete lists for common trigrams.** Literals of three to six bytes are too short to form a seven-byte window. For these, Flit keeps complete lists for up to 8,192 of the most common trigrams in the repository, which are the ones identifiers are made of. Text that is not ASCII has up to 4,096 more of its own, so a one- or two-character Chinese word has a list too. A longer word made only of common trigrams, such as `unsigned`, also uses these lists.

**Compact lists.** Each list of file numbers is stored in whichever of four forms is smallest: varint gaps, a bitmap, bit-packed blocks of 128 gaps, or a marker that says the trigram appears in nearly every file and so says nothing. The tables and every list carry a checksum, and a query reads only the lists it needs. If a list turns out to be damaged, that search reads every file instead, so no result is lost, and the index is built again in the background.

On the Linux kernel worktree, 98,218 files were indexed, 11 of them in blocks. Median time until all indexes were ready was **12.67 s**. The entire cache directory took **123.0 MB**. See the [query results](../README.md#flit-code-search) and [measurement method](performance.md#flit-code-search).

## 3. Turning a query into a lookup

- **Plain text** becomes a single literal: the file must contain it.
- **Regular expressions** are analysed with Go's regular expression parser. Flit extracts the literal text that every match must contain and combines it with AND (concatenation) and OR (alternation). For example `foo(bar|baz)qux` needs `foobarqux` or `foobazqux`. Anything it cannot reason about, such as `.*` or a character class, contributes no condition.
- **Chinese, Russian, Greek and other scripts** are looked up directly in either case mode, also when mixed with English.
- **Whole word** and **match case** do not change the lookup. They are enforced by the matcher.

If a query cannot narrow anything down because it is shorter than three bytes, is too general, or has no trigram with a list, Flit says so and the matcher checks every indexed file instead. This still works. It only takes longer.

## 4. Verifying and positioning

The index only names candidates. For each one the matcher reads the file, applies your options (case, whole word, regular expression, include and exclude globs, folder scope) and finds every line and column. It jumps from one possible line to the next instead of testing each line. For a regular expression, those are the lines that hold text every match must contain, if there is any. Files are read in parallel. A file past its size limit (see below), or a binary one, is skipped.

**Encodings.** Text is UTF-8. UTF-16 files, with or without a byte order mark, and GBK, GB2312 and GB18030 files are converted as they are read, so they are found like any other file. The Editor shows the converted text, and saving, Replace All and its undo write the file back in its own encoding. Flit converts a file only if the result turns back into exactly the same bytes and, for GBK, looks like Chinese. Other encodings, such as Big5 or Shift JIS, and files over 8 MiB are searched byte by byte: ASCII is found, other text is not. A UTF-16 file over 8 MiB counts as binary.

Clicking an ordinary result opens the file and selects the matched text. A large-file result opens a read-only preview of the surrounding text. If the file has changed since the search, the preview asks you to search again.

## 5. What is and is not indexed

Indexing is on by default for each local repository and starts in the background when you open it.

Not indexed and not searched:

- **Binary files**, recognised by extension: images, audio and video, archives, executables and libraries, fonts, PDFs, office documents, databases, model weights and the like. They hold no text to find, and a file that turns out to contain NUL bytes and is not UTF-16 is treated as binary too.
- **Files over the per-file limit or remaining repository budget.** Click the index button to see skipped files and those searched in blocks.
- Folders that hold other people's code or generated output, found by well-known names (`third_party`, `Pods`, `generated`, caches and virtual environments) and by what they contain. The list appears in the index button's dialog as "Skipping N folders".
- Your own exclusions. Git-ignored files are skipped by default. Explicit file, folder or include filters can opt them into a search.

Minified scripts and lock files within this limit are also indexed.

**Size limit.** A repository may put at most a set amount of source into its index (default 10 GiB, adjustable from 1 to 50 GiB in **Settings → Cache**). If ordinary files alone exceed the limit, search is unavailable until you raise it, or you can click the index button and choose to index that repository anyway.

SSH workspaces use Flit too, with the index kept on this computer. The files are downloaded once as a compressed stream. Every search then asks the host for their sizes and times, fetches the files the index picks, compressed and in one go, and matches them on this computer. Files already fetched are kept in memory, up to 32 MB, and are fetched again only after they change. Nothing is installed on the host, and results follow the same rules as in a local folder.

### Large logs and JSON

Local workspace searches use the main index for text files up to **8 MiB**. Larger files get a separate index in path order within the remaining repository budget. The default per-file limit is **2 GiB**. In **Settings → Cache → Large file search** you can choose 1 GiB or turn it off. Normal results can appear first while a background worker indexes large files one at a time. An ellipsis in the index dialog means work is pending.

For example, to search fourteen 150 MiB logs, set the include filter to `logs/**/*.log` and search for `ConnectionTimeoutException`. Explicitly included Git-ignored files get temporary indexes for that query only.

- **Literal search.** Each 1 MiB block records its starting line and byte column and a bit filter for four-byte sequences. The index includes 128 bytes of lookahead. The matcher reads enough extra bytes for the query and assigns each match to its starting block. This works even for single-line JSON. Literal queries in large files can be up to 16 KiB.
- **Regex search.** If every match must contain some fixed text, Flit reads only the lines in blocks that may hold it. Otherwise it streams the whole file. It skips lines over 1 MiB with a warning and continues with the rest. Use literal search for longer lines.
- **Preview and replacement.** Up to 10,000 large-file matches are shown per search. Narrow the scope for more specific results. Clicking a result reads a small window around the hit and shows the original line and byte column. Replace All skips these read-only matches.
- **Append and rotation.** The `flit-large.idx/` cache stores a separate index per file. When a file changes, Flit rereads it to verify block digests and rebuilds filters only for changed and new blocks. This detects edits in the middle of a growing log. A file that changes during a search may require another query.

## 6. Keeping it current

The index does not need to be rebuilt every time a file changes.

- **Live updates.** After the first build, Flit watches the working tree (FSEvents on macOS, file system notifications elsewhere). A changed ordinary file is re-read and its trigrams are held in a small in-memory overlay on top of the index file: new contents are added, deleted files are removed. Queries consult the base index and the overlay together, so a saved edit is searchable almost at once. The overlay is saved to disk so a restart does not lose it.
- **Compaction.** When the overlay grows past 64 MiB, Flit rebuilds the index in the background and replaces it atomically. Searches keep working on the old one meanwhile.
- **A check after each search.** File system notifications can be late or lost. After showing a search’s results, Flit compares the size and times of every file with the index in the background, and looks for new files if a folder changed. If something the search had not seen is different, the search runs again and the results are updated. It checks at most once every 5 seconds, or 30 seconds for a folder inside WSL. An SSH workspace is compared with the host before each search instead.
- **Freshness checks.** Every ten minutes while you are in the Editor, and whenever you return to a repository, Flit compares each file's size and modification time with what it recorded. On macOS and Linux it also checks the status change time to detect same-size rewrites that restore the original modification time.
- **Atomic builds.** A build happens in a staging folder and is renamed into place only when complete, under a per-repository lock. A crash, a cancelled build or a full disk never leaves a half-written index.

Replacing text in many files (Replace All) re-reads only the files that matched, then lets the live update catch up.

## 7. Unsaved text

Flit indexes what is on disk. Text you have typed but not saved lives in the Editor's buffers, so the buffers are searched separately, from memory, and merged with the disk results:

- A file with unsaved changes is searched by its buffer, and its old disk copy is left out, so you never see stale matches for text you already changed.
- New `Untitled` tabs can be searched, even in a folder with no repository or while the index is still building. The panel then says only unsaved tabs are being searched.
- Replace All edits those buffers in place and leaves them unsaved, so Undo works. It never saves a file you had not saved.

## 8. Ordering results

When ordinary files yield many hits, Flit shows the first 500 before finishing the search. It merges large-file and buffer matches and ranks the combined results. Relevance scoring uses declaration and call patterns, identifier boundaries, paths, editor context, file types and match density. Unsaved tabs get a boost. Scoring uses existing snippets and context without starting a language server for each query.

## 9. Files on disk

Each repository has its own folder under the application cache, named by a hash of its real path:

| File | Contents |
| --- | --- |
| `flit.idx` | The index (format `FLT3`): the frequency table, the file names, the two tiers of lists, and their checksums. |
| `flit-large.idx/` | One cache per large file with block locations, digests, bit filters and a checksum. |
| `lazygitgo-index.json` | The repository path, exclusions, size and modification time of every indexed file, counts, and how long the build took. |
| `delta.idx` | The saved live-update overlay. |

**Settings → Cache** shows their size and can clear them. They are recreated when needed. The index button in the repository header shows the state (building, ready, stopped, too large), and the dialog behind it has **Reindex**, which deletes the index and builds a new one.

## 10. Compared with Zoekt

lazygitGo used [Zoekt](https://github.com/sourcegraph/zoekt) for search before Flit. Zoekt is a good engine, built to serve many repositories from a server. Flit is built for a different job: one developer, one working tree on their own machine, files changing under them all day. The differences below are about design. This page does not include a side-by-side benchmark of the two, so it makes no claim about relative speed beyond what the design implies.

| | Zoekt | Flit |
| --- | --- | --- |
| What the index stores | Trigrams with the position of every occurrence, and a compressed copy of the file contents | Trigram lists for ordinary files, block locations and bit filters for large files. No per-match positions or copies of source content |
| Index size | Of the same order as the source, because it holds positions and contents | 123.0 MB for 98,218 Linux kernel files, including the manifest and block indexes |
| Reading a result | From the index's copy of the file | Candidate content from disk at query time, or editor buffers for unsaved tabs |
| Process model | Separate indexing and web server programs | A package inside the app. No extra process, port or install |
| Keeping current | Re-index a repository or shard when it changes | Update ordinary files in an in-memory overlay and verify changed blocks in large files |
| Unsaved text | Not part of the index | Unsaved tabs and `Untitled` tabs are searched from memory and shadow the disk copy |
| Where it works | A tool you set up and run | Windows, macOS and Linux, on by default, with no setup |
| Building the index | Built as indexing shards | One streaming pass that is atomic and cancellable, using a frequency sample of your own repository to choose trigrams |

**Where Flit is more efficient:**

- **Disk and memory.** Omitting per-match positions and file contents is what makes the index small, so there is less to write on a build and less to map when searching. It is also why an index for a very large repository is practical to keep for every repository you open.
- **Staying current.** A Zoekt-style flow re-indexes when a repository changes. Flit can update one saved file and compact the overlay later.
- **What you are editing.** Searching reads your unsaved buffers, and Replace All can change them without saving, which a server index cannot offer.
- **Nothing to run.** No daemon, port, configuration or separate update step.

**Where Zoekt is stronger, and what Flit gives up:**

- **Reading results without touching files.** Zoekt can build results from the index's own copy of the contents. Flit reads each candidate file from disk, so a query with a huge number of candidate files costs more I/O. Unselective queries (very short or very general ones) make Flit check every indexed file, which is slower than a positional index.
- **Many repositories and branches.** Zoekt is made to serve thousands of repositories and indexes branches. Flit indexes the checked-out working tree of one repository at a time.
- **Symbol-aware ranking.** Zoekt can rank using symbols from a code parser. Flit estimates declarations and calls using text patterns.

The measured numbers for Flit are in the [README](../README.md#flit-code-search).

## Source

The engine is a repository of its own, [FleetingEcho/flit](https://github.com/FleetingEcho/flit), which this app imports as a Go module. Its [`flitindex`](https://github.com/FleetingEcho/flit/tree/main/flitindex) package is the index: trigram selection, builder, query analysis, and the compact list encodings. The root package is the engine around it: building and opening an index, verifying candidates, live updates, freshness checks, the size limit, large files, ranking, and replacement. It has no user interface. Two more small packages serve it and the app: [`dirwatch`](https://github.com/FleetingEcho/flit/tree/main/dirwatch) follows a directory tree on macOS and Windows, and [`wsl`](https://github.com/FleetingEcho/flit/tree/main/wsl) reads and watches files inside WSL.

The app uses the engine from the files in [`internal/app`](../internal/app) that start with `code_search`: the search panel, the index button, settings, and scheduling. Search on an SSH host is also there, in `remote_search_index.go` and `remote_workspace_search.go`, because it needs the app's SSH connection.
