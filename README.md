# pipec

Run a quoted Unix pipeline directly in one process. For example, find the ten most frequent users in the third space-delimited field of a log.

```sh
pipec "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10" < access.log
```

pipec counts keys in a hash table, then selects the ten winners with a bounded heap. Only the winners are sorted. Equal counts use descending byte order, matching GNU `sort -rn` in the C locale.

```sh
printf 'alice\nbob\nalice\ncarol\n' | pipec 'sort | uniq -c | sort -rn | head -n 10'
#       2 alice
#       1 carol
#       1 bob
```

On the [one-million-row benchmark](bench/matrix.md), this pipeline took **37.6 ms** with six Go workers and **347.7 ms** with Bash and GNU tools. The dataset has 4,096 users. For 500,000 unique keys, the full frequency listing took 968 ms with pipec versus 206 ms with Unix. Measure your own key distribution before switching.

## Install

Use Go 1.25.5 or later to install on Linux.

```sh
go install github.com/bpradana/pipec@latest
bin=$(go env GOBIN)
export PATH="${bin:-$(go env GOPATH)/bin}:$PATH"
pipec version
```

Once installed, the CLI runs native pipelines without Go, a shell, or a pipec executable cache. If you upgraded from a version with caching, the CLI ignores existing cache entries. Only the optional `build` command invokes Go.

## Examples

Quote the entire pipeline. Use the calling shell for input and output redirection.

```sh
pipec 'grep -ic "^error"' < service.log
pipec 'cut -f1,3 | sort -u' < users.tsv
pipec "jq -r 'select(.level == \"ERROR\") | .user' | sort | uniq -c" < events.jsonl
pipec explain 'sort | uniq -c | sort -rn | head -n 10'
```

```text
 1  native    hash counts + top 10 (bounded heap)
0 internal pipe(s)
```

### External tools

Use `--external` to allow installed executables such as curl and wget. Use `explain` to inspect which executables will run.

```sh
pipeline="curl -fsS --max-time 30 https://api.github.com/repos/golang/go | jq -r '.full_name'"
pipec explain --external "$pipeline"
pipec --external "$pipeline"
```

External commands inherit your environment, working directory and stderr. Only run trusted pipelines. Arguments are passed directly to the program. A program can still interpret its own arguments as code. Use a trusted PATH and keep credentials out of pipeline literals.

### CLI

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

## Supported commands

| Native syntax | Behavior |
| --- | --- |
| `grep PATTERN`, `grep -F TEXT` | Common basic regex syntax or literal matching. Combine `-v`, `-i`, `-c` and `-F` |
| `cut -d' ' -f2`, `cut -f1,3` | One-byte delimiter, tab by default. Fields are one-based, deduplicated and emitted in input order |
| `wc -l` | Count newline bytes |
| `head`, `head -n N`, `head -N` | First N records, default 10 |
| `sort -u` | Distinct lines in byte order |
| `sort -rn`, `sort -nr` | Descending numeric prefix, then descending bytes |
| `sort \| uniq -c` | Count distinct lines and order by key |
| `sort \| uniq -c \| sort -rn \| head -n N` | Count, then select the highest N frequencies |
| `jq -r 'QUERY'`, `jq -c 'QUERY'` | Raw string or compact JSON output. Simple selectors have fast paths, other queries use [gojq](https://github.com/itchyny/gojq) |

Use LF-delimited text without NULs. Compare native operators with GNU tools under `LC_ALL=C`. Go regular expressions use Unicode matching and case folding. Backreferences, some BRE escapes and locale rules differ. Use `--external` and a path such as `/usr/bin/grep` or `/usr/bin/jq` for exact system behavior. The parser accepts up to 256 literal commands. Shell expansions, assignments, redirects, functions and job control are outside its grammar.

### Errors and JSON recovery

- Native stages flush buffered output before returning an error. Treat the output as potentially partial and check the exit status before publishing it.
- A final grep returns 1 on zero matches, including when `-c` prints zero. Upstream native filters can produce empty streams successfully. Multi-group pipelines report the rightmost failing group. Failed executable lookup returns 127 and startup failure returns 126.
- For recovery, use one JSON value per line. After a syntax error pipec reports the error, resumes at the next physical line, and returns a failure status at the end. A query evaluation error skips the rest of that value. System jq 1.7 can stop at the first syntax error. Valid multiline input is accepted, but recovery inside malformed multiline values is best effort.
- Use UTF-8 and unique JSON keys. Identity and simple field projections retain decimal spelling such as `1.0`. General jq expressions can differ in numeric precision, key order, available built-ins and formatting. Raw mode prints non-string results as compact JSON.

### Parallelism and memory

Regular files of at least 16 MiB can use multiple workers for line counts, filtered counts, frequency tables and top-N queries. Workers read disjoint newline-aligned sections and merge local counts. The worker count is capped at eight, GOMAXPROCS, and one per 8 MiB. Use `GOMAXPROCS=1` for a serial comparison. Pipes, JSON decoding, ordered streaming and key-limited counting stay serial within a group. Adjacent groups stream through pipes. Native groups run as goroutines and external tools run as child processes.

Frequency queries retain distinct keys, including per-worker tables. The heap only bounds final selection. Numeric sorting buffers all rows. Long lines and individual JSON values must fit in memory. Set `PIPEC_MAX_KEYS=100000` to limit distinct keys in each aggregation group and disable parallel aggregation. The default is unlimited. Use appropriate memory and time limits.

## Development

Install mise, Bash, GNU coreutils, GNU grep, jq, curl, wget and Python 3.11 or later. Race tests need a C compiler. Review mise.toml before trusting the checkout.

```sh
git clone https://github.com/bpradana/pipec.git
cd pipec
mise trust
mise install
mise run check
mise run race
mise run fuzz
mise run bench-full
```

`mise run fmt` applies gofmt, goimports and lint fixes including wsl_v5. The fuzz target compares stdout and exit status against real tools using fixed command fragments and generated inputs. See [results](bench/matrix.md), [methodology](bench/README.md) and [raw samples](bench/matrix.json).
