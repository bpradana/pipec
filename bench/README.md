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

### What varies

| Group | Inputs and purpose |
| --- | --- |
| Scale | Same four-stage pipeline, 100 through 3 million log records |
| Text | One million rows, including plain wc, filters, projection, regex, frequencies and top ten |
| External | One million rows, with cat, tr or head in various positions. These command forms run natively even with --external. |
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

### Interpreting the cases

The labels describe the reference commands. Every case includes CLI startup and uses the same input for both implementations. The four `external-*` cases pass `--external` so the planner may use installed commands. Their cat, tr and head forms are native. They do not measure network requests or arbitrary child-process overhead.

The `json-selector` and `json-interpreter` queries differ only by grouping parentheses. Both use the specialized selector. The suite counts the two invocations separately. The array case projects two string fields. More complex jq work can have very different costs.

The `keys-500000` input contains unique, ascending keys. The `keys-65536` input cycles through ascending keys. Both benefit from sorted batches. Shuffled identifiers, large values and memory pressure can change the outcome. The test suite checks shuffled-key correctness separately.

The [six-case suite](run.py) compares saved binaries with Bash. Run `mise run bench` to write `bin/results.json`.

## Additional comparisons

`mise run bench-compare` checks identical top-ten output and times pipec, a coreutils pipeline, awk and the DuckDB CLI when installed. Set `ROWS` and `RUNS` to adjust the sample. The expanded matrix adds shuffled distinct keys, numeric sort and top-N, regex alternation and intervals, jq inequality and object projection. The committed chart and matrix describe the original benchmark run.
