"""Run fixed, trusted workloads. Pass input on stdin in both cases."""
import json
import os
import platform
import statistics
import subprocess
import tempfile
import time
from pathlib import Path

os.environ["LC_ALL"] = "C"
RUNS = int(os.getenv("RUNS", "7"))
ROWS = int(os.getenv("ROWS", "1000000"))
CASES = [
    ("control", "grep -F ERROR | wc -l"),
    ("filters", "grep -F api | grep -vF debug | grep -F ERROR | wc -l"),
    ("fields", "grep -F api | cut -d ' ' -f 3 | grep -F user1 | wc -l"),
    ("frequency", "cut -d ' ' -f 3 | sort | uniq -c"),
    ("json-gojq", """jq -r '(select(.level == "ERROR") | .user)' | sort | uniq -c"""),
    ("json", """jq -r 'select(.level == "ERROR") | .user' | sort | uniq -c"""),
]


def dataset(path, rows, is_json):
    with path.open("w") as f:
        for i in range(rows):
            level = "ERROR" if i % 5 == 0 else "INFO"
            user = f"user{(i * 7919) % 4096}"
            msg = "debug" if i % 7 == 0 else "request"
            if is_json:
                f.write(f'{{"level":"{level}","user":"{user}","msg":"{msg}"}}\n')
            else:
                f.write(f"{i:09d} {level} {user} api {msg} GET /items/{i % 1000} status=200 latency=3ms\n")


def measure(cmd, path, capture=False):
    with path.open("rb") as data:
        start = time.perf_counter_ns()
        proc = subprocess.run(cmd, stdin=data, check=True,
                              stdout=subprocess.PIPE if capture else subprocess.DEVNULL)
        return (time.perf_counter_ns() - start) / 1e6, proc.stdout


def main(root):
    text, js = root / "text", root / "json"
    dataset(text, ROWS, False)
    dataset(js, ROWS // 4, True)
    report = dict(platform=platform.platform(), rows=ROWS, runs=RUNS, cases=[])
    for cmd in ("go version", "bash --version", "grep --version", "sort --version", "jq --version"):
        report[cmd] = subprocess.check_output(cmd.split(), text=True).splitlines()[0]
    for name, pipeline in CASES:
        data = js if name.startswith("json") else text
        exe = root / ("compiled-" + name)
        build = ["bin/pipec", "build", "-o", exe, pipeline]
        commands = [["bash", "--noprofile", "--norc", "-o", "pipefail", "-c", pipeline], [exe]]
        subprocess.run(build, check=True)
        builds = [measure(build, data)[0] for _ in range(3)]
        if measure(commands[0], data, True)[1] != measure(commands[1], data, True)[1]:
            raise RuntimeError(f"output mismatch for {name}")
        samples = [[], []]
        for i in range(RUNS):
            for j in (i % 2, 1 - i % 2):
                samples[j].append(measure(commands[j], data)[0])
        unix, fused = map(statistics.median, samples)
        print(f"{name:12} Unix {unix:8.2f} ms   pipec {fused:8.2f} ms   "
              f"{unix/fused:.2f}x   build {statistics.median(builds):.2f} ms", flush=True)
        report["cases"].append(dict(name=name, pipeline=pipeline, bytes=data.stat().st_size,
                                    build_ms=builds, unix_ms=samples[0], pipec_ms=samples[1]))
    Path("bin/results.json").write_text(json.dumps(report, indent=2) + "\n")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        main(Path(tmp))
