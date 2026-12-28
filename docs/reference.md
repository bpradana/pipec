# pipec reference

[Quick start](../README.md) · [Benchmarks](../bench/README.md)

## CLI

```sh
pipec 'grep ERROR | wc -l' < app.log
pipec grep ERROR app.log :: wc --lines
pipec explain sort -rn :: head -n 5
pipec --stats -i 'logs/*.log' grep ERROR :: sort -u
pipec build -o users jq -r .user :: sort :: uniq -c
pipec verify --lines 10000 'cut -f1 | sort -u' < users.tsv
```

Put pipec flags after the optional subcommand and before the first stage. One argument is parsed as a literal pipeline. Quote special characters with single quotes inside that string. Assignments, command substitution, redirects and shell expansion are rejected. Use the calling shell for redirection.

With multiple arguments the calling shell handles quoting. Each argument equal to `::` separates stages. To search for a literal separator, use `pipec 'grep -F :: | wc -l'`. A bare `|` outside quotes starts another shell process. Both forms accept at most 256 commands and require UTF-8 arguments without NUL.

| Command | Behavior |
| --- | --- |
| `pipec [run]` | Read stdin or the specified files and execute |
| `pipec prepare FILE -o SNAPSHOT` | Create an indexed copy of a stable input file |
| `pipec --prepared SNAPSHOT PIPELINE` | Run a native pipeline against a snapshot |
| `pipec session --input FILE` | Keep a regular file open and rescan for each native query |
| `pipec session --prepared SNAPSHOT` | Read native pipelines from stdin and reuse counts and rankings |
| `pipec explain` | Show fused groups, external programs and execution notes |
| `pipec build -o FILE` | Compile a standalone program with Go. The destination directory must exist |
| `pipec emit` | Print the Go source used by build |
| `pipec verify [--lines N]` | Compare stdout and status against installed programs on up to N lines, default 100000 |
| `pipec completion SHELL` | Generate completion code |
| `pipec man` | Generate the manual page |
| `pipec version` | Show CLI and Go versions |

Use `--help` on a subcommand to see its flags. The CLI keeps pipeline data separate from diagnostics. Set `NO_COLOR` to disable styling.

## External programs

**Only run trusted pipelines.** Unknown commands, unsupported options and patterns outside the native subset can run installed programs automatically. Use `--native-only` to reject those stages. The optional `--external` flag matches the default behavior. Native execution still allows reading files and consuming resources.

External programs inherit the environment, working directory and stderr. Arguments are passed directly and may be code to the receiving program. Fallbacks for native command names get `LC_ALL=C`. An explicit executable path bypasses native dispatch and inherits the original locale. Use a trusted PATH and keep credentials out of arguments and saved programs. Build lists external dependencies, which must exist on the target machine.

`verify` runs each side separately with temporary input and output files. Use read-only commands because external programs may run twice. The line limit bounds sampled stdin, not independent files or network access performed by a command. A difference reports the first differing output line or the two statuses. Verification needs system tools and cannot be combined with `--native-only`.

## Files and parameters

Pass a file to the first command or use repeated `-i FILE` flags. Quoted glob patterns with `-i` expand in name order. Inputs are concatenated as byte streams, so include terminating newlines where needed. A single regular file preserves parallel access. The plan saves resolved input paths at build time.

```sh
#!/usr/bin/env -S pipec -f
# errors.pipe
jq -r 'select(.level == "ERROR") | .service'
| sort | uniq -c | sort -rn | head -n $limit
```

Run `pipec -f errors.pipe --arg limit=20 < events.jsonl`. Each standalone `$name` is replaced by one literal argument after parsing. The receiving command may still interpret it as an option. A saved binary takes no arguments.

## Native commands

