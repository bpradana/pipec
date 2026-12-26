# pipec

**Run familiar Unix pipelines in one process.** pipec fuses filters and field extraction, splits large files across cores, and combines the results. Separate commands with `::` or quote a pipeline. Installed programs run by default. Use `--native-only` to disable external execution.

```sh
pipec "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10" < access.log
```

**Earlier benchmark on one million log lines, top 10 users in 52 ms.** The same pipeline took 400 ms in Bash with GNU tools. pipec builds a frequency table in each worker, merges the counts, and keeps just ten candidates for the final sort.

[![pipec vs Bash on 33 workloads. All 33 faster, 3.26× median speedup, 11.85× peak.](bench/speedup.svg)](bench/matrix.md)

[Install](#install) · [Examples](#examples) · [Benchmarks](#benchmarks) · [Command reference](docs/reference.md) · [Development](docs/development.md)

## Install

```sh
go install github.com/bpradana/pipec@latest
```

Build from source with Go 1.26 or later on Linux or macOS. Put your Go bin directory on `PATH`. The installed CLI runs native pipelines immediately. Only the optional `build` command needs Go.

The [release workflow](.github/workflows/release.yml) builds ZIP artifacts for Linux and macOS on amd64 and arm64. After extraction, make the binary executable with `chmod +x pipec`. The included installer targets `~/.local` by default and supports a custom `PREFIX`. It installs completions, the manual and a `pc` symlink if that name is free. A [Homebrew formula](Formula/pipec.rb) is available for HEAD builds.

With `go install`, add `alias pc=pipec` to your interactive shell if the name is free. Use `pipec` in scripts.

Try it with a few lines of sample data.

```sh
printf 'alice\nbob\nalice\ncarol\n' | pipec 'sort | uniq -c | sort -rn | head -n 2'
```

```text
      2 alice
      1 carol
```

## Examples

**Count matching log entries** in one pass.

```sh
pipec 'grep -F ERROR | grep -vF debug | wc -l' < service.log
```

**Extract fields** from tab-separated records and remove duplicates.

```sh
pipec 'cut -f1,3 | sort -u' < users.tsv
```

**Find the busiest failing services** in a stream of JSON events.

```sh
pipec jq -r 'select(.level == "ERROR") | .service' :: sort :: uniq -c :: sort -rn :: head < events.jsonl
```

**Inspect the execution plan** before a large job.

```sh
pipec explain "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10"
```

**Use installed programs** in trusted pipelines. Check `explain` first if you need to know which commands will run.

```sh
pipec awk '{print $3}' :: sort :: uniq -c < access.log
pipec --stats -i 'logs/*.log' grep ERROR :: wc -l
pipec verify --lines 10000 'sort -u' < sample.txt
```

`verify` runs both versions, so only use it with read-only commands. See the [command reference](docs/reference.md) for parameterized files and resource limits.

**Ship a job as a binary** with its pipeline embedded.

```sh
pipec build -o count-errors 'grep -F ERROR | wc -l'
./count-errors < service.log
```

## Benchmarks

In the original 33-case matrix, the direct CLI finished faster than Bash in **33 of 33 cases** on one Linux x86-64 host. Speedups ranged from **1.52× to 11.85×**. The median across the 33 ratios was **3.26×**.

| Workload | Input | Bash | pipec | Speedup |
| --- | ---: | ---: | ---: | ---: |
| Filter and extract fields | 3M lines | 856.66 ms | 72.28 ms | **11.85×** |
| Top 10 users | 1M lines | 399.52 ms | 52.39 ms | **7.63×** |
| Three filters and a count | 1M lines | 151.79 ms | 26.58 ms | **5.71×** |
| Count unique keys in ascending input | 500K keys | 173.31 ms | 53.09 ms | **3.26×** |
| Project two JSON fields into an array | 100K objects | 186.23 ms | 63.46 ms | **2.93×** |
| Case-insensitive regex count | 1M lines | 83.70 ms | 36.67 ms | **2.28×** |
| Filter and extract fields | 100 lines | 8.29 ms | 5.46 ms | **1.52×** |

Each time is the median of seven runs including process startup, with warm filesystem caches and `GOMAXPROCS=6`. The harness verifies output length and SHA-256 against Bash before timing. The single-core CLI won 31 of 33 cases. Input order, regex shape, memory pressure and available cores matter. Use the suite to measure your own machine.

[All 33 results](bench/matrix.md) · [Methodology](bench/README.md) · [Raw samples](bench/matrix.json)

```sh
# From a checkout with the development tools installed
GOMAXPROCS=6 mise run bench-full
```

## Where pipec fits

Use pipec for batch processing logs, TSV files and JSON streams. Prefer file redirection for large files so workers can read independent sections. Streaming stdin works too.

The [command reference](docs/reference.md) lists supported forms of `cat`, `tr`, `grep`, `cut`, `wc`, `sort`, `uniq`, `head`, `tail` and `jq`. Keep shell expansions and redirections in the calling shell. For exact system behavior, use an explicit executable path to bypass native dispatch.

Frequency tables and numeric sorts use memory. Set `PIPEC_MAX_KEYS` to cap distinct keys. Malformed JSON records can produce partial output and a failing exit code. See [error handling](docs/reference.md#errors-and-json-recovery) and [memory use](docs/reference.md#parallelism-and-memory).
