# pipec command reference

## CLI

Count lines containing `ERROR`. Both commands do the same thing.

```sh
pipec 'grep -F ERROR | wc -l' < app.log
pipec grep -F ERROR :: wc -l < app.log
```

- **Quoted pipeline** — Put the whole pipeline in one argument. Keep file redirection outside the quotes.
- **Separate arguments** — Use `::` between commands. Your shell handles quoting. This is useful for queries such as `pipec jq -r '.user' :: sort -u`.
- **Flags** — Put pipec flags before the first command. In `pipec --jobs 2 grep -i error`, `--jobs 2` belongs to pipec and `-i` belongs to grep.

| I want to… | Start here |
|---|---|
| Read a file, a folder of logs or gzip data | [Choose input](#files-and-parameters) |
| Understand the output of `pipec explain` | [Read the plan](#read-the-plan) |
| See which flags pipec supports | [Native commands](#native-commands) |
| Check a pipeline before using it in a script | [Compare results](#verify-a-pipeline) |
| Reuse a pipeline on different files | [Save a pipeline](#save-a-pipeline) |
| Run several queries on the same file | [Sessions and snapshots](#prepared-input-and-sessions) |
| Limit CPU or memory use | [Resource controls](#parallelism-and-memory) |
| Understand missing output or a failing exit code | [Errors and JSON recovery](#errors-and-json-recovery) |

`pipec run` is equivalent to `pipec`. Run `pipec --help` or `pipec build --help` for command-specific flags.

## Read the plan

Run `explain` without an input file. It shows how pipec groups the commands without running them.

```console
$ pipec explain 'grep ERROR | cut -f2 | head -5'
STAGE  RUNS AS   WHAT                      NOTE
    1  native    grep -> cut -f2 -> head 5
0 internal pipe(s)
```

This pipeline reads tab-separated lines containing `ERROR`, takes the second field and stops after five results. All three commands fit in one stage.

| Output | How to read it |
|---|---|
| `STAGE` | Each row is one execution group. Several commands can share a row. |
| `RUNS AS` | `native` runs inside pipec. `external` launches an installed program. |
| `WHAT` | Read the operations from left to right. Arrows connect operations inside a group. |
| `NOTE` | Look here for the external program path, fallback reason, locale or memory use. |
| `internal pipe(s)` | Connections between groups. This excludes any pipes created by your shell. |

### Why did the sort disappear?

Compare the `WHAT` column for three queries on the same input. Assume each line contains one request duration in milliseconds.

```console
$ pipec explain 'sort -rn'
STAGE  RUNS AS   WHAT                      NOTE
    1  native    sort -rn                  buffers all rows (byte order)
0 internal pipe(s)

$ pipec explain 'sort -rn | head -5'
STAGE  RUNS AS   WHAT                      NOTE
    1  native    sort -rn -> head 5 (bounded heap)
0 internal pipe(s)

$ pipec explain 'sort -rn | wc -l'
STAGE  RUNS AS   WHAT                      NOTE
    1  native    count records without ordering or projection
0 internal pipe(s)
```

- **All rows** — pipec needs the complete input to emit a sorted list.
- **Top five** — each worker tracks its five largest values. It still reads every row.
- **Count only** — sorting cannot change the number of records. pipec counts them directly, including a final unterminated record because `sort` would add a newline.

For a frequency ranking, `hash counts + top 10 (bounded heap)` limits the final selection to ten candidates. The counts still need memory for every distinct value. See [ordering and counting](execution.md#ordering-and-counting).

## Files and parameters

**Use `-i` for input data and `-f` for a file containing commands.** With neither flag, pipec normally reads stdin.

```sh
# One file. Redirection lets pipec read large files in parallel.
pipec 'grep -F ERROR | wc -l' < app.log

# Multiple files. Quote the pattern so pipec expands it.
pipec -i 'logs/*.log' 'grep -F ERROR | wc -l'

# Compressed input. A .gz extension alone does not enable decompression.
pipec --gzip 'grep -F ERROR | wc -l' < app.log.gz
```

You can repeat `-i FILE` or `--input FILE`. An existing filename such as `[x].log` takes priority over a glob. Matches expand in name order.

The first command determines where records end. If one file ends with `pear` and the next starts with `apple`, here’s what happens.

| First command | How the files meet |
|---|---|
| `sort`, `grep`, `cut`, `awk`, `sed`, `jq` or another line reader | pipec adds a missing LF between nonempty inputs. The two records stay separate. |
| `cat`, `tr`, gzip or byte counting | The bytes stay together as `pearapple`, even in `cat a b \| sort`. |

A failed `cat` input produces a diagnostic and processing continues with the next file. A multi-file sort uses temporary storage so a read failure cannot publish partial results.

On Unix, Go can reopen closed stdin as `/dev/null` before pipec starts. Consequently `pipec sort <&-` can look like valid empty input. Actual read errors still fail the command.

A filename on the first command can affect output. For a two-line file, `pipec wc -l app.log` prints the count **and the filename**. `pipec -i app.log wc -l` prints only the count.

### Quoting rules

A bare `|` outside quotes creates a shell pipe. In `pipec grep ERROR | wc -l`, your shell runs `wc` separately. To let pipec run both commands, quote the whole pipeline or use `::`.

A quoted pipeline accepts literal commands and arguments. Keep assignments, expansion, command substitution and redirection in the calling shell. To search for the literal text `::`, use `pipec 'grep -F :: | wc -l'`. Both forms accept up to 256 commands with UTF-8 arguments and no NUL bytes.

## Native commands

**Native** means pipec runs the command itself. Other forms may launch [installed programs](#external-programs). Check an exact combination with `pipec explain`.

| Command | Example stage | Supported forms |
|---|---|---|
| `awk` | `awk '{print $2}'` | One field with space or tab splitting. `$0` prints the whole line |
| `cat` | `cat` | Copy bytes |
| `cut` | `cut -d, -f1,3` | One-byte delimiter, field lists and ranges, `-s` to skip lines without a delimiter, `-c` for byte positions |
| `grep` | `grep -Fi error` | Basic regex, `-E`, `-F`, `-v`, `-i`, `-c`, `-e`, `-n`, `-o`, `-w` and long forms |
| `gzip`, `zcat` | `gzip -dc` | Decompress with `gzip -dc`, `gzip -cd` or `zcat` |
| `head`, `tail` | `head -n 5` | Default 10 lines, `-n N`, `-N`, `--lines=N` |
| `jq` | `jq -r .user` | One query, pretty output by default, `-r`, `-c`, `-rc` or long forms |
| `sed` | `sed 's/old/new/g'` | Literal replacement, first occurrence or all with `g` |
| `sort` | `sort -t, -k2,2n` | Byte order, `-r`, `-n`, `-rn`, `-nr`, `-u`, long equivalents and whole-field keys |
| `tr` | `tr -d '0-9'` | ASCII case conversion with `a-z`, `A-Z`, `[:lower:]`, `[:upper:]`. Delete ASCII literals, ranges or one supported class |
| `uniq` | `uniq -c` | Adjacent runs, `-c`, `-d`, `-u` |
| `wc` | `wc -l` | `-l` or `--lines`, `-w`, `-c` and combined short flags |

For simple matches, `grep` also accepts one leading `-q`, `-m N`, `-A N`, `-B N` or `-C N`. Regexes use Go’s Unicode matching. Backreferences, directional word boundaries, collating classes and extended intervals with no lower bound (including `{,}`) need system grep. Combining `-w` and `-o` on a nonliteral regex can also require system grep.

Use LF-delimited text without NUL bytes. See [GNU and jq compatibility](guide.md#compatibility) for known differences.

## External programs

An **external** stage runs an installed program. This happens by default for unknown commands and unsupported options. Only run pipelines you trust.

For example, pipec can extract one field with `awk`. Asking for two fields sends that command to system awk. The other two commands stay native.

```console
$ pipec explain grep ERROR :: awk '{print $2, $3}' :: head -5
STAGE  RUNS AS   WHAT                      NOTE
    1  native    grep
    2  external  "awk"                     unsupported arguments, runs /usr/bin/awk
    3  native    head 5
2 internal pipe(s)
```

The path depends on your machine. If the note says `not found`, check your `PATH` or change the command before running it.

| Option | What happens |
|---|---|
| Default or `--external` | Run installed programs when needed |
| `--warn-external` | Also write a message to stderr each time an external stage starts |
| `--native-only` | Reject a pipeline that requires an installed program |

External programs inherit the working directory, environment and stderr. Installed `awk`, `sed` and `sort` inherit your locale. Native sorting requires C, POSIX or C.UTF-8 collation and numeric formatting. The effective locale follows `LC_ALL`, then `LC_COLLATE` or `LC_NUMERIC`, then `LANG`. Outside those locales, installed sort handles ranking ties as well. Other fallbacks for native command names use `LC_ALL=C`. An explicit path such as `/usr/bin/grep` forces the installed program and preserves the original locale. Use a trusted `PATH`. Programs can interpret arguments as code. Native commands can still read files and consume resources.

### Verify a pipeline

```sh
pipec verify --lines 10000 'grep -F ERROR | wc -l' < app.log
```

On a file containing 10,000 lines or more, a successful check can look like this.

```text
Results match on 10000 sampled lines (status 0)
```

**Use `verify` only with read-only commands.** It runs both versions using temporary files. It checks up to 100,000 input lines by default and reports the first differing line or exit statuses. The sample limit does not restrict files or network access by commands. Verification requires installed tools and cannot use `--native-only` or `--gzip`.

The line limit applies across the input files in order. For file operands such as `sort a b`, the system command receives separate sampled files. Reference programs run in your locale.

**Checking a large log?** Raise `--lines` to reach parallel paths that start at 4 or 16 MiB. A match covers only the sampled prefix.

```sh
pipec verify --lines 1000000 "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -10" < access.log
```

## Save a pipeline

### Edit a pipeline as text

Save this as `errors.pipe`. Each line starting with `|` continues the pipeline.

```sh
#!/usr/bin/env -S pipec -f
jq -r 'select(.level == "ERROR") | .service'
| sort | uniq -c | sort -rn | head -n $limit
```

Pass a value for `$limit` with `--arg`.

```sh
pipec -f errors.pipe --arg limit=5 < events.jsonl
```

`-f` is short for `--file`. Each standalone `$name` becomes one literal argument after parsing. The receiving command can still interpret it as an option.

### Build an executable

```sh
pipec build -o count-errors 'grep -F ERROR | wc -l'
./count-errors < app.log
```

`build` needs Go and an existing destination directory. The executable takes no arguments. For different inputs, redirect stdin as above. The executable stores expanded `-i` paths as absolute paths. Use `-i -` for stdin. Saved native sorts recheck the locale at startup and use installed sort if required. A native-only build fails if the runtime locale needs an external stage.

The build lists external dependencies. Install them wherever you run the executable. It retains `--warn-external` if specified. Keep secrets out of saved pipelines. Use `pipec emit` with the same pipeline to inspect the generated Go source.

## Prepared input and sessions

For a single query, use ordinary file redirection. For repeated queries, choose what to reuse.

| Goal | Command | What gets reused |
|---|---|---|
| Rescan the same file | `pipec session --input app.log` | Open file and buffers |
| Query an indexed copy once | `pipec --prepared app.pipec 'wc -l'` | Index and newline count |
| Repeat queries on an indexed copy | `pipec session --prepared app.pipec` | Index, recent counts and one eligible ranking |

A **session** reads one pipeline per line from stdin and prints results in order. This example prints the total line count followed by the error count.

```sh
printf '%s\n' 'wc -l' 'grep -F ERROR | wc -l' | pipec session --input app.log
```

A file session rescans the original open file each time. Restart it if the file is replaced.

A **snapshot** is a private, indexed copy of a stable file. Create it once using a new destination. It will not pick up later changes to the source.

```sh
pipec prepare app.log -o app.pipec
printf '%s\n' 'wc -l' 'grep -F ERROR | wc -l' | pipec session --prepared app.pipec
```

Keep snapshots private and unchanged. All three modes require native pipelines and reject additional input files. See [snapshot integrity and cache limits](execution.md#snapshot-storage).

## Parallelism and memory

| Option | Effect |
|---|---|
| `--jobs 4` | Limit Go parallelism to four. Use `1` for a serial comparison |
| `--max-keys 100000` | Limit distinct keys per aggregation. Overrides `PIPEC_MAX_KEYS` and makes aggregation serial |
| `--max-memory 512MiB` | Set a soft Go memory limit. External programs use memory independently |
| `--stats` | Print elapsed time, newline counts and sampled heap usage to stderr |

For timing, leave `--stats` off. It pipes input between groups, which can disable parallel file reads. Concurrent groups share the process heap and input counts can include read-ahead.

Plain sorting can buffer all rows. Counting by key uses memory for distinct values even if you request only the top ten. See [how pipec runs a pipeline](execution.md) for file sizes, algorithms and memory limits.

## Errors and JSON recovery

### Find a mistake in a command

A misspelled command can trigger a suggestion. Here `haed` is the third command in the original pipeline, even though the corrected pipeline runs as one group.

```console
$ pipec 'grep ERROR | cut -f2 | haed -5'
pipec: stage 3: command not found: haed

  grep ERROR :: cut -f2 :: haed -5
                           ^^^^
Did you mean head?
```

A syntax error uses line and column numbers. In `pipeline:1:12`, look at line 1, column 12. The extra pipe leaves a command missing.

```console
$ pipec 'grep ERROR | | wc -l'
pipec: pipeline:1:12: | must be followed by a statement
```

A malformed jq query can produce a different message. With `--native-only`, the following query ends before the condition and closing parenthesis.

```console
$ pipec --native-only jq -r '.user | select('
pipec: stage 1: unexpected EOF
```

Complete the expression, for example with `pipec jq -r '.user | select(. != null)'`. If installed jq handles a query, it prints its own diagnostics.

### Exit codes

| Exit code | Meaning |
|---|---|
| `0` | Success |
| `1` | No match from a final grep, or a runtime failure |
| `2` | Usage error |
| `126` / `127` | Program could not start / program was missing |
| `130` / `143` | Interrupted / terminated |

A final `grep -c` can print zero and still exit with `1`. In `grep ERROR | wc -l`, grep is an upstream filter. The rightmost failing group determines the pipeline status. External commands can return other codes. On interrupt or termination, pipec cancels direct children. Early pipe closure is normal.

### Recover from malformed JSON

**Check the exit status before using output.** A command can write partial results before failing. For UTF-8 JSON, use one value per line so pipec can resume on the next line after a malformed record. It reports the error and returns failure at the end. Valid multiline JSON and a leading BOM are accepted. Recovery inside a malformed multiline value is best effort.

Identity, field lookups and simple equality selectors preserve object order, including nested objects and escaped strings. A projection like `{b,a}` emits fields in query order. The last duplicate value wins at the key’s original position. Queries such as `. + {active:true}` use installed jq. Some numeric expressions can print `1.0` as `1`.

## Help and shell integration

Use `pipec version` for the CLI and Go versions, `pipec man` for the manual page and `pipec completion zsh` for shell completion code. Set `NO_COLOR` to disable styling.
