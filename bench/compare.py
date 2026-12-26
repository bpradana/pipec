"""Compare identical top-ten rankings, including startup and input parsing."""
import os
import shutil
import statistics
import subprocess
import tempfile
import time
from pathlib import Path

from run import dataset

ROWS = int(os.environ.get("ROWS", "1000000"))
RUNS = int(os.environ.get("RUNS", "5"))
pipeline = "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10"
awk = '''{n[$3]++} END {for (key in n) printf "%7d %s\\n", n[key], key}'''
query = """SELECT printf('%7d %s', count(*), column2)
FROM read_csv('/dev/stdin', delim=' ', header=false, all_varchar=true)
GROUP BY column2 ORDER BY count(*) DESC, column2 DESC LIMIT 10"""
commands = {
    "pipec": ["bin/pipec", pipeline],
    "GNU": ["bash", "-c", pipeline],
    "awk": ["bash", "-c", 'awk "$1" | sort -rn | head -n 10', "bench", awk],
}
if shutil.which("duckdb"):
    commands["DuckDB"] = ["duckdb", "-noheader", "-list", "-c", query]
else:
    print("DuckDB skipped because its CLI is unavailable")

with tempfile.TemporaryDirectory() as directory:
    source = Path(directory) / "logs"
    dataset(source, ROWS, False)
    expected = None
    for name, argv in commands.items():
        times = []
        for _ in range(RUNS):
            with source.open("rb") as stream:
                start = time.perf_counter()
                data = subprocess.check_output(argv, stdin=stream)
                times.append((time.perf_counter() - start) * 1000)
            if expected is None:
                expected = data
            if data != expected:
                raise ValueError(f"{name} produced a different ranking")
        print(f"{name:8} {statistics.median(times):8.2f} ms")
