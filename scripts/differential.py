"""Compare fixed read-only pipeline fragments against GNU tools on Linux."""

import os
import random
import subprocess
from concurrent.futures import ThreadPoolExecutor

os.environ["LC_ALL"] = "C"
CLI = os.environ.get("PIPEC", "bin/pipec")


def check(index):
    rng = random.Random(index)
    records = ["ba a a", "a a", "a a a", "", "aa a", "0.log", "b=", "a", "b", "x"]
    data = "\n".join(rng.choices(records, k=rng.randrange(1, 60)))
    if rng.randrange(2):
        data += "\n"
    if index < 3000:
        flags = rng.choice(["-w", "-wo", "-wF", "-wv", "-wc", "-wE"])
        pattern = rng.choice(["a a", "a a a", "a", "aa a", "a a a a", "b"])
        pipeline = f"grep {flags} '{pattern}'"
    else:
        prefix = rng.choice(
            [
                "cat",
                "grep -F a",
                "grep -w 'a a'",
                "grep -E '[.]log$'",
                r"grep -E '\.log$'",
                "grep -vF x",
                "sed s/a/b/g",
                "tr -d x",
            ]
        )
        mid = rng.choice(
            [
                "cut -c1-3",
                "cat",
                "awk '{print $1}'",
                "sed s/a//g",
                "cut -d' ' -f2",
                "tr -d b",
            ]
        )
        rank = "sort | uniq -c | sort -rn"
        suffix = rng.choice(
            [
                "head -2",
                "sort -k2,2",
                "sort -k1,1n",
                "sort -u",
                "wc -l",
                rank + " | wc -l",
                rank + " | head -2 | awk '{print $2}'",
                rank + " | grep -F a",
                "grep -w a",
            ]
        )
        pipeline = " | ".join([prefix, mid, suffix])
    results = []
    for cmd in (["bash", "-c", pipeline], [CLI, "--native-only", pipeline]):
        proc = subprocess.run(cmd, input=data.encode(), capture_output=True, timeout=10)
        results.append((proc.returncode, proc.stdout))
    if results[0] != results[1]:
        return index, pipeline, data, results


if __name__ == "__main__":
    with ThreadPoolExecutor(4) as pool:
        failures = [case for case in pool.map(check, range(18000)) if case]
    print(f"{len(failures)} mismatches in 3000 word and 15000 pipeline comparisons")
    for failure in failures[:10]:
        print(failure)
    raise SystemExit(bool(failures))
