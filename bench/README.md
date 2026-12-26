# Benchmarks

[Full results](matrix.md) · [Raw measurements](matrix.json) · [Workload generator](matrix.py)

## Expanded suite

The 31 cases compare Bash with GNU tools, a prebuilt executable, the cached default CLI, and a first run with an empty pipec cache. They also time explicit compilation separately. The measured CLI source is [5c5f176](https://github.com/bpradana/pipec/commit/5c5f17617c4fc9168125aa1fd73d508190cbc338).

Reproduce from the repository root on Linux with Python 3.11 or newer and the tools listed in the [README](../README.md).

```sh
GOMAXPROCS=6 mise run bench-full
# Short correctness check across the same command shapes
SMOKE=1 RUNS=1 mise run bench-full
```

Each run writes `bin/matrix.json` and `bin/matrix.md`. To rebuild the committed report without retiming, run `python3 bench/report.py bench/matrix.json`. The smoke run reduces row counts and is unsuitable for speed comparisons.

### What to use

- For repeated filtering, the first tested size where the cached CLI beat Bash was 100,000 rows. At 10,000 rows the saved binary was faster, while the cached CLI was slower. Only the sampled sizes are measured.
- Count repeated values with the fused frequency operator. At 256 keys across 500,000 rows it took 52 ms cached versus 151 ms in Bash. With a unique key on every row it took 684 ms versus 190 ms. Prefer GNU sort and uniq for the latter case. Hash aggregation retains every key and still sorts all distinct keys.
- Keep simple line counts in GNU wc. For one million rows, the cached CLI took 38 ms versus 21 ms for the reference command. For external stages, measure the exact pipeline. The supervisor and remaining kernel pipes can consume the savings from fusion.
- For JSON, the specialized string selector was 2.39× faster on a cache hit. The other four JSON cases were slower than system jq. Check the selector with `pipec explain` before assuming that a query will benefit.

### What varies

| Group | Inputs and purpose |
| --- | --- |
| Scale | Same four-stage pipeline, 100 through 3 million log records |
| Text | One million rows, including plain wc, filters, projection and frequencies |
| External | One million rows with an external program first, between groups, last or throughout |
| Match rate | 500,000 fixed-width rows, with 1%, 20%, 90% or 100% matches in each block of 100 |
| Cardinality | 500,000 records with 1, 256, 65,536 or 500,000 distinct keys |
| Record length | 32 MiB per file, including delimiters, with 64 B, 4 KiB, 256 KiB or 512 KiB records. The last size exceeds the native read buffer |
| JSON | 100,000 objects, including equivalent specialized and interpreted queries, projection, compact arrays and a second jq stage |

### Protocol

- Linux x86-64 sandbox on AMD EPYC 9V74, GOMAXPROCS=6, Go 1.25.5, Bash 5.2.37, GNU grep 3.11, GNU coreutils 9.7, jq 1.7, `LC_ALL=C`. These are single-host measurements with warm filesystem caches. No CPU pinning or network transfers.
- Generate deterministic files outside the timed section. For each case, compare output length and SHA-256 of the saved binary and default CLI to Bash with pipefail. All commands must exit successfully. Timed invocations reread the same regular file on stdin and write to /dev/null. Programs may optimize output to /dev/null.
- Run seven repetitions each of Bash, the executable, and cached CLI, shuffling their order in each round with seed 73. Wall time includes process startup. CPU samples use the change in child user and system time reported by getrusage, so concurrent stages can exceed wall time. See median absolute deviation in the full results before interpreting small differences.
- In the first three rounds, also time the CLI with a fresh private cache and `pipec build` with a reused output path. Both share a warm Go build and module cache. The miss includes compilation, cache publication and execution. The build alone can reuse Go linker output. A fresh machine may also need to compile dependencies and download modules.
- Break-even estimates the smallest number of invocations where one miss plus subsequent hits cost at most the same number of Bash runs, using measured medians. If hits are slower, the table reports n/a. Treat close results as inconclusive. Results do not isolate pipe copying, and exclude real network latency and terminal output.

## Original six-case baseline

Linux x86-64 sandbox, AMD EPYC 9V74 as reported by /proc/cpuinfo, Go 1.25.5, GOMAXPROCS=6, Bash 5.2.37, GNU grep 3.11, GNU coreutils 9.7, jq 1.7. [Raw samples and exact commands](results.json).

| Workload | Unix ms | Compiled ms | Unix / compiled | Build ms | Estimated runs to break even |
| --- | ---: | ---: | ---: | ---: | ---: |
| Filter and count | 74.80 | 48.35 | 1.55× | 103.50 | 4 |
| Three filters and count | 165.75 | 75.92 | 2.18× | 61.20 | 1 |
| Filter, cut, filter and count | 228.46 | 73.09 | 3.13× | 52.91 | 1 |
| Cut and count frequencies | 358.63 | 97.92 | 3.66× | 45.70 | 1 |
| JSON with gojq | 349.49 | 591.79 | 0.59× | 47.15 | Never at these medians |
| JSON with specialized selector | 342.11 | 156.05 | 2.19× | 51.49 | 1 |

Each row compares the median wall time of seven runs per implementation after checking stdout byte for byte. Each pair alternates execution order. Both read the same regular file on stdin with warm filesystem caches and send timed stdout to /dev/null. Unix includes Bash startup and concurrent pipeline execution. Compiled times include binary startup. Build times are separate medians of three builds after one warm-up with a warm Go cache. Break-even divides build cost by time saved per execution and rounds up. Cold builds may take much longer.

The deterministic generator produces 1,000,000 text rows (73,533,242 bytes) or 250,000 JSON objects. There are 4,096 distinct users. Every fifth event is an error. This favors hash aggregation. High cardinality, different selectivity, scheduling and available memory can materially change results. No CPU pinning or cache eviction was used.

The JSON cases differ only by redundant parentheses around the query to force the generic interpreter in one case. Both reference invocations run system jq. The two Unix medians illustrate run-to-run variation. The suite measures whole pipelines and does not isolate kernel copying costs.

Reproduce from the repository root with `GOMAXPROCS=6 mise run bench`. Compare the new bin/results.json with the committed sample.
