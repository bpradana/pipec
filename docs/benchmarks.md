# Benchmarks

The [README table](../README.md#benchmarks) compares fresh command-line processes on one million synthetic rows. Each tool read a regular file and wrote to a pipe. The five-run medians include startup and output capture. The tests ran in Linux ARM64 Docker on an M1 Pro with six CPUs.

| Comparison | What pipec did | Evidence |
|---|---|---|
| DuckDB, jaq, Miller and GNU | Ranked the top ten users in 16.9 ms, compared with 96.2 ms for DuckDB and 321.2 ms for GNU | [Five tasks](../README.md#benchmarks) · [Raw samples](../bench/rivals-results.jsonl) |
| DuckDB CLI | Had a lower median in all 42 cases, using the faster DuckDB result for each case | [Full results](../bench/duckdb-results.md) · [Raw samples](../bench/duckdb-results.jsonl) |
| Bash with GNU tools and jq | Won 40 of 41 workloads with a median speedup of 3.75× | [Historical results](../bench/matrix.md) · [Raw samples](../bench/matrix.json) |

[Reproduce the comparisons](../bench/README.md) using the commands for each suite. The suites differ in input, output capture and run count. Compare times within a suite.

## CLI comparison

The Docker runner tests DuckDB with both inferred and explicit schemas. In the seven-round suite, pipec’s smallest lead was on Unicode JSON. At one million rows, it took 177.44 ms against DuckDB’s 235.02 ms (1.32×). Mixed schemas measured 1.33× and nested lookups 3.37×.

A live pipe limits parallel reads. A database with preloaded tables avoids parsing the file on every query. The CLI measurements cover neither scenario.

## Usernames and field sorts

The original top-ten workload uses `user0` through `user4095`. Those IDs fit a specialized counter. A [paired run](../bench/usernames.jsonl) measured 13.1 ms for those IDs and 37.0 ms for 4,096 name-like keys. The second workload draws from a shuffled list with a squared uniform random index, so a few names appear much more often. It took GNU tools 387.0 ms, DuckDB 92.3 ms and Miller 644.8 ms.

The following [additional measurements](../bench/compatibility-results.jsonl) use the same six-CPU Docker setup, seed 127, one million rows and five shuffled rounds per workload. These are separate development runs. Times are medians in milliseconds. DuckDB uses the faster of the two schema modes.

| Workload | pipec | DuckDB | GNU | jaq |
|---|---:|---:|---:|---:|
| Sort by user, `sort -k3,3` | 185.9 | 256.4 | 227.1 | — |
| Same sort with `head -5` | 22.9 | 112.0 | 132.9 | — |
| Numeric first field, `sort -k1,1n` | 92.5 | 216.5 | 131.1 | — |
| Count whole words, ERROR or WARN | 19.8 | 83.5 | 32.6 | — |
| Count paths ending in `.log` | 15.4 | 49.6 | 39.8 | — |
| 256 identical literal substitutions | 64.8 | 317.0 | 8,653.4 | — |
| Project two fields from mixed schemas | 147.1 | 187.3 | — | 2,694.5 |
| Project two Unicode fields | 96.0 | 186.9 | — | 2,472.1 |
| Read a nested name | 51.6 | 131.4 | — | 2,547.7 |

The logs start with an increasing zero-padded row number. This favors numeric sorting and lets pipec preserve the input order within each username. The substitution test repeats `sed s/x/y/g` on lines without x. pipec collapses identical idempotent operations. Expect different timings with shuffled logs or 256 distinct edits.

The first full field sort took 315.5 ms against GNU’s 261.9 ms before grouping rows already in tie-break order. The first Unicode run took 197.0 ms against DuckDB’s 185.6 ms. Validating unescaped UTF-8 in the compact scanner reduced the number of rows that needed a second parse.

On macOS ARM64, the Go CPU profile identified key comparisons and partitioning as the main sorting costs. The allocation profile attributed 94% of allocated bytes to `addKeyed`. On the million-row `BenchmarkKeySort/full` fixture, switching to offsets and grouping cut time from 1,195 ms to 145 ms and allocations from 344 MB to 95 MB per operation. In a separate one-iteration run of each test binary, macOS reported peak resident memory of 245 MiB before and 107 MiB after, including fixture setup.

## GNU pipelines

[![pipec ran faster than Bash on 40 of 41 workloads. Suite median 3.75×. Separate ranking trials reached 158.34×.](../bench/speedup.svg)](../bench/matrix.md)

The 100-line filter lost to Bash by 0.15 ms. On three million lines, the same pipeline ran 8.11× faster. The largest gain in this suite came from counting projected JSON objects (52.17×). Counting can skip output construction.

Two separate experiments show how the requested output affects timing.

- [Large-input counts](../bench/README.md#large-input-trials) let pipec skip sorting or writing JSON when only the number of rows matters.
- [Ranking workloads](../bench/README.md#unpipe-screenshot-workloads) use synthetic logs with shared IP prefixes and repeated paths. The commands came from Unpipe screenshots. The measured comparison was against Bash.

## Key length and real logs

These additional measurements ran on an Apple M1 Pro with six Go workers, GNU grep 3.12, coreutils 9.5, jq 1.7.1 and ripgrep 15.2.0. Each number is the median of five runs with identical stdout. The [benchmark notes](../bench/README.md#key-width-and-public-logs) describe the inputs.

| Workload | Reference | pipec |
|---|---:|---:|
| Count one million shuffled 8-byte keys | GNU 214 ms | 66 ms |
| Same values padded to 9 bytes | GNU 229 ms | 100 ms |
| Same values padded to 12 bytes | GNU 238 ms | 98 ms |
| Same values padded to 16 bytes | GNU 269 ms | 102 ms |
| Same values padded to 17 bytes | GNU 256 ms | 244 ms |
| Same values padded to 32 bytes | GNU 289 ms | 227 ms |
| Top ten client IPs, 10,000 [Apache log lines](https://github.com/elastic/examples/tree/master/Common%20Data%20Formats/apache_logs) | Bash 41.11 ms | 15.25 ms |
| Literal filter, 100,000 rows | GNU grep 18.01 ms, ripgrep 15.95 ms | 18.92 ms |
| JSON field extraction, 100,000 rows | jq 152.96 ms | 69.85 ms |

The literal filter lost to both grep and ripgrep. In this earlier run, the 17-byte keys used comparison sorting. The current engine can also [pack long keys with a shared prefix](execution.md#radix-sorting).
