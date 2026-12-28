"""Render the actual winning configuration, including losses and close calls."""

import json
import statistics
import sys
from pathlib import Path

meta, *results = map(json.loads, Path(sys.argv[1]).read_text().splitlines())
if not results:
    raise SystemExit("No benchmark cases selected")
wins = sum(row["speedup"] > 1 for row in results)
print("# DuckDB comparison\n")
print(
    f"pipec won {wins} of {len(results)} cases against the faster DuckDB median. "
    "Times include startup and output capture. Lower is better.\n"
)
print(
    f"Seed {meta['seed']}, {len(meta['cpus'])} CPUs, DuckDB {meta['versions']['duckdb']}. "
    "MAD is the median absolute deviation of pipec wall times.\n"
)
print(
    "| Rows | Case | pipec ms | MAD ms | DuckDB auto ms | DuckDB fixed ms | Speedup | Rounds |"
)
print("|---:|---|---:|---:|---:|---:|---:|---:|")
for row in results:
    times = row["median_ms"]
    samples = row["samples"]["pipec"]
    mad = statistics.median(abs(t[0] - times["pipec"]) for t in samples)
    print(
        f"| {row['rows']:,} | {row['case']} | {times['pipec']:.2f} | {mad:.2f} | "
        f"{times['auto']:.2f} | {times['fixed']:.2f} | {row['speedup']:.2f}× | {len(samples)} |"
    )