| Command | Native forms |
| --- | --- |
| `cat` | Copy bytes. Redundant copies can be removed |
| `tr` | ASCII upper/lower conversion with `a-z`, `A-Z`, `[:lower:]` and `[:upper:]` |
| `grep` | Basic regex, `-E`, `-F`, `-v`, `-i`, `-c`, `-e`, `-n`, `-o`, `-w` and long forms |
| `cut` | One-byte `-d` delimiter, `-f` lists and ranges including `-3`, `2-4` and `5-` |
| `wc -l` | Count newline bytes, also `--lines` |
| `head`, `tail` | Default 10 lines, `-n N`, `-N`, `--lines=N` |
| `sort` | Byte order, `-r`, `-n`, `-rn`, `-nr`, separate numeric/reverse flags, `-u` and long equivalents |
| `uniq` | Adjacent runs, `-c`, `-d`, `-u` |
| `jq` | One query with pretty output, `-r`, `-c`, `-rc` or long equivalents |

Use LF-delimited text without NULs. Regexes use Go's Unicode matching. Backreferences, directional word boundaries, collating classes and other unsupported expressions require a system grep. For exact system behavior, use an executable path. Streaming filters flush before refilling their input buffer. Aggregations and sorts need the complete input.

## Errors and JSON recovery

