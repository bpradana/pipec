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
