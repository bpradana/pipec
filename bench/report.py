"""Render the matrix without third-party Python packages."""
import json
import statistics
import sys
from pathlib import Path


def median(case, mode, column=0):
    return statistics.median(sample[column] for sample in case["samples"][mode])


def challenge_rows(matrix):
    path = matrix.with_name("challenge-results.jsonl")
    if not path.exists():
        return []
    labels = {"ips": "Top five IPs", "requests": "Top ten requests", "errors": "All error paths"}
    rows = []
    for line in path.read_text().splitlines():
        entry = json.loads(line)
        if "case" in entry:
            samples = entry["samples_ms"]
            bash = statistics.median(samples["bash"])
            direct = statistics.median(samples["pipec"])
            rows.append((labels[entry["case"]], bash, direct, bash / direct))
    return rows


def report(data, extra=()):
    cases = data["cases"]
    print("# End-to-end pipeline benchmark\n")
    if data["smoke"]:
        print("**Smoke test with shortened inputs. Use this run to check correctness only.**\n")
    print(f"{len(cases)} workloads, {data['runs']} execution rounds per workload. "
          f"Each pipec configuration matched Bash output length and SHA-256 before timing.\n")
    print(f"The benchmark ran on `{data['platform']}` "
          f"with `{data['versions']['go version']}`, "
          f"`GOMAXPROCS={data['gomaxprocs'] or 'default'}` and `LC_ALL={data.get('locale', 'C')}`.\n")
    print("Times are medians in milliseconds, including startup. Speedup divides Bash time by pipec time. "
          "Ratios above 1× favor pipec. Direct runs the CLI. Serial runs the CLI with GOMAXPROCS=1. "
          "Binary runs the saved program. Build measures compilation separately.\n")
    ratios = {c["name"]: median(c, "unix") / median(c, "direct") for c in cases}
    print(f"Median direct speedup across workloads was **{statistics.median(ratios.values()):.2f}×**. "
          f"The range was {min(ratios.values()):.2f}× (`{min(ratios, key=ratios.get)}`) "
          f"to {max(ratios.values()):.2f}× (`{max(ratios, key=ratios.get)}`).\n")
    for mode, name in [("direct", "Direct CLI"), ("binary", "Prebuilt executable"), ("serial", "Single-core CLI")]:
        wins = sum(median(c, mode) < median(c, "unix") for c in cases)
        print(f"- {name} was faster than Bash on {wins} of {len(cases)} cases.")
    print("\nThese counts describe this test matrix. They do not predict the mix of jobs on another system. "
          "See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).\n")
    if extra:
        print("## Unpipe screenshot workloads\n")
        print("These separate synthetic trials compare fresh pipec processes with Bash. "
              "The 41-workload statistics exclude these trials. "
              "See [inputs and session timings](README.md#unpipe-screenshot-workloads) "
              "and [raw samples](challenge-results.jsonl).\n")
        print("| Workload | Bash | pipec | Speedup |")
        print("| --- | ---: | ---: | ---: |")
        for label, bash, direct, ratio in extra:
            print(f"| {label} | {bash:,.2f} ms | {direct:.2f} ms | {ratio:.2f}× |")
        print()
    print("## Wall time\n")
    print("| Case | MiB | Unix | Direct | Direct speedup | Binary | Binary speedup | Serial | Build |")
    print("| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
    for c in cases:
        unix, direct, binary, serial, build = (median(c, mode) for mode in ("unix", "direct", "binary", "serial", "build"))
        print(f"| {c['name']} | {c['input_bytes']/2**20:.3f} | {unix:.2f} | {direct:.2f} | "
              f"{unix/direct:.2f}× | {binary:.2f} | {unix/binary:.2f}× | {serial:.2f} | {build:.2f} |")
    print("\n## Throughput, CPU and variation\n")
    print("Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. "
          "MAD is median absolute deviation of elapsed time in milliseconds.\n")
    print("| Case | Unix MiB/s | Direct MiB/s | Binary MiB/s | Unix CPU | Direct CPU | Binary CPU | Unix MAD | Direct MAD | Binary MAD |")
    print("| --- |" + " ---: |" * 9)
    modes = ("unix", "direct", "binary")
    for c in cases:
        rate = [c["input_bytes"] * 1000 / 2**20 / median(c, mode) for mode in modes]
        cpu = [median(c, mode, 1) for mode in modes]
        mad = [statistics.median(abs(s[0] - median(c, mode)) for s in c["samples"][mode]) for mode in modes]
        print(f"| {c['name']} | " + " | ".join(f"{x:.2f}" for x in rate + cpu + mad) + " |")
    print("\n## Reference commands\n")
    for pipeline in dict.fromkeys(c["pipeline"] for c in cases):
        names = [c["name"] for c in cases if c["pipeline"] == pipeline]
        print(f"- {', '.join(names)} {'uses' if len(names) == 1 else 'use'} `{pipeline}`.")


if __name__ == "__main__":
    matrix = Path(sys.argv[1])
    report(json.loads(matrix.read_text()), challenge_rows(matrix))