- Success returns 0. No final grep match returns 1 even when `-c` prints zero. A trailing cat makes grep an upstream filter. Usage errors return 2. Runtime failures can return 1. Missing executables return 127 and startup failures return 126.
- Supervised pipelines cancel direct children on interrupt or termination and return 130 or 143 respectively. Early internal pipe closure is normal. The rightmost failing group determines the result. Check status before using output because a streaming stage can already have written partial results.
- Use UTF-8 JSON. A leading BOM is accepted. Use one value per line for recovery. After malformed input pipec reports the failure, attempts to resume on the next physical line and returns failure at the end. Valid multiline input works. Recovery within malformed multiline input is best effort.
- Simple field lookups use the last duplicate key. Use unique keys for portable results. Escaped strings use [gojq](https://github.com/itchyny/gojq) decoding. General queries may differ from system jq in key ordering, numeric precision and available functions. Known incompatible queries can use installed jq.

## Parallelism and memory

### Scanning and filtering

On regular files of at least 16 MiB, pipec can split input at record boundaries and use one worker per 8 MiB, up to `GOMAXPROCS`. Filters and projections preserve output order. Streaming input stays serial within each group.

For adjacent fixed-string filters, pipec samples up to 32 KiB of buffered records and tests the most selective predicate first. It keeps predicates on the same side of any operation that changes the text. ASCII case translation processes eight bytes at a time and preserves non-ASCII bytes.

### JSON reductions

For flat JSON objects with unescaped ASCII string values, simple raw field lookups and selectors can count, deduplicate or group directly in parallel. Compact object and array projections followed by `wc -l` can validate records and count them without building output. A compact field lookup followed by `jq -r '.' | wc -l` can also use a single scan.

If a record needs the general decoder, pipec discards speculative results and restarts at the input offset where the query began. General jq queries on large regular files evaluate batches in input order.

### Ordering and counting

Ordinary and numeric sorts followed by `head` or `tail` use a bounded heap. For limits up to 4,096, pipec can use one worker per MiB up to `GOMAXPROCS`. A final line count can skip ordering and trailing field projections. The count still includes a partial last record when `cut` or `sort` would have added its terminating newline.

A frequency ranking (`sort | uniq -c | sort -rn`, optionally followed by
`head`) can count directly into an array of 65,536 counters per worker.
For regular inputs from 4 MiB to below 4 GiB, pipec checks for three shapes.

- A single field from `cut` with one varying decimal number between constant text fragments.
- A literal grep followed by a first-field cut with a common dotted prefix and two decimal octets. ARM64 builds can scan 64 candidate positions at once for three-byte literals.
- A raw jq selector on compact two-string objects with the test field first and a decimal ID at the end of the projected value.

Each scan checks the format of every key it counts. Values with leading
zeros, out-of-range IDs or unfamiliar layouts trigger a retry through the
general engine. The file mapping is read-only and can use memory outside
the Go heap. Key limits and stage statistics disable this optimization.

For a regular file of at least 256 KiB with no preceding transformations, pipec can sort up to 16,777,216 rows with a bytewise radix sort. Each key takes eight bytes, with a second eight-byte slot per row for sorting. The following forms qualify.

- `sort -u` and `sort | uniq -c` accept keys up to eight bytes long without NULs. An initial sample with many duplicates favors hash aggregation. A distinct-key limit disables radix sorting.
- `sort -n` and `sort -rn` accept signed 64-bit integers written in canonical decimal form, such as `0`, `12` and `-42`.

If any row cannot be represented exactly, pipec rereads the file from its starting offset before writing output. The general numeric comparator preserves decimal precision and breaks ties by the entire line. General frequency and unique queries use hash tables or sorted batches. Grouped top-N limits the final selection only. Plain sort buffers all rows. Large individual records and JSON results must fit in memory.

- `--jobs N` sets Go parallelism. Use 1 for a serial comparison.
- `--max-keys N` overrides `PIPEC_MAX_KEYS` and makes aggregation serial so the limit applies across the input.
- `--max-memory 512MiB` sets the soft Go runtime memory limit. External commands have independent memory use.
- `--stats` prints elapsed time, newline counts across group boundaries and sampled process heap during each group to stderr. Concurrent groups share heap and time. Input counts can include read-ahead. Instrumentation pipes the input, so use ordinary runs for file-parallel timing.

## Prepared input and sessions

Use a file session to run several queries without creating a snapshot.

```sh
printf '%s\n' 'cut -f1 | sort | uniq -c | sort -rn' 'wc -l' | pipec session --input records.tsv
```

The session keeps the original file descriptor open and rewinds it for
each request. It can reuse a read-only mapping, a parsed plan and cleared
counter buffers. It recomputes results on every request. Use a stable
regular file. Replacing the path does not switch the open descriptor to
the replacement. Restart the session to pick up a different file.

Use a prepared session to retain counts and rankings.

```sh
pipec prepare access.log -o access.pipec
pipec --prepared access.pipec 'wc -l'
printf '%s\n' 'grep -F ERROR | wc -l' 'grep -vF ERROR | wc -l' | pipec session --prepared access.pipec
```

Preparation creates a new owner-only file and refuses to replace an existing
path. The snapshot contains a fixed header and a complete input copy.
It reflects the input at preparation time. Use a stable source and a new
destination for each snapshot. Treat snapshots as immutable and keep them
as private as the source file. Interrupted preparation may leave an
incomplete destination. Use a new path for the next attempt.

All three modes accept native pipelines only and reject additional input files.
Direct prepared execution checks the header checksum and file length. It
trusts the payload for fast queries. Session startup also checks the full
payload digest. The index stores a newline count and a bitmap of hashed
three-byte sequences. Single literal grep counts can skip scanning when a
sequence is absent. Possible matches are checked against the actual input.
Other pipelines read the snapshot payload through the ordinary engine.

A session accepts one pipeline per line on stdin (up to 1 MiB), skips
empty lines and concatenates stdout in request order. It continues after
query errors and exits with status 1 if any request failed. A prepared session retains the
128 most recently used literal counts for patterns up to 4096 bytes,
including reuse between positive and inverted searches.

A prepared session can also reuse one frequency ranking across different limits.
For example, these queries scan the snapshot once if the ranking fits.

```sh
printf '%s\n' 'sort | uniq -c | sort -rn | head -5' 'sort | uniq -c | sort -rn | head -20' | pipec session --prepared access.pipec
```

The ranking must fit in 100,000 distinct keys and 4 MiB of key bytes.
The engine retains the complete ranking for eligible single-stage text
queries, simple jq field projections and specialized jq selectors. Changing
the filter or projection requires a new scan. The session pays for sorting
the retained keys on the first request. A direct query with a small
`head` limit uses a bounded heap.
