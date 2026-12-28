# Running the benchmarks

[Results and limitations](../docs/benchmarks.md) · [Development setup](../docs/development.md)

Run commands from the repository root. Choose the suite that matches your question.

| Goal | Instructions | Saved results |
|---|---|---|
| Compare CLI tools on identical files | [Docker](#docker-comparison-with-duckdb) | [DuckDB](duckdb-results.md) · [All five tools](rivals-results.jsonl) |
| Compare Bash, direct, serial and compiled execution | [Expanded suite](#expanded-suite) | [41-workload baseline](matrix.md) |
| Measure longer keys or a public Apache log | [Key width and public logs](#key-width-and-public-logs) | [Earlier measurements](../docs/benchmarks.md#key-length-and-real-logs) |
| Measure repeated queries | [Files and sessions](#raw-input-prepared-files-and-persistent-sessions) | JSON Lines on stdout |
| Count rows without writing them | [Large inputs](#large-input-trials) | [Raw samples](scale-results.json) |
| Rank IPs, requests and error paths | [Ranking trials](#unpipe-screenshot-workloads) | [Raw samples](challenge-results.jsonl) |

## Docker comparison with DuckDB

The [42-case report](duckdb-results.md) covers 14 synthetic workloads at
10,000, 100,000 and 1,000,000 rows. The [raw samples](duckdb-results.jsonl)
include commands, output hashes, elapsed and CPU milliseconds and peak RSS
in KiB. Reproduce it with Docker on Linux ARM64 or an ARM64 Docker VM with
at least six CPUs available.

```sh
# README workloads
ROWS=1000000 SEED=127 RUNS=5 RIVALS=1 ONLY=field,top10,top10_names,json_user,json_errors,escaped_object mise run bench-docker

# Field sorting and filtering
ROWS=1000000 SEED=127 RUNS=5 RIVALS=1 ONLY=sort_field,sort_number_field,sort_field_head,word,escaped_dot,sed_chain mise run bench-docker

# All current comparisons, including additions to the original 42
SEED=127 mise run bench-docker
```

The runner prints the path to a fresh file in `bin/`. Pass that path to
`python3 -B bench/duckdb_report.py PATH` to render your own DuckDB table.
The [original five tasks](rivals-results.jsonl), [paired username runs](usernames.jsonl) and [field, grep and JSON trials](compatibility-results.jsonl) include the other tools’ timings. The latter file collects separate development runs using the same seed and tool versions.
Use `ROWS` to run a single input size. Set `ONLY=mixed_object,nested,unicode_object`
to select workloads or `RIVALS=1` to also time the reference commands and
Miller where implemented. Those extra timings appear in the raw samples.
The seed changes execution order, random keys and generated user IDs.
The original log fixtures and some escaped fields are deterministic.

Each CLI gets a freshly opened regular file on stdin and writes to a pipe.
The clock includes process startup and output capture. The runner checks
exit status and compares every output byte with jaq for JSON and GNU tools
for text. pipec runs with `--native-only`. DuckDB gets six threads and runs
both with inferred and explicit columns. The inferred queries specify
newline-delimited JSON or headerless text with string columns for log and
frequency keys. The report compares against the faster of the two medians.
After one warmup per command, each round shuffles command order. The default
is seven rounds (`RUNS=7`), extended to 15 if the speed ratio is within 5% of 1.

Mixed rows vary field order, omit fields and include nulls, lists, numbers
and booleans. Nested rows include missing names and null requests. Unicode
rows mix UTF-8, escaped code points, combining marks and quoted strings.
The 17-byte frequency keys share leading zeros. Results apply to these
files and CLI invocations. Streaming pipes, arbitrary keys, persistent
database sessions and queries on stored tables can behave differently.

## Expanded suite

The [published baseline](matrix.md) covers 41 pipelines. The current [generator](matrix.py) runs 51. It adds six padded key widths, ascending and descending text sorts, a filtered unique sort and an extended regex filter.

Each workload runs in four configurations. Bash runs the reference commands. The direct CLI parses and runs the pipeline on every invocation. The serial CLI does the same with `GOMAXPROCS=1`. A saved executable loads a plan compiled by `pipec build`. The report lists build time separately.

### Run the current suite

Use Linux, Python 3.11 or newer, the [development tools](../docs/development.md), and the pinned Go toolchain. Run these commands from the repository root.

```sh
# Full measurements
GOMAXPROCS=6 RUNS=7 mise run bench-full

# Optional quick check with shorter inputs, which replaces the files in bin/
SMOKE=1 RUNS=1 mise run bench-full
```

Both renderers include the separate ranking trials when `challenge-results.jsonl` sits beside the matrix file. The task writes `bin/matrix.json` and `bin/matrix.md`. Use smoke results only for correctness checks. To regenerate the committed report and chart from the saved measurements without retiming, run

```sh
python3 -B bench/report.py bench/matrix.json > bench/matrix.md
python3 -B bench/chart.py bench/matrix.json > bench/speedup.svg
```

### Published workloads

| Group | Cases | Input and purpose |
| --- | ---: | --- |
| Scale | 5 | Same four-stage pipeline on 100 to 3 million log records |
| Text | 9 | One million rows for counting, filtering, projection, grouping, top ten, regex alternation and repetition |
| Command placement | 4 | One million rows with cat, tr or head at different positions |
| Shuffled integers | 4 | Two million distinct keys for unique sort and frequencies, one million for descending numeric sort and its top ten |
| Match rate | 4 | 500,000 rows with 1%, 20%, 90% or 100% matches in each block of 100 |
| Cardinality | 4 | 500,000 records with 1, 256, 65,536 or 500,000 distinct keys |
| Record length | 4 | 32 MiB per file with records of 64 B, 4 KiB, 256 KiB or 512 KiB including delimiters |
| JSON | 7 | 100,000 objects for equality and inequality selectors, field, object and array projections, and two jq stages |

### Measurement protocol

The 28 December 2026 benchmark ran in a Debian Bookworm container on Linux ARM64 under OrbStack, with eight logical CPUs available and `GOMAXPROCS=6`. The toolchain included Go 1.26.10, Python 3.11.2, Bash 5.2.15, GNU grep 3.8, GNU coreutils 9.1 and jq 1.6 with `LC_ALL=C`.

1. Generate deterministic files outside the timed section. Build the saved executable and check each pipec configuration against Bash using output length and SHA-256. Commands must succeed. Bash uses `pipefail` except in `top10` and `numeric-top`, where head can close its input early.
2. Run seven rounds with the four configurations shuffled each round using seed 73. Reopen the regular file on stdin for each run. The filesystem and Go build caches are warm. CPU affinity is unrestricted.
3. Send timed output to `/dev/null` except for `regex` and `alternation`. Capture those counts through a pipe in every configuration because GNU grep can stop after the first match when writing directly to `/dev/null`.
4. Include process startup in wall time. Calculate CPU time from the change in child user and system time reported by `getrusage`. Parallel jobs can use more CPU time than elapsed time. Check the median absolute deviations before interpreting small differences.
5. Measure explicit builds separately in the first three rounds. Go may reuse linker output. A clean installation can require downloads and additional compilation.

### Interpreting the results

The chart gives every workload equal weight. Its median is the median of the individual Bash-to-CLI ratios. It does not estimate total time saved for a particular mix of jobs.

The four `external-*` cases pass `--external`. Their cat, tr and head commands run natively, so these cases measure command placement within a fused pipeline.

The `json-selector` and `json-interpreter` queries differ only by grouping parentheses. Both use the specialized selector and count separately. The `json-object` and `json-array` cases count projected records. The `json-two-jq` case combines a compact field lookup and a raw identity query with a final count. General jq queries may behave differently.

The `keys-500000` input contains ascending unique keys and `keys-65536` cycles through ascending keys. The shuffled cases use a seeded permutation of distinct integers. They also differ in size and pipeline shape. Compare `numeric` with `numeric-top` to see the effect of requesting only ten rows on the same input.

### Profiling the shuffled cases

`unique-shuffled` and `freq-shuffled` sort decimal strings in byte order, so `10` precedes `2`. The `numeric` workload orders values numerically. All three use [radix sorting](../docs/execution.md#radix-sorting) on regular files. Each pass distributes keys by one byte, skipping bytes shared by every key. The timings depend on the key lengths and number format.

To measure Go allocations and collect a CPU profile without CLI startup, run

```sh
mkdir -p bin
GOMAXPROCS=6 go test -run '^$' -bench '^BenchmarkShuffledSort$' -benchmem -cpuprofile bin/sort.cpu -o bin/sort.test
go tool pprof -top bin/sort.test bin/sort.cpu
```

The Go benchmark uses the same row counts and commands as the matrix with a deterministic Go permutation. Bytes per operation measure cumulative Go allocations. Peak resident memory is a separate metric.

## Key width and public logs

The extended matrix includes `freq-8B` through `freq-32B`. Each file uses one million draws from `random.Random(73).randrange(10_000_000)` with the same sequence left-padded with zeros to the requested width. The separate [key-width measurements](../docs/benchmarks.md#key-length-and-real-logs) alternated the CLI and GNU pipeline five times after checking exit status and output digests. The historical Linux chart remains tied to its original raw data.

Profile the nine-byte case with

```sh
mkdir -p bin
GOMAXPROCS=6 go test -run '^$' -bench 'BenchmarkShuffledSort/long' -benchmem -cpuprofile bin/long.cpu -memprofile bin/long.mem -o bin/long.test
go tool pprof -top -cum bin/long.test bin/long.cpu
go tool pprof -top -alloc_space bin/long.test bin/long.mem
```

This microbenchmark uses a permutation of one million distinct integers starting at 100000000. On the M1 Pro the initial profile attributed 0.76 of 1.27 sampled CPU seconds to flushing sorted batches, including 0.46 seconds in string sorting. The wide radix path reduced elapsed time from 284 to 67 ms per operation and cumulative allocations from 163 to 34 MB.

Run `GOMAXPROCS=6 ROWS=100000 RUNS=5 PUBLIC_LOGS=1 mise run bench-compare` with real binaries on PATH to avoid timing version-manager shims. This downloads the [Elastic Apache sample](https://github.com/elastic/examples/tree/master/Common%20Data%20Formats/apache_logs), checks its SHA-256 digest, and ranks the first field. The other comparisons use generated logs. Each timed run includes startup and output capture. Missing optional tools are labelled. Unpipe screenshot comparisons remain separate.

## Additional comparisons

The [six-case suite](run.py) compares saved binaries with Bash. Run `mise run bench` to write `bin/results.json`.

`mise run bench-compare` checks identical top-ten output and times pipec, a coreutils pipeline, awk and the DuckDB CLI when installed. It also checks literal filtering, field extraction and JSON projection with ripgrep, Miller and jaq when available. Set `ROWS` and `RUNS` to adjust the sample. These timings are separate from the 41-case matrix.

## Raw input, prepared files and persistent sessions

The extended comparison runs 51 workloads at five sizes
(255 cases). It writes JSON Lines to stdout and keeps inputs and snapshots
in temporary directories. Use GNU coreutils, GNU grep, Bash and jq. Build the
CLI first.

```sh
mise run build
GOMAXPROCS=6 python3 -B bench/performance.py --runs 15
python3 -B bench/performance.py --scale tiny --runs 1
```

Pass `--case NAME` repeatedly to select fixed cases. Use `--scale original` for
the default row count of each workload.
The script checks each output against Bash. It captures stdout, so results
are separate from the Linux matrix that times most output against /dev/null.
Measure on an idle host. Use tiny inputs for correctness checks only.

Each row includes median and p95 wall time, median child CPU time, input
and snapshot size, preparation time and estimated queries to recover the
preparation cost versus the direct CLI. A null estimate means no measured
advantage. Single-line count queries additionally report session startup
through first response and the median and p95 for subsequent requests,
including pipe I/O. Session CPU time is unavailable. Repeated requests may
reuse cached counts. A session speedup does not describe a fresh CLI run.

## Large-input trials

[Raw timing samples](scale-results.json) cover two pipelines where pipec
can skip substantial work. They are separate from the 41-case Linux matrix.
Each trial opens the same regular file, launches a fresh process and captures
all output. The harness checks byte equality and exit success on every run.
Input generation is outside the timed interval. The OS file cache is warm.
No prepared input, session or result cache is used.

| Pipeline | Rows | Bash median | pipec median | Speedup |
| --- | ---: | ---: | ---: | ---: |
| `jq -c '{level,user}' \| wc -l` | 3,000,000 | 9,501.11 ms | 70.17 ms | 135.40× |
| `sort -n \| wc -l` | 14,000,000 | 4,289.67 ms | 17.98 ms | 238.56× |

These trials use the same Linux ARM64 host and toolchain as the
[41-workload suite](#measurement-protocol). Each median covers seven runs
in randomized order with `GOMAXPROCS=6` and `LC_ALL=C`. The two large-input
trials are excluded from the suite median and chart.

The JSON case validates objects and counts them without constructing projected
output. The numeric case counts input records directly since ordering does not
change their number. Plain `wc -l` is also a useful control on the generated
newline-terminated numbers. These results do not predict general sorting,
JSON output, or small-file performance.

```sh
mise run build
GOMAXPROCS=6 python3 -B bench/scale.py --rows 3000000 --case objects
GOMAXPROCS=6 python3 -B bench/scale.py --rows 14000000 --case numeric-count
```

## Unpipe screenshot workloads

[The harness](challenge.py) runs the three pipelines visible in the supplied
Unpipe screenshots. The measurements compare pipec with Bash on the same
synthetic inputs. The screenshots do not specify enough about the hardware
or datasets for a direct comparison with Unpipe.

```sh
grep ' 50' log | cut -d' ' -f1 | sort | uniq -c | sort -rn | head -5
cut -d'"' -f2 log | sort | uniq -c | sort -rn | head
jq -r 'select(.level=="error")|.path' events.json | sort | uniq -c | sort -rn
```

| Workload | Bash | Fresh pipec | Speedup over Bash | File session first query | File session rescan | Prepared first query | Cached repeat |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Top five IPs | 899.90 ms | 19.99 ms | 45.02× | 13.75 ms | 13.02 ms | 335.30 ms | 0.035 ms |
| Top ten requests | 1,618.76 ms | 31.84 ms | 50.84× | 27.55 ms | 22.36 ms | 213.79 ms | 0.016 ms |
| All error paths | 1,704.77 ms | 10.77 ms | 158.34× | 10.93 ms | 10.19 ms | 63.33 ms | 0.591 ms |

[Raw samples](challenge-results.jsonl) come from Linux ARM64 with six Go
workers, GNU coreutils 9.1, GNU grep 3.8, jq 1.6 and the C locale.
Fresh times are medians of seven randomized pairs with warm filesystem
caches. Each timing includes process launch and stdout capture. The harness
requires successful exits, empty stderr for fresh processes and byte-identical
stdout. Bash uses the final pipeline command's status so that `head` can
close the pipe early.

Python 3.11 with seed 73 generates 256,000,012 bytes of complete log records
with skewed IP frequencies, 4,096 possible paths and a 30% probability of
5xx status. The second file contains one million compact JSON objects with
string fields `level` and `path` and a 20% probability of an error.

Both session modes include process startup in the first query. Each repeat
column shows the median of seven additional requests. A file session
(`session --input`) keeps a read-only mapping open and computes every ranking
from scratch. A prepared session (`session --prepared`) verifies a snapshot,
builds a ranking once and serves repeats from that ranking. Snapshot creation
took 822.65 ms for the log and 140.30 ms for JSON, separately from startup.

Each session measurement includes output capture and a numeric marker to
frame the response. The file session uses `head -1 | wc -l` and the prepared
session uses the indexed `wc -l`. Session queries omit the file operand
because the session already has the input open.

The generator favors keys that fit the direct counting arrays. The IPs share
a prefix, request lines vary by one item ID and JSON has a compact layout.
Mixed subnets, heterogeneous JSON or free-form paths can require a second
scan using general aggregation. These timings apply to the stated inputs.

```sh
mise run build
GOMAXPROCS=6 python3 -B bench/challenge.py --runs 7
```
