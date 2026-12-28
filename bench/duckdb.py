"""Matched CLI benchmarks. Run via mise run bench-docker inside Linux ARM64."""

import hashlib
import json
import os
from pathlib import Path
import random
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

from run import dataset

for tool in ("pipec", "duckdb", "jaq", "mlr"):
    shutil.copy("/bench/" + tool, tool)
os.environ.update(HOME="/tmp", PATH="/tmp:" + os.environ["PATH"])
seed = int(os.getenv("SEED", "73"))
rounds = int(os.getenv("RUNS", "7"))
rng = random.Random(seed)
data = Path("input")
versions = {
    t: subprocess.check_output([t, "--version"], text=True).strip()
    for t in ("pipec", "duckdb", "jaq", "mlr")
}
print(
    json.dumps(
        dict(
            versions=versions,
            cpus=sorted(os.sched_getaffinity(0)),
            seed=seed,
            rounds=rounds,
        )
    ),
    flush=True,
)


def run(args):
    with data.open("rb") as stream, tempfile.TemporaryFile() as errors:
        start = time.perf_counter_ns()
        with subprocess.Popen(
            args, stdin=stream, stdout=subprocess.PIPE, stderr=errors
        ) as p:
            output = p.stdout.read()
            _, status, usage = os.wait4(p.pid, 0)
            p.returncode = os.waitstatus_to_exitcode(status)
            wall = (time.perf_counter_ns() - start) / 1e6
        if p.returncode:
            errors.seek(0)
            raise RuntimeError((args, p.returncode, errors.read(400)))
    return output, [
        round(wall, 3),
        round((usage.ru_utime + usage.ru_stime) * 1000, 3),
        usage.ru_maxrss,
    ]


def case(name, pipeline, reference, query, columns, mlr=None):
    if os.getenv("ONLY") and name not in os.environ["ONLY"].split(","):
        return
    if "read_json_auto" in query:
        fixed = query.replace("read_json_auto(", "read_json(").replace(
            "format='newline_delimited')",
            "format='newline_delimited',columns={" + columns + "})",
        )
    else:
        fixed = query.replace(",all_varchar=true", "").replace(
            "header=false)", "header=false,auto_detect=false,columns={" + columns + "})"
        )
    duck = ["duckdb", "-noheader", "-list", "-c"]
    cmds = {
        "pipec": ["pipec", "--native-only", pipeline],
        "auto": duck + ["SET threads=6; " + query],
        "fixed": duck + ["SET threads=6; " + fixed],
    }
    if os.getenv("RIVALS"):
        cmds[reference[0]] = reference
        if mlr:
            cmds["Miller"] = ["mlr", *mlr]
    expected, _ = run(reference)
    samples = {label: [] for label in cmds}

    def measure(label):
        out, sample = run(cmds[label])
        if out != expected:
            raise ValueError(
                (name, label, len(out), len(expected), out[:120], expected[:120])
            )
        return sample

    for key in cmds:
        measure(key)

    def collect(n):
        for _ in range(n):
            order = list(cmds)
            rng.shuffle(order)
            for label in order:
                samples[label].append(measure(label))
        return {k: statistics.median(s[0] for s in v) for k, v in samples.items()}

    times = collect(rounds)

    def speed():
        return min(times["auto"], times["fixed"]) / times["pipec"]

    if 0.95 < speed() < 1.05 and 7 <= rounds < 15:
        times = collect(15 - rounds)
    print(
        json.dumps(
            dict(
                rows=rows,
                case=name,
                input_bytes=data.stat().st_size,
                output_bytes=len(expected),
                sha256=hashlib.sha256(expected).hexdigest(),
                commands=cmds,
                reference=reference,
                median_ms=times,
                speedup=round(speed(), 4),
                columns=["wall_ms", "cpu_ms", "peak_rss_KiB"],
                samples=samples,
            )
        ),
        flush=True,
    )


