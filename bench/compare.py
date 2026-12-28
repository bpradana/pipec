"""Compare identical top-ten rankings, including startup and input parsing."""
import os
import shutil
import statistics
import subprocess
import tempfile
import time
from pathlib import Path

from run import dataset

os.environ["LC_ALL"] = "C"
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


def compare(source, label, candidates):
    print(label)
    expected = None
    for name, argv in candidates.items():
        if not shutil.which(argv[0]):
            print(f"{name} unavailable")
            continue
        samples = []
        for _ in range(RUNS):
            with source.open("rb") as stream:
                start = time.perf_counter_ns()
                result = subprocess.run(argv, stdin=stream, capture_output=True, timeout=120)
                elapsed = (time.perf_counter_ns() - start) / 1e6
            if result.returncode or (expected is not None and result.stdout != expected):
                print(f"{name} skipped (status {result.returncode} or output mismatch)")
                break
            expected = result.stdout
            samples.append(elapsed)
        else:
            print(f"{name:10} {statistics.median(samples):8.2f} ms")


with tempfile.TemporaryDirectory() as directory:
    source = Path(directory) / "input"
    dataset(source, ROWS, False)
    compare(source, "literal filter", {
        "grep": ["grep", "-F", "ERROR"],
        "pipec": ["bin/pipec", "grep -F ERROR"],
        "ripgrep": ["rg", "--no-config", "-F", "ERROR"],
    })
    compare(source, "field projection", {
        "cut": ["cut", "-d", " ", "-f3"],
        "pipec": ["bin/pipec", "cut -d' ' -f3"],
        "Miller": ["mlr", "--nidx", "--fs", "space", "cut", "-f", "3"],
    })
    dataset(source, ROWS, True)
    compare(source, "JSON projection", {
        "jq": ["jq", "-r", ".user"],
        "pipec": ["bin/pipec", "jq -r .user"],
        "jaq": ["jaq", "-r", ".user"],
    })
    if os.getenv("PUBLIC_LOGS"):
        import hashlib
        import urllib.request

        url = "https://raw.githubusercontent.com/elastic/examples/master/Common%20Data%20Formats/apache_logs/apache_logs"
        with urllib.request.urlopen(url, timeout=60) as response:
            raw = response.read()
        if hashlib.sha256(raw).hexdigest() != "f15c31e905f86c7b4b6ab44aee74d0a2086dce89f010187d983edea7ef0364ef":
            raise ValueError("Apache fixture changed")
        source.write_bytes(raw)
        ranking = "cut -d' ' -f1 | sort | uniq -c | sort -rn | head -n 10"
        compare(source, "Elastic Apache sample", {
            "Bash": ["bash", "-c", ranking],
            "pipec": ["bin/pipec", ranking],
        })
    if not shutil.which("unpipe"):
        print("Unpipe unavailable")
