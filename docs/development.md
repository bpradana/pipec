# Development

[Guide](guide.md) · [Benchmarks](benchmarks.md) · [Release checklist](releases.md#publish-a-release)

## Setup

Install mise, Bash, GNU coreutils, GNU grep, jq, curl, wget and Python 3.11 or later. The differential tests need a jq build that preserves decimal literals. Check that `echo 1.0 | jq -c .` prints `1.0`. Race tests need a C compiler. Review [mise.toml](../mise.toml) before trusting the checkout.

```sh
git clone https://github.com/bpradana/pipec.git
cd pipec
mise trust
mise install
mise run check
```

## Local checks

| Command | Purpose |
|---|---|
| `mise run check` | Run tests, lint, build and vet |
| `mise run race` | Run the Go test suite with race detection |
| `mise run fmt` | Apply formatting, import ordering and lint fixes |
| `mise run test-safety` | Check tests and scripts for destructive operations |
| `mise run fuzz` | Compare output and exit status with Unix tools on generated stdin |

Use read-only commands in test pipelines. Keep fixtures and build outputs in test-owned temporary directories. The safety check runs in `mise run test` and CI.

## Compatibility checks

Build `bin/pipec` with GNU tools on `PATH` and run the selected upstream fixtures.

```sh
mise run build
python3 -B scripts/compat.py --full
python3 -B scripts/differential.py
```

The differential script checks 3,000 whole-word grep cases and 15,000 randomized pipelines against GNU tools, including commands after rankings. Each case uses its index as a reproducible seed.

The upstream harness verifies fixture hashes and reads test records without executing downloaded scripts. It compares exit status and stdout. The nightly job uploads the report. Pull requests run up to eight applicable cases per suite.

For targeted fuzzing, replace `FuzzProjection` in the following command with another target.

```sh
go test -run '^$' -fuzz '^FuzzProjection$' -fuzztime=30s
```

| Target | Coverage |
|---|---|
| `FuzzCompatibility` | Extended regexes, escaped projections and explicit file arguments |
| `FuzzFlatFields` | String scanning against Go’s JSON decoder |
| `FuzzProjection` | Accepted rows against the streaming JSON implementation |

## Field sort benchmarks

Compare `sort -k3,3` with and without `head -5` on a million generated log lines. Both cases read a regular file and write to the null device.

```sh
mkdir -p bin
GOMAXPROCS=6 go test -run '^$' -bench '^BenchmarkKeySort$' -benchmem -cpuprofile bin/keys.cpu -o bin/keys.test
go tool pprof -top bin/keys.test bin/keys.cpu
```

## Projection checks

The full suite checks ordered replay, malformed input recovery and compiled projections. To inspect CPU time and allocation volume, run

```sh
mkdir -p bin
GOMAXPROCS=6 go test -run '^$' -bench BenchmarkProjection -benchmem -cpuprofile bin/projection.cpu -memprofile bin/projection.mem -o bin/projection.test
go tool pprof -top -cum bin/projection.test bin/projection.cpu
go tool pprof -top -alloc_space bin/projection.test bin/projection.mem
```

On an M1 Pro with six workers, the original allocation profile put gojq
environment creation and JSON decoder refills at the top. The escaped
object benchmark (150,000 rows per operation) fell from 486 MB and 5.4
million allocations to 11.8 MB and 88 allocations with worker-local
parsers and ordered block output. The raw field benchmark traded more
buffer space for throughput, rising from 2.8 MB to 8.3 MB per operation
while dropping from 82 ms to 3.8 ms. These are in-process benchmarks
writing to the null device. See the [CLI comparison](../bench/duckdb-results.md)
for measurements with output capture.

See the [benchmark instructions](../bench/README.md) for end-to-end measurements and the [pilot guide](pilot.md) for testing real workloads.
