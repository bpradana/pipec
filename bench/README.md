# Benchmark results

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
