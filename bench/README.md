# Benchmarks

[Full results](matrix.md) · [Raw measurements](matrix.json) · [Workload generator](matrix.py)

## Expanded suite

The suite compares 41 pipelines in four configurations. Bash runs the reference commands. The direct CLI parses and runs the pipeline on every invocation. The serial CLI does the same with `GOMAXPROCS=1`. A saved executable loads a plan compiled by `pipec build`. The report lists build time separately.

### Reproduce the run

Use Linux, Python 3.11 or newer, the [development tools](../docs/development.md), and the pinned Go toolchain. Run these commands from the repository root.

```sh
# Full measurements
GOMAXPROCS=6 RUNS=7 mise run bench-full

# Optional quick check with shorter inputs, which replaces the files in bin/
SMOKE=1 RUNS=1 mise run bench-full
```

The task writes `bin/matrix.json` and `bin/matrix.md`. Use smoke results only for correctness checks. To regenerate the committed report and chart from the saved measurements without retiming, run

```sh
python3 -B bench/report.py bench/matrix.json > bench/matrix.md
python3 -B bench/chart.py bench/matrix.json > bench/speedup.svg
```

### Workloads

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

The 26 December 2026 benchmark ran in a Debian Bookworm container on Linux ARM64 under OrbStack, with eight logical CPUs available and `GOMAXPROCS=6`. The toolchain included Go 1.26.10, Python 3.11.2, Bash 5.2.15, GNU grep 3.8, GNU coreutils 9.1 and jq 1.6 with `LC_ALL=C`.

1. Generate deterministic files outside the timed section. Build the saved executable and check each pipec configuration against Bash using output length and SHA-256. Commands must succeed. Bash uses `pipefail` except in `top10` and `numeric-top`, where head can close its input early.
2. Run seven rounds with the four configurations shuffled each round using seed 73. Reopen the regular file on stdin for each run. The filesystem and Go build caches are warm. CPU affinity is unrestricted.
3. Send timed output to `/dev/null` except for `regex` and `alternation`. Capture those counts through a pipe in every configuration because GNU grep can stop after the first match when writing directly to `/dev/null`.
4. Include process startup in wall time. Calculate CPU time from the change in child user and system time reported by `getrusage`. Parallel jobs can use more CPU time than elapsed time. Check the median absolute deviations before interpreting small differences.
5. Measure explicit builds separately in the first three rounds. Go may reuse linker output. A clean installation can require downloads and additional compilation.

### Interpreting the results

The chart gives every workload equal weight. Its median is the median of the individual Bash-to-CLI ratios. It does not estimate total time saved for a particular mix of jobs.

The four `external-*` cases pass `--external`. Their cat, tr and head commands run natively, so these cases measure command placement within a fused pipeline.

The `json-selector` and `json-interpreter` queries differ only by grouping parentheses. Both use the specialized selector and count separately. The `json-object` and `json-array` cases include a final line count. General jq queries may behave differently.

The `keys-500000` input contains ascending unique keys and `keys-65536` cycles through ascending keys. The shuffled cases use a seeded permutation of distinct integers. They also differ in size and pipeline shape. Compare `numeric` with `numeric-top` to see the effect of requesting only ten rows on the same input.

### Profiling the shuffled cases

`unique-shuffled` and `freq-shuffled` sort decimal strings in byte order, so `10` precedes `2`. The `numeric` workload orders values numerically. All three use [radix sorting](../docs/reference.md#parallelism-and-memory) on regular files. Each pass distributes keys by one byte, skipping bytes shared by every key. The timings depend on the key lengths and number format.

To measure Go allocations and collect a CPU profile without CLI startup, run

```sh
mkdir -p bin
GOMAXPROCS=6 go test -run '^$' -bench '^BenchmarkShuffledSort$' -benchmem -cpuprofile bin/sort.cpu -o bin/sort.test
go tool pprof -top bin/sort.test bin/sort.cpu
```

The Go benchmark uses the same row counts and commands as the matrix with a deterministic Go permutation. Bytes per operation measure cumulative Go allocations. Peak resident memory is a separate metric.

## Additional comparisons

The [six-case suite](run.py) compares saved binaries with Bash. Run `mise run bench` to write `bin/results.json`.

`mise run bench-compare` checks identical top-ten output and times pipec, a coreutils pipeline, awk and the DuckDB CLI when installed. Set `ROWS` and `RUNS` to adjust the sample. These timings are separate from the 41-case matrix.
