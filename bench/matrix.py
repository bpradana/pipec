"""End-to-end Linux benchmark. Only fixed, trusted commands reach Bash."""
import hashlib
import json
import os
import platform
import random
import resource
import statistics
import subprocess
import tempfile
import time
from pathlib import Path

from run import dataset

RUNS = int(os.getenv("RUNS", "7"))
SMOKE = os.getenv("SMOKE") == "1"
CLI = "bin/pipec"
FILTER = "grep -F api | cut -d ' ' -f 3 | grep -F user1 | wc -l"
COUNTS = "cut -d ' ' -f 3 | sort | uniq -c"
SELECT = 'select(.level == "ERROR") | .user'
JSON_COUNT = f"jq -r '{SELECT}' | sort | uniq -c"


def workloads():
    for rows in (100, 10_000, 100_000, 1_000_000, 3_000_000):
        yield f"scale-{rows}", "log", rows, FILTER
    for label, pipeline in [
        ("wc", "wc -l"),
        ("grep", "grep -F ERROR | wc -l"),
        ("filters", "grep -F api | grep -vF debug | grep -F ERROR | wc -l"),
        ("project", "cut -d ' ' -f 3"),
        ("frequency", COUNTS),
        ("top10", "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10"),
        ("regex", "grep -ic '^0.*error'"),
        ("external-first", "cat | grep -F ERROR | wc -l"),
        ("external-middle", "grep -F ERROR | tr a-z A-Z | grep -F API | wc -l"),
        ("external-last", "grep -F ERROR | cut -d ' ' -f 3 | head -n 9999999"),
        ("external-only", "cat | tr a-z A-Z"),
    ]:
        yield label, "log", 1_000_000, pipeline
    yield "alternation", "log", 1_000_000, r"grep -c '\(INFO\|WARN\)'"
    yield "repeat", "log", 1_000_000, r"grep 'user[0-9]\{3\} ' | wc -l"
    yield "unique-shuffled", "shuffled", 2_000_000, "sort -u"
    yield "freq-shuffled", "shuffled", 2_000_000, "sort | uniq -c"
    for width in (8, 9, 12, 16, 17, 32):
        yield f"freq-{width}B", "padded", 1_000_000, "sort | uniq -c", width
    for name, cmd in [("plain", "sort"), ("reverse", "sort -r")]:
        yield name, "padded", 1_000_000, cmd, 12
    yield "filtered-unique", "log", 1_000_000, "grep -F api | cut -d' ' -f3 | sort -u"
    yield "ere-required", "log", 1_000_000, "grep -E 'user1[0-9]+ .*status=200' | wc -l"
    yield "numeric", "shuffled", 1_000_000, "sort -rn"
    yield "numeric-top", "shuffled", 1_000_000, "sort -rn | head -n 10"
    for percent in (1, 20, 90, 100):
        yield f"match-{percent}pct", "match", 500_000, "grep -F ERROR | cut -d ' ' -f 3 | wc -l", percent
    for keys in (1, 256, 65_536, 500_000):
        yield f"keys-{keys}", "keys", 500_000, COUNTS, keys
    for width in (64, 4096, 262144, 524288):
        yield f"line-{width}B", "line", 32 * 1024**2 // width, "grep -F END | wc -l", width
    for name, pipeline in [
        ("selector", JSON_COUNT),
        ("interpreter", f"jq -r '({SELECT})' | sort | uniq -c"),
        ("projection", "jq -r '.user' | wc -l"),
        ("not-equal", """jq -r 'select(.level != "ERROR") | .user' | wc -l"""),
        ("object", "jq -c '{level,user}' | wc -l"),
        ("array", "jq -c '[.user,.level]' | wc -l"),
        ("two-jq", "jq -c '.user' | jq -r '.' | wc -l"),
    ]:
        yield "json-" + name, "json", 100_000, pipeline


def generate(path, kind, rows, value):
    if kind in ("log", "json"):
        dataset(path, rows, kind == "json")
        return
    with path.open("wb") as stream:
        if kind == "padded":
            rng = random.Random(73)
            for _ in range(rows):
                stream.write(f"{rng.randrange(10_000_000):0{value}d}\n".encode())
            return
        if kind == "shuffled":
            keys = list(range(rows))
            random.Random(73).shuffle(keys)
            for key in keys:
                stream.write(f"{key}\n".encode())
            return
        if kind == "line":
            record = b"x" * (value - 4) + b"END\n"
            for _ in range(rows):
                stream.write(record)
            return
        for i in range(rows):
            level = "ERROR" if kind == "keys" or i % 100 < value else "OTHER"
            key = i % value if kind == "keys" else i % 4096
            stream.write(f"{i:09d} {level} user{key:06d} api GET /items/000 status=200\n".encode())


