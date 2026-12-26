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

Regular files of at least 16 MiB can use up to eight workers for associative reductions, subject to GOMAXPROCS and one worker per 8 MiB. Filtered head uses ordered windows for large limits. General jq queries on large regular files evaluate batches in input order. Streaming input stays serial within each group. Numeric sort followed by head uses a bounded heap.

For a regular file of at least 256 KiB with no preceding transformations, pipec can sort up to 16,777,216 rows with a bytewise radix sort. Each key takes eight bytes, with a second eight-byte slot per row for sorting. The following forms qualify.

- `sort -u` and `sort | uniq -c` accept keys up to eight bytes long without NULs. An initial sample with many duplicates favors hash aggregation. A distinct-key limit disables radix sorting.
- `sort -n` and `sort -rn` accept signed 64-bit integers written in canonical decimal form, such as `0`, `12` and `-42`.

If any row cannot be represented exactly, pipec rereads the file from its starting offset before writing output. The general numeric comparator preserves decimal precision and breaks ties by the entire line. General frequency and unique queries use hash tables or sorted batches. Grouped top-N limits the final selection only. Plain sort buffers all rows. Large individual records and JSON results must fit in memory.

- `--jobs N` sets Go parallelism. Use 1 for a serial comparison.
- `--max-keys N` overrides `PIPEC_MAX_KEYS` and makes aggregation serial so the limit applies across the input.
- `--max-memory 512MiB` sets the soft Go runtime memory limit. External commands have independent memory use.
- `--stats` prints elapsed time, newline counts across group boundaries and sampled process heap during each group to stderr. Concurrent groups share heap and time. Input counts can include read-ahead. Instrumentation pipes the input, so use ordinary runs for file-parallel timing.
