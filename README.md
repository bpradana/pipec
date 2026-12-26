# pipec

**Run familiar Unix pipelines in one process.** pipec fuses filters and field extraction, splits large files across cores, and combines the results. Separate commands with `::` or quote a pipeline. Installed programs run by default. Use `--native-only` to disable external execution.

```sh
pipec "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10" < access.log
```

On one million log lines, pipec found the ten most frequent users in **47.12 ms**. Bash with GNU tools took 315.78 ms on the same Linux ARM64 host. pipec counts users in parallel and keeps ten candidates for the final sort.

[![pipec ran faster than Bash on 38 of 41 workloads. Median speedup 3.33×, peak 7.75×.](bench/speedup.svg)](bench/matrix.md)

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

On Linux ARM64, the direct CLI ran faster than Bash with GNU tools on **38 of 41 workloads**. The median speedup was **3.33×**. GNU tools ran faster on shuffled unique keys, shuffled frequency counts and full numeric sorts.

| Workload | Input | Bash | pipec | Speedup |
| --- | ---: | ---: | ---: | ---: |
| Filter and extract fields | 100 lines | 2.31 ms | 1.99 ms | 1.16× |
| Filter and extract fields | 3M lines | 429.69 ms | 57.52 ms | 7.47× |
| Top 10 users | 1M lines | 315.78 ms | 47.12 ms | 6.70× |
| Project two JSON fields and count lines | 100K objects | 341.34 ms | 62.08 ms | 5.50× |
| Sort unique shuffled keys | 2M keys | 222.57 ms | 664.05 ms | 0.34× |
| Count frequencies of shuffled keys | 2M keys | 369.77 ms | 684.00 ms | 0.54× |
| Sort integers in descending order | 1M integers | 162.56 ms | 443.29 ms | 0.37× |
| Select the ten largest integers | 1M integers | 95.67 ms | 69.17 ms | 1.38× |

The last two rows use the same shuffled integers. A full numeric sort orders every row. Adding `head -n 10` lets pipec keep a bounded heap of ten values.

Each time is the median of seven runs including startup, with warm caches and `GOMAXPROCS=6`. The harness checks output length and SHA-256 against Bash before timing. Ratios above 1× favor pipec. Results depend on the input, hardware and workload.

[All 41 results](bench/matrix.md) · [Methodology](bench/README.md) · [Raw samples](bench/matrix.json)

```sh
# From a checkout with the development tools installed
GOMAXPROCS=6 mise run bench-full
```

## Where pipec fits

Use pipec for batch processing logs, TSV files and JSON streams. Prefer file redirection for large files so workers can read independent sections. Streaming stdin works too.

The [command reference](docs/reference.md) lists supported forms of `cat`, `tr`, `grep`, `cut`, `wc`, `sort`, `uniq`, `head`, `tail` and `jq`. Keep shell expansions and redirections in the calling shell. For exact system behavior, use an explicit executable path to bypass native dispatch.

Frequency tables and numeric sorts use memory. Set `PIPEC_MAX_KEYS` to cap distinct keys. Malformed JSON records can produce partial output and a failing exit code. See [error handling](docs/reference.md#errors-and-json-recovery) and [memory use](docs/reference.md#parallelism-and-memory).
