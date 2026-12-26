# pipec reference

[Quick start](../README.md) · [Benchmarks](../bench/README.md)

## CLI

| Command | Behavior |
| --- | --- |
| `pipec PIPELINE` | Parse, fuse and execute immediately |
| `pipec run PIPELINE` | Explicit alias for direct execution |
| `pipec explain PIPELINE` | List groups and internal pipes without executing |
| `pipec build -o FILE PIPELINE` | Generate and compile a standalone executable with the plan embedded |
| `pipec emit PIPELINE` | Inspect the Go source used by build |
| `pipec version` | Show the CLI and Go versions |

Pass `--external` before the quoted pipeline, after any explicit subcommand. For deployment, build once with Go on PATH. The saved binary runs the same engine as the CLI and requires any external tools named in the plan.

```sh
pipec build -o users "jq -r '.user' | sort | uniq -c"
./users < events.jsonl
```

## External programs

Use `--external` only with trusted pipelines. External programs inherit the environment, working directory and stderr. Arguments are passed directly to the program, which can interpret them as code. Use a trusted PATH and keep credentials out of pipeline literals and saved executables. A pipeline built with external commands requires those programs on the target machine.

## Supported commands

| Native syntax | Behavior |
| --- | --- |
| `cat` | Pass stdin through unchanged. A bare cat inside a pipeline can be removed |
| `tr a-z A-Z`, `tr A-Z a-z` | Convert ASCII case while leaving all other bytes intact |
| `grep PATTERN`, `grep -F TEXT` | Common basic regex syntax or literal matching. Combine `-v`, `-i`, `-c` and `-F` |
| `cut -d' ' -f2`, `cut -f1,3` | One-byte delimiter, tab by default. Fields are one-based, deduplicated and emitted in input order |
| `wc -l` | Count newline bytes |
| `head`, `head -n N`, `head -N` | First N records, default 10 |
| `sort -u` | Distinct lines in byte order |
| `sort -rn`, `sort -nr` | Descending numeric prefix, then descending bytes |
| `sort \| uniq -c` | Group identical lines and emit their counts in byte order |
| `sort \| uniq -c \| sort -rn \| head -n N` | Count, then select the highest N frequencies |
| `jq -r 'QUERY'`, `jq -c 'QUERY'` | Raw string or compact JSON output. Simple selectors have fast paths, other queries use [gojq](https://github.com/itchyny/gojq) |

Plain cat and ASCII case conversion preserve binary bytes and final line endings. A bare command name selects the native operator, even with `--external`. To force a particular executable, supply its path.

Use LF-delimited text without NULs. Compare native operators with GNU tools under `LC_ALL=C`. Go regular expressions use Unicode matching and case folding. Backreferences, some BRE escapes and locale rules differ. Use `--external` and a path such as `/usr/bin/grep` or `/usr/bin/jq` for exact system behavior. The parser accepts up to 256 literal commands. Shell expansions, assignments, redirects, functions and job control are outside its grammar.

## Planning and execution

- **Filters.** Fixed strings use byte search. For regexes consisting of ASCII literals separated by `.*`, the matcher can scan the literals in order and honor a leading `^`. Complex patterns and Unicode fold classes use Go's regular expression engine.
- **Counting.** For frequency listings, workers sample up to 8,192 keys. Duplicate-heavy samples use hash tables. Otherwise, workers sort bounded batches and combine adjacent equal keys. The output stage streams disjoint runs in order or merges overlapping runs. Sorted input, key size and repetition affect the cost.
- **Top N.** A frequency listing followed by descending numeric sort and head uses a hash table and a bounded heap. Ties use descending byte order. All distinct keys are counted, but only the winners are sorted.
- **JSON.** Identity, simple field paths, string equality selections and arrays of string fields can use direct projections. Parentheses around a whole selector are accepted. The engine delegates complex expressions and unsupported value shapes to gojq.

## Errors and JSON recovery

- Native stages flush buffered output before returning an error. Treat the output as potentially partial and check the exit status before publishing it.
- A final grep returns 1 on zero matches, including when `-c` prints zero. Upstream native filters can produce empty streams successfully. Multi-group pipelines report the rightmost failing group. Failed executable lookup returns 127 and startup failure returns 126.
- For recovery, use one JSON value per line. After a syntax error pipec reports the error, resumes at the next physical line, and returns a failure status at the end. A query evaluation error skips the rest of that value. System jq 1.7 can stop at the first syntax error. Valid multiline input is accepted, but recovery inside malformed multiline values is best effort.
- Use UTF-8 and unique JSON keys. Identity and simple field projections retain decimal spelling such as `1.0`. General jq expressions can differ in numeric precision, key order, available built-ins and formatting. Raw mode prints non-string results as compact JSON.

## Parallelism and memory

Regular files of at least 16 MiB can use multiple workers for line counts, filtered counts, frequency tables and top-N queries. Workers read disjoint newline-aligned sections and merge local counts. The worker count is capped at eight, GOMAXPROCS, and one per 8 MiB. Use `GOMAXPROCS=1` for a serial comparison. Large filtered head queries with limits of at least 65,536 lines can also use bounded windows of parallel reads. The writer drains the results in file order. Pipes, JSON decoding and key-limited counting stay serial within a group. Adjacent groups stream through pipes. Native groups run as goroutines and external tools run as child processes.

Frequency queries hold distinct keys in worker tables or sorted batches. A repeated key may occur in several batches until they merge. The heap only bounds final selection. Numeric sorting buffers all rows. Long lines and individual JSON values must fit in memory. Set `PIPEC_MAX_KEYS=100000` to limit distinct keys in each aggregation group and disable parallel aggregation. The default is unlimited. Use appropriate memory and time limits.