def json_rows(kind):
    r = random.Random(seed)
    with data.open("w") as f:
        for i in range(rows):
            user = "user" + str(r.randrange(4096))
            level = "INFO" if i % 5 else "ERROR"
            if kind == "escaped":
                row = dict(
                    level="INFO",
                    user=('a"b\\c' if i % 3 == 0 else "simple") + str(i % 4096),
                )
            elif kind == "nested":
                actor = {"name": user} if i % 7 else {}
                row = {
                    "request": {"actor": actor, "id": i} if i % 13 else None,
                    "level": level,
                }
            elif kind == "mixed":
                row = dict(user=user, level=level, ok=bool(i % 2), n=i)
                if i % 3 == 0:
                    row = dict(level=level, tags=["api", "web"], user=None)
                elif i % 5 == 0:
                    row = dict(level=level, n=i)
                elif i % 7 == 0:
                    row = dict(level=level, user=user)
            else:
                row = dict(
                    level=level,
                    user=("東京", "🚲", "é", "مرحبا", '雪"\\', "ß")[i % 6] + user,
                )
            f.write(
                json.dumps(
                    row,
                    ensure_ascii=kind == "unicode" and i % 3 == 1,
                    separators=(",", ":"),
                )
                + "\n"
            )


def suite():
    text = "read_csv('/dev/stdin',delim=' ',header=false,all_varchar=true)"
    cols = ",".join(f"'column{i}':'VARCHAR'" for i in range(9))
    cut = "cut -d' ' -f3"
    ml = ["--nidx", "--fs", "space"]
    dataset(data, rows, False)
    line = "concat_ws(' ', " + ",".join(f"column{i}" for i in range(9)) + ")"
    for label, pipeline, order in [
        ("sort_field", "sort -k3,3", "column2, column0"),
        ("sort_number_field", "sort -k1,1n", "column0::BIGINT"),
        ("sort_field_head", "sort -k3,3 | head -5", "column2, column0 LIMIT 5"),
    ]:
        case(
            label,
            pipeline,
            ["bash", "-c", pipeline],
            f"SELECT {line} FROM {text} ORDER BY {order}",
            cols,
        )
    word = "grep -wE 'ERROR|WARN' | wc -l"
    case(
        "word",
        word,
        ["bash", "-c", word],
        f"SELECT count(*) FROM {text} WHERE column1 IN ('ERROR','WARN')",
        cols,
    )
    chain = " | ".join(["sed s/x/y/g"] * 256)
    case(
        "sed_chain",
        chain,
        ["bash", "-c", chain],
        f"SELECT replace({line},'x','y') FROM {text}",
        cols,
    )
    for name, cmd, expr, opts in [
        ("field", cut, "column2 FROM " + text, ["cut", "-f", "3"]),
        (
            "error_users",
            "grep -F ERROR | " + cut,
            "column2 FROM " + text + " WHERE column1='ERROR'",
            ["filter", '$2=="ERROR"', "then", "cut", "-f", "3"],
        ),
        (
            "unique_users",
            cut + " | sort -u",
            "column2 FROM " + text + " GROUP BY column2 ORDER BY column2",
            ["uniq", "-f", "3", "then", "sort", "-f", "3"],
        ),
        (
            "top10",
            cut + " | sort | uniq -c | sort -rn | head -n 10",
            "printf('%7d %s',count(*),column2) FROM "
            + text
            + " GROUP BY column2 ORDER BY count(*) DESC,column2 DESC LIMIT 10",
            [
                "count",
                "-g",
                "3",
                "then",
                "sort",
                "-nr",
                "count",
                "-r",
                "3",
                "then",
                "head",
                "-n",
                "10",
                "then",
                "put",
                "-q",
                'print fmtnum($count,"%7d")." ".$3',
            ],
        ),
    ]:
        case(name, cmd, ["bash", "-c", cmd], "SELECT " + expr, cols, ml + opts)
        if name == "top10":
            # Name-like, variable-length keys with a skew toward frequent users.
            first = "ana joseph maya alex haruto grace nadia samuel nora fatima lina lucas isaac devon mei olivia".split()
            last = "singh rodriguez nguyen murphy kim chen ibrahim santos thompson lee garcia shah wilson patel khan tan".split()
            names = [f"{a}.{b}-{c}" for a in first for b in last for c in last]
            r = random.Random(seed)
            r.shuffle(names)
            with data.open("w") as f:
                for i in range(rows):
                    user = names[int(r.random() ** 2 * len(names))]
                    level = "ERROR" if i % 5 == 0 else "INFO"
                    msg = "debug" if i % 7 == 0 else "request"
                    f.write(
                        f"{i:09d} {level} {user} api {msg} GET /items/{i % 1000} status=200 latency=3ms\n"
                    )
            case(
                "top10_names",
                cmd,
                ["bash", "-c", cmd],
                "SELECT " + expr,
                cols,
                ml + opts,
            )
    if not os.getenv("ONLY") or "escaped_dot" in os.environ["ONLY"].split(","):
        with data.open("w") as f:
            for i in range(rows):
                ext = (".log", ".txt", ".log.gz", "-log")[i % 4]
                f.write(f"/var/log/api/worker-{i:09d}{ext}\n")
        match = r"grep -E '\.log$' | wc -l"
        case(
            "escaped_dot",
            match,
            ["bash", "-c", match],
            "SELECT count(*) FROM read_csv('/dev/stdin',header=false,all_varchar=true) WHERE ends_with(column0,'.log')",
            "'column0':'VARCHAR'",
        )
    dataset(data, rows, True)
    js = "read_json_auto('/dev/stdin',format='newline_delimited')"
    cols = "'user':'VARCHAR','level':'VARCHAR','msg':'VARCHAR'"
    for name, expr, where, opts in [
        ("json_user", ".user", "", []),
        (
            "json_errors",
            'select(.level == "ERROR") | .user',
            " WHERE level='ERROR'",
            ["filter", '$level=="ERROR"', "then"],
        ),
    ]:
        case(
            name,
            "jq -r '" + expr + "'",
            ["jaq", "-r", expr],
            'SELECT "user" FROM ' + js + where,
            cols,
            ["--ijson", "--onidx", *opts, "cut", "-f", "user"],
        )
    for kind in ["json", "escaped", "mixed", "unicode", "nested"]:
        if kind != "json":
            json_rows(kind)
        if kind == "nested":
            expr = ".request.actor.name"
            case(
                kind,
                "jq -r " + expr,
                ["jaq", "-r", expr],
                "SELECT coalesce(request.actor.name,'null') FROM " + js,
                "'request':'STRUCT(actor STRUCT(name VARCHAR),id BIGINT)','level':'VARCHAR'",
            )
        else:
            fields = cols if kind == "json" else "'user':'VARCHAR','level':'VARCHAR'"
            if kind == "mixed":
                fields += ",'tags':'VARCHAR[]','ok':'BOOLEAN','n':'BIGINT'"
            case(
                kind + "_object",
                "jq -c '{user,level}'",
                ["jaq", "-c", "{user,level}"],
                """SELECT json_object('user',"user",'level',level) FROM """ + js,
                fields,
            )
    r = random.Random(seed)
    with data.open("w") as f:
        for _ in range(rows):
            f.write(str(r.randrange(-1000000000, 1000000000)) + "\n")
    case(
        "numeric_sort",
        "sort -n",
        ["sort", "-n"],
        "SELECT column0 FROM read_csv('/dev/stdin',header=false) ORDER BY column0",
        "'column0':'BIGINT'",
        ml + ["sort", "-n", "1"],
    )
    for width in (9, 17):
        r = random.Random(seed)
        with data.open("w") as f:
            for _ in range(rows):
                f.write(f"{r.randrange(rows * 10):0{width}d}\n")
        case(
            "frequency_" + str(width),
            "sort | uniq -c",
            ["bash", "-c", "sort | uniq -c"],
            "SELECT printf('%7d %s', count(*),column0) FROM read_csv('/dev/stdin',header=false,all_varchar=true) GROUP BY column0 ORDER BY column0",
            "'column0':'VARCHAR'",
            ml
            + [
                "count",
                "-g",
                "1",
                "then",
                "sort",
                "-f",
                "1",
                "then",
                "put",
                "-q",
                'print fmtnum($count,"%7d")." ".$1',
            ],
        )


for rows in map(int, sys.argv[1:]):
    suite()
