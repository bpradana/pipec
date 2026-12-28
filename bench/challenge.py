"""Time the three visible Unpipe pipelines on deterministic synthetic files."""
import argparse
import json
import os
from pathlib import Path
import random
import statistics
import subprocess
import tempfile
import time

CASES = {
    "ips": ("log", """grep ' 50' log | cut -d' ' -f1 | sort | uniq -c | sort -rn | head -5"""),
    "requests": ("log", """cut -d'"' -f2 log | sort | uniq -c | sort -rn | head"""),
    "errors": ("events.json", """jq -r 'select(.level=="error")|.path' events.json | sort | uniq -c | sort -rn"""),
}


def generate(directory, size, rows):
    rng = random.Random(73)
    ips = [f"10.{i >> 16}.{i >> 8 & 255}.{i & 255}" for i in range(65536)]
    paths = [f"/api/items/{i}" for i in range(4096)]
    with (directory / "log").open("wb") as out:
        while out.tell() < size:
            ip = ips[int(rng.random() ** 4 * len(ips))]
            status = rng.choice((200, 200, 200, 200, 200, 301, 404, 500, 502, 503))
            path = rng.choice(paths)
            out.write(f'{ip} - - [01/Jan/2026:00:00:00 +0000] "GET {path} HTTP/1.1" {status} 1234\n'.encode())
    with (directory / "events.json").open("wb") as out:
        for _ in range(rows):
            level = rng.choice(("info", "info", "info", "warn", "error"))
            out.write(f'{{"level":"{level}","path":"{rng.choice(paths)}"}}\n'.encode())


def session_trials(args, directory, filename, query, expected, raw=False):
    cli = args.cli.resolve()
    snapshot = directory / (filename + ".pipec")
    if not raw and not snapshot.exists():
        start = time.perf_counter_ns()
        subprocess.run([cli, "prepare", directory / filename, "-o", snapshot], check=True)
        print(json.dumps(dict(input=filename, prepare_ms=(time.perf_counter_ns() - start) / 1e6)), flush=True)
    # A numeric-only wc line frames each response, including empty rankings.
    options = ["--input", directory / filename] if raw else ["--prepared", snapshot]
    marker = "head -1 | wc -l" if raw else "wc -l"
    request = (query.replace(" " + filename + " |", " |", 1) + f"\n{marker}\n").encode()
    samples = []
    start = time.perf_counter_ns()
    with subprocess.Popen([cli, "session", *options],
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
        for _ in range(args.runs + 1):
            proc.stdin.write(request)
            proc.stdin.flush()
            output = bytearray()
            for line in proc.stdout:
                if line.rstrip(b"\n").isdigit():
                    break
                output.extend(line)
            else:
                raise ValueError("missing session response")
            samples.append((time.perf_counter_ns() - start) / 1e6)
            if output != expected:
                raise ValueError(f"session mismatch for {query}")
            start = time.perf_counter_ns()
        proc.stdin.close()
        if proc.wait() != 0:
            raise ValueError("session failed")
    return dict(startup_and_first_ms=samples[0], repeat_median_ms=statistics.median(samples[1:]),
                repeat_samples_ms=samples[1:])


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--cli", type=Path, default=Path("bin/pipec"))
    parser.add_argument("--runs", type=int, default=7)
    parser.add_argument("--bytes", type=int, default=256_000_000)
    parser.add_argument("--rows", type=int, default=1_000_000)
    args = parser.parse_args()
    if min(args.runs, args.bytes, args.rows) < 1:
        parser.error("runs, bytes and rows must be positive")
    os.environ["LC_ALL"] = "C"
    os.environ.pop("PIPEC_MAX_KEYS", None)
    rng = random.Random(73)
    with tempfile.TemporaryDirectory() as tmp:
        directory = Path(tmp)
        generate(directory, args.bytes, args.rows)
        for name, (filename, query) in CASES.items():
            commands = {
                "bash": ["bash", "--noprofile", "--norc", "-c", query],
                "pipec": [args.cli.resolve(), "--native-only", query],
            }
            samples = {k: [] for k in commands}
            expected = None
            for _ in range(args.runs):
                for mode in rng.sample(list(commands), len(commands)):
                    start = time.perf_counter_ns()
                    result = subprocess.run(commands[mode], cwd=directory, capture_output=True, check=True)
                    samples[mode].append((time.perf_counter_ns() - start) / 1e6)
                    if expected is None:
                        expected = result.stdout
                    if result.stderr or result.stdout != expected:
                        raise ValueError(f"{name} failed verification for {mode}: {result.stderr!r}")
            medians = {k: statistics.median(v) for k, v in samples.items()}
            rescan = session_trials(args, directory, filename, query, expected, raw=True)
            session = session_trials(args, directory, filename, query, expected)
            print(json.dumps(dict(case=name, rescan=rescan, session=session, bytes=(directory / filename).stat().st_size,
                                  median_ms=medians, speedup=medians["bash"]/medians["pipec"],
                                  samples_ms=samples)), flush=True)


if __name__ == "__main__":
    main()
