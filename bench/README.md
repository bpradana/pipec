# Benchmarks

[Full results](matrix.md) · [Raw measurements](matrix.json) · [Workload generator](matrix.py)

## Expanded suite

The 33 cases compare Bash with GNU tools, direct execution, single-core execution and an executable created by `pipec build`. The default CLI parses the pipeline on each invocation. The saved binary loads an embedded plan. Both use the same engine.

```sh
GOMAXPROCS=6 mise run bench-full
# Quick output check with shorter inputs
SMOKE=1 RUNS=1 mise run bench-full
```

On Linux with Python 3.11 or newer and the tools listed in the [README](../README.md), these commands write `bin/matrix.json` and `bin/matrix.md`. To rebuild the committed report without retiming, run `python3 bench/report.py bench/matrix.json`. The smoke run is unsuitable for speed comparisons.

### Why direct execution

Before switching the default, we compared a minimal direct runner with [the old compiler](https://github.com/bpradana/pipec/commit/87d940bd1bd30340f050c270a7c1178568ce508f) on the same one million log lines. The query was `cut -d ' ' -f 3 | sort | uniq -c`. Nine timed runs after a warm-up yielded these median wall times.

| Bash | Previous saved binary | Previous cached CLI | Serial prototype |
| ---: | ---: | ---: | ---: |
| 349.33 ms | 95.19 ms | 98.72 ms | 98.00 ms |

This experiment captured stdout for equality checks on every run. The prototype handled only the benchmark input shape. Its proximity to the previous binary justified building the full executor. Use the expanded suite for comparisons of the finished CLI across worker counts. [Historical cached measurements](https://github.com/bpradana/pipec/blob/87d940bd1bd30340f050c270a7c1178568ce508f/bench/matrix.md) are from an earlier run.

### What varies

| Group | Inputs and purpose |
| --- | --- |
| Scale | Same four-stage pipeline, 100 through 3 million log records |
| Text | One million rows, including plain wc, filters, projection, regex, frequencies and top ten |
| External | One million rows with an external program first, between groups, last or throughout |
| Match rate | 500,000 fixed-width rows, with 1%, 20%, 90% or 100% matches in each block of 100 |
| Cardinality | 500,000 records with 1, 256, 65,536 or 500,000 distinct keys |
| Record length | 32 MiB per file, including delimiters, with 64 B, 4 KiB, 256 KiB or 512 KiB records. The last size exceeds the native read buffer |
| JSON | 100,000 objects, including equivalent specialized and interpreted queries, projection, compact arrays and a second jq stage |

### Protocol

- Linux x86-64 sandbox on AMD EPYC 9V74, GOMAXPROCS=6, Go 1.25.5, Bash 5.2.37, GNU grep 3.11, GNU coreutils 9.7, jq 1.7, `LC_ALL=C`. These are single-host measurements with warm filesystem caches. No CPU pinning or network transfers.
- Generate deterministic files outside the timed section. For each case, compare output length and SHA-256 of the saved binary and both CLI configurations to Bash. Bash uses pipefail except for top ten, where head can intentionally close its input early. All measured commands must exit successfully.
- Reopen the input regular file on stdin and write timed stdout to /dev/null except for the regex case, which captures the count for all four modes. GNU grep can stop at the first match when writing directly to /dev/null. Programs may optimize writes to /dev/null. Each of seven rounds runs the four configurations in a shuffled order using seed 73. The single-core CLI uses GOMAXPROCS=1. The number of active workers in other runs depends on the pipeline and input size.
- Wall time includes startup. CPU samples use the change in child user and system time reported by getrusage. CPU time can exceed wall time. Check the median absolute deviations in the full results before interpreting small differences.
- Measure explicit builds three times after warming the Go build cache. These times are separate from all execution samples. The compiler may reuse Go linker output. A clean installation can require dependency downloads and additional compilation.

The smaller `mise run bench` suite compares prebuilt binaries against Bash. The [original samples](results.json) predate the direct engine.

### Reading the results

The direct CLI beat Bash in 26 of 33 cases on this host. In the million-row frequency test it took 37.29 ms with six workers and 108.39 ms with one. The top-ten pipeline took 37.60 ms and 104.12 ms respectively. The single-core comparison changes GOMAXPROCS for the full runtime, including GC.

Choose the system utilities for some inputs. The anchored case-insensitive regex took 480.74 ms here versus 79.63 ms in GNU grep. When all 500,000 keys were unique, producing the frequency listing took 967.90 ms versus 206.32 ms in Bash. The heap reduces ranking work for a short top-N list. The hash table still stores all distinct keys.
