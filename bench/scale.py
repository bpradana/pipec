"""Fresh-process trials on large regular files, with correctness checks."""
import argparse
import json
import os
from pathlib import Path
import random
import statistics
import subprocess
import tempfile
import time

from run import dataset

QUERIES = {
    "objects": ("json", "jq -c '{level,user}' | wc -l"),
    "users": ("json", "jq -r '.user' | wc -l"),
    "errors": ("json", """jq -r 'select(.level == "ERROR") | .user' | sort | uniq -c"""),
    "counts": ("json", "jq -r '.user' | sort | uniq -c"),
    "numeric-count": ("numbers", "sort -n | wc -l"),
    "numeric-top": ("numbers", "sort -rn | head -n 10"),
    "log-count": ("log", "grep -F ERROR | cut -d' ' -f3 | wc -l"),
    "log-top": ("log", "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10"),
}


def generate(path, kind, rows):
    if kind != "numbers":
        dataset(path, rows, kind == "json")
        return
    rng = random.Random(73)
    with path.open("wb") as stream:
        for _ in range(rows):
            stream.write(f"{rng.randrange(1_000_000)}\n".encode())


def compare(path, name, args):
    query = QUERIES[name][1]
    options = [] if name in ("numeric-top", "log-top") else ["-o", "pipefail"]
    commands = {
        "bash": ["bash", "--noprofile", "--norc", *options, "-c", query],
        "direct": [args.cli, "--native-only", query],
    }
    if args.baseline:
        commands["baseline"] = [args.baseline, "--native-only", query]
    times = {k: [] for k in commands}
    expected = None
    rng = random.Random(73)
    for _ in range(args.runs):
        for mode in rng.sample(list(commands), len(commands)):
            with path.open("rb") as data:
                start = time.perf_counter_ns()
                result = subprocess.check_output(commands[mode], stdin=data)
                times[mode].append((time.perf_counter_ns() - start) / 1e6)
            if expected is None:
                expected = result
            if result != expected:
                raise ValueError(f"{name}: output mismatch for {mode}")
    medians = {k: statistics.median(v) for k, v in times.items()}
    print(json.dumps(dict(case=name, rows=args.rows, size=path.stat().st_size,
                          median_ms=medians, speedup=medians["bash"]/medians["direct"],
                          samples_ms=times)), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--cli", default="bin/pipec")
    parser.add_argument("--baseline")
    parser.add_argument("--case", action="append", choices=QUERIES)
    parser.add_argument("--runs", type=int, default=7)
    parser.add_argument("--rows", type=int, default=1_000_000)
    args = parser.parse_args()
    if args.rows < 1 or args.runs < 1:
        parser.error("rows and runs must be positive")
    os.environ.pop("PIPEC_MAX_KEYS", None)
    for kind in ("json", "numbers", "log"):
        selected = [k for k in args.case or QUERIES if QUERIES[k][0] == kind]
        if selected:
            with tempfile.TemporaryDirectory() as tmp:
                path = Path(tmp) / "data"
                generate(path, kind, args.rows)
                for name in selected:
                    compare(path, name, args)
