"""Compare raw, prepared, and persistent execution on fixed inputs."""
import argparse
import json
import math
import os
import random
import resource
import statistics
import subprocess
import tempfile
import time
from pathlib import Path

from matrix import generate, workloads

# Only these fixed workload definitions reach Bash. Arguments select case names.
def cases():
    for name, kind, rows, query, *params in workloads():
        for scale, n in (("original", rows), ("tiny", 25), ("small", 257),
                         ("medium", 8193), ("large", 131073)):
            if kind == "line" and scale != "original":
                n = {"tiny": 1, "small": 3, "medium": 17, "large": 97}[scale]
            if name.startswith("scale-") and scale != "original":
                n *= {"scale-100": 1, "scale-10000": 2, "scale-100000": 4,
                      "scale-1000000": 8, "scale-3000000": 16}[name]
            yield name, scale, kind, n, query, params[0] if params else None


def measure(command, data):
    before = resource.getrusage(resource.RUSAGE_CHILDREN)
    start = time.perf_counter_ns()
    result = subprocess.run(command, stdin=data, stdout=subprocess.PIPE, check=True)
    elapsed = (time.perf_counter_ns() - start) / 1e6
    after = resource.getrusage(resource.RUSAGE_CHILDREN)
    cpu = (after.ru_utime + after.ru_stime - before.ru_utime - before.ru_stime) * 1000
    return result.stdout, elapsed, cpu


def compare_revisions(args):
    """Compare direct execution against a reference binary on identical data."""
    binaries = {"initial": args.baseline, "latest": args.cli}
    rng = random.Random(73)
    with tempfile.TemporaryDirectory() as directory:
        src = Path(directory) / "data"
        for name, kind, rows, query, *params in workloads():
            generate(src, kind, rows, params[0] if params else None)
            samples = {key: [] for key in binaries}
            expected = None
            for _ in range(args.runs):
                for key in rng.sample(list(binaries), 2):
                    with src.open("rb") as data:
                        start = time.perf_counter_ns()
                        output = subprocess.check_output(
                            [binaries[key], "--native-only", query], stdin=data)
                        samples[key].append((time.perf_counter_ns() - start) / 1e6)
                    if expected is None:
                        expected = output
                    if expected != output:
                        raise ValueError(f"{name}: output differs across revisions")
            ratio = statistics.median(samples["initial"]) / statistics.median(samples["latest"])
            print(json.dumps(dict(case=name, samples=samples, speedup=ratio)), flush=True)


def benchmark(item, args):
    name, scale, kind, n, query, param = item
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        src, snap = root / "data", root / "snapshot"
        generate(src, kind, n, param)
        _, setup, _ = measure([args.cli, "prepare", src, "-o", snap], subprocess.DEVNULL)
        flags = [] if name in ("top10", "numeric-top") else ["-o", "pipefail"]
        modes = {
            "bash": ["bash", "--noprofile", "--norc", *flags, "-c", query],
            "go": [args.cli, "--native-only", query],
            "prepared": [args.cli, "--prepared", snap, query],
        }
        if args.baseline:
            modes["baseline"] = [args.baseline, "--native-only", query]
        samples = {key: [] for key in modes}
        rng = random.Random(73)
        with src.open("rb") as data:
            expected = measure(modes["bash"], data)[0]
        for _ in range(args.runs):
            for key in rng.sample(list(modes), len(modes)):
                with src.open("rb") as data:
                    output, wall, cpu = measure(modes[key], data)
                if output != expected:
                    raise ValueError(f"{name}/{scale}: {key} output mismatch")
                samples[key].append((wall, cpu))
        # Count queries have exactly one output line. Include request/response I/O.
        if query.endswith("wc -l") or name in ("regex", "alternation"):
            session_start = time.perf_counter_ns()
            with subprocess.Popen([args.cli, "session", "--prepared", snap],
                                  stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
                start = session_start
                times = []
                for i in range(args.runs + 1):
                    proc.stdin.write((query + "\n").encode())
                    proc.stdin.flush()
                    if proc.stdout.readline() != expected:
                        raise ValueError(f"{name}/{scale}: session mismatch")
                    times.append((time.perf_counter_ns() - start) / 1e6)
                    start = time.perf_counter_ns()
                proc.stdin.close()
                if proc.wait():
                    raise ValueError(f"{name}/{scale}: session failed")
            samples["session-repeat"] = [(v, None) for v in times[1:]]
        report = {}
        for key, values in samples.items():
            wall = sorted(v[0] for v in values)
            report[key] = dict(median_ms=statistics.median(wall),
                               p95_ms=wall[math.ceil(len(wall)*.95)-1],
                               cpu_ms=statistics.median(v[1] for v in values)
                               if values[0][1] is not None else None)
        for mode in report.values():
            mode["speedup"] = report["bash"]["median_ms"] / mode["median_ms"]
        saved = report["go"]["median_ms"] - report["prepared"]["median_ms"]
        return dict(prepared_break_even_queries=math.ceil(setup/saved) if saved > 0 else None,
                    name=name, scale=scale, rows=n, input_bytes=src.stat().st_size,
                    snapshot_bytes=snap.stat().st_size, prepare_ms=setup,
                    session_first_ms=times[0] if "session-repeat" in samples else None,
                    results=report)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--cli", default="bin/pipec")
    parser.add_argument("--baseline")
    parser.add_argument("--paired", action="store_true", help="Compare only two CLI binaries on the original 41 cases")
    parser.add_argument("--runs", type=int, default=15)
    parser.add_argument("--scale", choices=["original", "tiny", "small", "medium", "large"])
    parser.add_argument("--case", action="append", choices=[w[0] for w in workloads()])
    args = parser.parse_args()
    if args.runs < 1:
        parser.error("runs must be positive")
    os.environ.pop("PIPEC_MAX_KEYS", None)
    if args.paired:
        if not args.baseline or args.case or args.scale:
            parser.error("--paired requires --baseline and runs the complete original matrix")
        compare_revisions(args)
        raise SystemExit(0)
    for item in cases():
        if (not args.scale or item[1] == args.scale) and (not args.case or item[0] in args.case):
            print(json.dumps(benchmark(item, args)), flush=True)