def measure(cmd, source, env, output=subprocess.DEVNULL):
    with source.open("rb") as stream:
        before = resource.getrusage(resource.RUSAGE_CHILDREN)
        start = time.perf_counter_ns()
        subprocess.run(cmd, stdin=stream, stdout=output, env=env, check=True)
        wall = (time.perf_counter_ns() - start) / 1e6
        after = resource.getrusage(resource.RUSAGE_CHILDREN)
    cpu = after.ru_utime - before.ru_utime + after.ru_stime - before.ru_stime
    return [round(wall, 3), round(cpu * 1000, 3)]


def verify(cmd, source, env):
    with tempfile.TemporaryFile() as output:
        measure(cmd, source, env, output)
        size = output.tell()
        output.seek(0)
        digest = hashlib.file_digest(output, "sha256").hexdigest()
    return size, digest


def benchmark(root, item, env, rng):
    name, kind, rows, pipeline, *params = item
    parameter = params[0] if params else None
    if SMOKE:
        rows = min(rows, 10 if kind == "line" else 2000)
    source, exe = root / "input", root / "worker"
    generate(source, kind, rows, parameter)
    flags = ["--external"] if name.startswith("external-") else []
    build = [CLI, "build", *flags, "-o", exe, pipeline]
    # head can intentionally close the reference sort output early.
    opts = [] if name in ("top10", "numeric-top") else ["-o", "pipefail"]
    commands = {
        "unix": ["bash", "--noprofile", "--norc", *opts, "-c", pipeline],
        "binary": [exe],
        "direct": [CLI, *flags, pipeline],
        "serial": [CLI, *flags, pipeline],
    }
    environments = {mode: env for mode in commands}
    environments["serial"] = dict(env, GOMAXPROCS="1")
    subprocess.run(build, env=env, check=True)
    expected = verify(commands["unix"], source, env)
    for mode in ("binary", "direct", "serial"):
        if verify(commands[mode], source, environments[mode]) != expected:
            raise ValueError(f"{name}: stdout mismatch in {mode}")

    samples = {mode: [] for mode in (*commands, "build")}
    for trial in range(RUNS):
        modes = list(commands)
        rng.shuffle(modes)
        for mode in modes:
            # GNU grep can stop at the first match with stdout on /dev/null.
            output = subprocess.PIPE if name in ("regex", "alternation") else subprocess.DEVNULL
            samples[mode].append(measure(commands[mode], source, environments[mode], output))
        if trial < 3:
            samples["build"].append(measure(build, source, env))
    medians = {mode: statistics.median(s[0] for s in values) for mode, values in samples.items()}
    print(f"{name:22}" + " ".join(f"{k} {v:.2f}" for k, v in medians.items()), flush=True)
    return dict(name=name, kind=kind, rows=rows, parameter=parameter,
                pipeline=pipeline, flags=flags, input_bytes=source.stat().st_size,
                output_bytes=expected[0], sha256=expected[1], executable_bytes=exe.stat().st_size,
                samples=samples)


def main():
    if RUNS < 1:
        raise ValueError("RUNS must be positive")
    versions = {}
    for command in ("go version", "bash --version", "grep --version", "sort --version", "jq --version"):
        versions[command] = subprocess.check_output(command.split(), text=True).splitlines()[0]
    report = dict(platform=platform.platform(), versions=versions, runs=RUNS, smoke=SMOKE,
                  python=platform.python_version(), locale=os.environ["LC_ALL"],
                  available_cpus=len(os.sched_getaffinity(0)) if hasattr(os, "sched_getaffinity") else os.cpu_count(),
                  gomaxprocs=os.getenv("GOMAXPROCS"), seed=73,
                  sample_columns=["wall_ms", "child_cpu_ms"], cases=[])
    rng = random.Random(report["seed"])
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        env = os.environ.copy()
        env.pop("PIPEC_MAX_KEYS", None)
        for item in workloads():
            report["cases"].append(benchmark(root, item, env, rng))
            Path("bin/matrix.json").write_text(json.dumps(report, indent=2) + "\n")


if __name__ == "__main__":
    main()
