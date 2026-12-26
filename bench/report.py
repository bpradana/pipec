"""Render the matrix without third-party Python packages."""
import json
import math
import statistics
import sys
from pathlib import Path


def median(case, mode, column=0):
    return statistics.median(sample[column] for sample in case["samples"][mode])


def crossover(unix, hit, miss):
    if hit >= unix:
        return "n/a"
    # miss + (n - 1) * hit <= n * unix
    return str(max(1, math.ceil((miss - hit) / (unix - hit))))


def report(data):
    cases = data["cases"]
    print("# End-to-end pipeline benchmark\n")
    print("All times are medians in milliseconds. Ratios above 1× favor pipec. "
          "The cached column measures the default CLI including startup and cache lookup. "
          "The binary column runs the saved executable directly.\n")
    for mode, name in [("cached", "Cached CLI"), ("binary", "Prebuilt executable"), ("miss", "Empty pipec cache")]:
        wins = sum(median(c, mode) < median(c, "unix") for c in cases)
        print(f"- {name} was faster than Bash on {wins} of {len(cases)} cases.")
    print("\nThese counts describe this test matrix. They do not predict the mix of jobs on another system. "
          "See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).\n")
    print("## Wall time\n")
    print("| Case | MiB | Unix | Cached | Cached speedup | Binary | Binary speedup | Miss | Build | Break-even runs |")
    print("| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
    for c in cases:
        unix, hit, binary, miss, build = (median(c, mode) for mode in ("unix", "cached", "binary", "miss", "build"))
        print(f"| {c['name']} | {c['input_bytes']/2**20:.3f} | {unix:.2f} | {hit:.2f} | "
              f"{unix/hit:.2f}× | {binary:.2f} | {unix/binary:.2f}× | {miss:.2f} | {build:.2f} | "
              f"{crossover(unix, hit, miss)} |")
    print("\n## Throughput, CPU and variation\n")
    print("Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. "
          "MAD is median absolute deviation of elapsed time in milliseconds.\n")
    print("| Case | Unix MiB/s | Cached MiB/s | Binary MiB/s | Unix CPU | Cached CPU | Binary CPU | Unix MAD | Cached MAD | Binary MAD |")
    print("| --- |" + " ---: |" * 9)
    modes = ("unix", "cached", "binary")
    for c in cases:
        rate = [c["input_bytes"] * 1000 / 2**20 / median(c, mode) for mode in modes]
        cpu = [median(c, mode, 1) for mode in modes]
        mad = [statistics.median(abs(s[0] - median(c, mode)) for s in c["samples"][mode]) for mode in modes]
        print(f"| {c['name']} | " + " | ".join(f"{x:.2f}" for x in rate + cpu + mad) + " |")
    print("\n## Reference commands\n")
    for pipeline in dict.fromkeys(c["pipeline"] for c in cases):
        names = [c["name"] for c in cases if c["pipeline"] == pipeline]
        print(f"- {', '.join(names)} use `{pipeline}`.")


if __name__ == "__main__":
    report(json.loads(Path(sys.argv[1]).read_text()))
