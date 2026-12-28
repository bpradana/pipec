<h1 align="center">pipec</h1>
<p align="center"><strong>your existing pipeline, just faster</strong></p>

<p align="center">
  <a href="https://github.com/bpradana/pipec/actions/workflows/ci.yml"><img alt="Build and tests" src="https://github.com/bpradana/pipec/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/bpradana/pipec/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/bpradana/pipec?color=3978b8"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-23866d"></a>
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#see-what-runs">Explain</a> ·
  <a href="#try-it">Try it</a> ·
  <a href="#examples">Examples</a> ·
  <a href="#benchmarks">Benchmarks</a> ·
  <a href="docs/reference.md">Reference</a>
</p>

**You need the top 10 users. Why sort a million lines?**

pipec sees the whole pipeline. It counts users in parallel, then keeps just ten candidates for the final ranking.

```sh
pipec "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10" < access.log
```

**321.2 ms → 16.9 ms** on a million log lines with numeric user IDs. That’s **19× faster** than the GNU pipeline and **5.7× faster** than the DuckDB CLI in [this test](#benchmarks).

[![Top 10 users on one million rows. pipec 16.9 ms, DuckDB 96.2 ms, GNU tools 321.2 ms, Miller 789.9 ms.](bench/top-users.svg)](docs/benchmarks.md)

Keep using `grep`, `cut`, `awk`, `sort`, `uniq` and `jq`. pipec combines supported stages in one process and reads regular files across CPU cores. It works with plain files, gzip and stdin.

## Install

```sh
go install github.com/bpradana/pipec@latest
```

Use Go 1.26+ or [download a release](https://github.com/bpradana/pipec/releases) for Linux or macOS. [Homebrew](Formula/pipec.rb) · [Verify packages](docs/releases.md#verify-and-install)

## See what runs

**Three commands. One native stage. Zero internal pipes.** Ask pipec how it will run a pipeline before you give it a file.

```sh
pipec explain 'grep ERROR | cut -f2 | head -5'
```

[![Terminal showing one native stage for grep, cut and head. A typo in stage 3 is underlined with the suggestion “Did you mean head?”](docs/terminal.svg)](docs/reference.md#read-the-plan)

**Does pipec really need to sort the whole file?** Try these with a list of request times in mind. You can inspect all three plans without any data. If your locale needs a different sort order, pipec calls your installed `sort`. Use `LC_ALL=C` to try the native byte-order plans below.

```sh
pipec explain 'sort -rn'
pipec explain 'sort -rn | head -5'
pipec explain 'sort -rn | wc -l'
```

| What you ask for | What the plan reveals |
|---|---|
| Every request time, slowest first | `buffers all rows` — a full sort |
| The five slowest requests | `bounded heap` — keep only the top five candidates per worker |
| The number of requests | `count records without ordering or projection` — skip the sort entirely |

<details>
<summary><strong>Which command needs an external program?</strong></summary>

Watch what happens when you ask `awk` for a second field.

```console
$ pipec explain grep ERROR :: awk '{print $2}' :: head -5
STAGE  RUNS AS   WHAT                      NOTE
    1  native    grep -> awk field 2 -> head 5
0 internal pipe(s)

$ pipec explain grep ERROR :: awk '{print $2, $3}' :: head -5
STAGE  RUNS AS   WHAT                      NOTE
    1  native    grep
    2  external  "awk"                     unsupported arguments, runs /usr/bin/awk
    3  native    head 5
2 internal pipe(s)
```

Only the two-field `awk` needs an installed program. The plan shows why and which executable pipec found on this machine. [How to read the plan](docs/reference.md#read-the-plan)

</details>

<details>
<summary>What if the pipeline syntax is wrong?</summary>

```console
$ pipec 'grep ERROR | | wc -l'
pipec: pipeline:1:12: | must be followed by a statement
```

The first pipe at column 12 needs a command after it. Delete the extra pipe and run `pipec 'grep ERROR | wc -l'`.

</details>

## Try it

Run these in a Git repository you work on.

**Which files changed most often in the last 100 non-merge commits?**

```sh
git log -100 --no-merges --format= --name-only | pipec "grep -v '^$' | sort | uniq -c | sort -rn | head -5"
```

**Which five files take up the most space in the current commit?**

```sh
git ls-tree -rl HEAD | pipec 'sort -k4,4rn | head -5 | cut -f2'
```

**Who wrote the most commits?**

```sh
git log --format='%aN' | pipec 'sort | uniq -c | sort -rn | head'
```

**Which days had the most commits?**

```sh
git log --format=%cs | pipec 'sort | uniq -c | sort -rn | head -5'
```

## Examples

### My disk is full. Which downloads are taking up space?

```sh
du -sk ~/Downloads/* | pipec 'sort -rn | head -5'
```

The first column is the size in KiB. Each folder’s total includes its contents. Change `~/Downloads/*` to `./*` to check the current directory.

### Which URLs returned 404s most often?

For an Apache or Nginx combined access log, the request path is field 7 and the status is field 9.

```text
192.0.2.7 - - [10/Oct/2026:13:55:36 +0000] "GET /old-docs HTTP/1.1" 404 162 "-" "curl/8.0"
```

```sh
pipec awk '$9 == 404 {print $7}' :: sort :: uniq -c :: sort -rn :: head -5 < access.log
```

Here the installed `awk` selects the broken links. pipec counts and ranks them. Add `--gzip` after `pipec` to run the same query on `access.log.gz`.

### Which customers had a failed payment?

If your webhook log contains one JSON event per line, a customer may appear more than once.

```jsonl
{"event":"payment_failed","user":"amy"}
{"event":"payment_ok","user":"sam"}
{"event":"payment_failed","user":"amy"}
```

```sh
pipec jq -r 'select(.event == "payment_failed") | .user' :: sort -u < payments.jsonl
```

The result is `amy` once. To reuse the report every morning, save the same pipeline as an executable.

```sh
pipec build -o failed-payments jq -r 'select(.event == "payment_failed") | .user' :: sort -u
./failed-payments < payments.jsonl
```

[More examples](docs/guide.md#examples) · [Query a file repeatedly](docs/reference.md#prepared-input-and-sessions)

## Check your pipeline

Compare a read-only pipeline with the tools on your machine before changing a script. Try this in a Git repository.

```sh
git ls-files | pipec verify 'sort -u'
```

```text
Results match on 84 sampled lines (status 0)
```

Your file count will vary. If the results differ, `verify` shows the first differing line or exit status. Use `--warn-external` to see each external launch during a normal run, or `--native-only` to reject external stages.

[Supported commands and flags](docs/reference.md#native-commands) · [Compatibility with GNU tools and jq](docs/guide.md#compatibility)

## Benchmarks

**One million synthetic rows per task.** Median milliseconds over five runs on Linux ARM64 with six CPUs, including startup and output capture. Lower is better.

| Task | pipec | DuckDB | jaq | Miller | GNU |
|:---|---:|---:|---:|---:|---:|
| Top 10 users by numeric ID | **16.9** | 96.2 | — | 789.9 | 321.2 |
| Top 10 users by name | **37.0** | 92.3 | — | 644.8 | 387.0 |
| Extract a log field | **35.6** | 116.1 | — | 736.2 | 122.9 |
| Extract a JSON field | **45.9** | 123.8 | 1,951.0 | 3,325.8 | — |
| Users on error rows | **32.1** | 93.7 | 2,199.1 | 3,167.4 | — |
| Two JSON fields with escapes | **92.3** | 217.0 | 3,050.5 | — | — |

The [username test](docs/benchmarks.md#usernames-and-field-sorts) uses names like `maya.nguyen-shah` with uneven traffic. A dash means no equivalent command was timed. DuckDB shows the faster median from inferred and explicit schemas.

pipec recorded a lower median in [all 42 DuckDB CLI comparisons](bench/duckdb-results.md). Small inputs can favor the shell. In the [GNU suite](bench/matrix.md), Bash won the 100-line filter by 0.15 ms.

[Results and limitations](docs/benchmarks.md) · [Reproduce the benchmarks](bench/README.md)

---

[User guide](docs/guide.md) · [Command reference](docs/reference.md) · [Development](docs/development.md) · [MIT license](LICENSE)
