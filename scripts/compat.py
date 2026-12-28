"""Compare read-only upstream fixtures. Never execute upstream test scripts."""
import collections
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile
import urllib.request

os.environ["LC_ALL"] = "C"
cli = Path(os.environ.get("PIPEC", "bin/pipec")).resolve()
full = "--full" in sys.argv

def fetch(url, digest):
    with urllib.request.urlopen(url, timeout=60) as response:
        data = response.read()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"unexpected fixture checksum for {url}")
    return data

def fixtures():
    archive = fetch("https://ftp.gnu.org/gnu/grep/grep-3.12.tar.xz",
                    "2649b27c0e90e632eadcd757be06c6e9a4f48d941de51e7c0f83ff76408a07b9")
    with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
        for kind, flag in [("bre", "-G"), ("ere", "-E")]:
            rows = tar.extractfile(f"grep-3.12/tests/{kind}.tests").read().splitlines()
            for i, row in enumerate(rows, 1):
                parts = row.split(b"@")
                case = None
                if len(parts) == 3 and parts[0] in (b"0", b"1") and row.isascii():
                    case = (["grep", flag, "--", parts[1].decode()], parts[2]+b"\n")
                yield "grep", f"{kind}-{i}", case

    source = fetch("https://raw.githubusercontent.com/coreutils/coreutils/v9.7/tests/sort/sort.pl",
                   "b988689dc20807bdfae36b54b1fcfa6c52cfb315a4468444e9f9456348d448ff")
    for i, row in enumerate(source.decode().splitlines(), 1):
        if not re.match(r"""^\s*\[['"]""", row):
            continue
        # Only literal single-input cases and a fixed set of read-only options.
        m = re.match(r"""^\["[^"]+", '([-nsru ]+)', \{IN=>("[^"$@]*")\}, \{OUT=>""", row)
        case = None
        if m and all(re.fullmatch("-[nsru]+", x) for x in m[1].split()):
            try:
                case = (["sort", *m[1].split()], json.loads(m[2]).encode())
            except ValueError:
                pass
        yield "sort", f"sort-{i}", case

    source = fetch("https://raw.githubusercontent.com/jqlang/jq/jq-1.8.1/tests/jq.test",
                   "f182d4c772688fd7fabceb3b3338ad48427f072c1dae9622d9177cb031c16d41")
    for i, group in enumerate(re.split(r"\n\s*\n", source.decode()), 1):
        lines = [line for line in group.splitlines() if line and not line.startswith("#")]
        if not lines:
            continue
        case = None
        if len(lines) >= 3 and re.fullmatch(r"(?:[.][a-zA-Z0-9_]*|true|false|null|-?[0-9]+|\[\]|\{\}|[.]\[\])", lines[0]):
            try:
                json.loads(lines[1])
                case = (["jq", "-c", lines[0]], lines[1].encode()+b"\n")
            except ValueError:
                pass
        yield "jq", f"jq-{i}", case

def run(args, data):
    p = subprocess.run(args, input=data, capture_output=True, timeout=5)
    return p.returncode, p.stdout

results = collections.defaultdict(collections.Counter)
failures = []
with tempfile.TemporaryDirectory() as root:
    os.chdir(root)
    for tool, name, case in fixtures():
        counts = results[tool]
        counts["total"] += 1
        if case is None:
            counts["excluded"] += 1
            continue
        if not full and counts["tested"] >= 8:
            continue
        args, data = case
        counts["tested"] += 1
        want = run(args, data)
        got = run([cli, *args], data)
        native = run([cli, "--native-only", *args], data)
        if got != want or (native[0] != 2 and native != want):
            failures.append(name)
            counts["failed"] += 1
        else:
            counts["native" if native == want else "fallback"] += 1

print("| Suite | Fixture records | Excluded | Tested | Native passes | Fallback passes | Failures | Pass rate |")
print("|---|---:|---:|---:|---:|---:|---:|---:|")
for tool, c in results.items():
    rate = (c["native"] + c["fallback"]) / max(1, c["tested"])
    print(f'| {tool} | {c["total"]} | {c["excluded"]} | {c["tested"]} | {c["native"]} | {c["fallback"]} | {c["failed"]} | {rate:.1%} |')
print("\nExcluded records include annotated or invalid grep cases, nonliteral Perl fixtures, and jq programs outside the read-only allowlist. Rates cover tested records only.")
if failures:
    print("\nFailures", ", ".join(failures))
if failures or len(results) != 3 or any(not c["tested"] for c in results.values()):
    sys.exit(1)
