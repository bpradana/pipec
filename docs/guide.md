# Using pipec

[Install](#install) · [Examples](#examples) · [Compatibility](#compatibility) · [Command reference](reference.md)

## Install

```sh
go install github.com/bpradana/pipec@latest
```

Use Go 1.26 or later on Linux or macOS. Add your Go bin directory to `PATH`. Once installed, pipec needs Go only for `pipec build`.

You can also [download a release](https://github.com/bpradana/pipec/releases) or use the [Homebrew formula](../Formula/pipec.rb). See [package verification](releases.md#verify-and-install).

### First pipeline

```sh
printf 'alice\nbob\nalice\ncarol\n' | pipec 'sort | uniq -c | sort -rn | head -n 2'
```

```text
      2 alice
      1 carol
```

## Examples

Use a quoted pipeline or separate stages with `::`. The examples below use file redirection so workers can read different parts of a large file in parallel. Piped input also works.

### Filter and group records

Count errors, extract unique pairs of TSV fields or rank failing services by frequency.

```sh
pipec 'grep -F ERROR | grep -vF debug | wc -l' < service.log
pipec 'cut -f1,3 | sort -u' < users.tsv
pipec jq -r 'select(.level == "ERROR") | .service' :: sort :: uniq -c :: sort -rn :: head < events.jsonl
```

### Read compressed files and multiple logs

```sh
pipec --gzip -i access.log.gz awk '{print $1}' :: sort :: uniq -c
pipec --stats -i 'logs/*.log' grep ERROR :: wc -l
```

### Check a pipeline

Use `explain` to see which stages need installed programs and why. Use `--warn-external` to log each launch or `--native-only` to reject external stages. Only run trusted commands. The `verify` command runs both implementations, so use it with read-only pipelines.

```sh
pipec explain "cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10"
pipec --warn-external awk '{print $1, $3}' :: sort :: uniq -c < access.log
pipec verify --lines 10000 'sort -u' < sample.txt
```

### Repeat a job

Use a [file session or indexed snapshot](reference.md#prepared-input-and-sessions) to query the same data repeatedly. To reuse a pipeline on different files, build a standalone executable.

```sh
pipec build -o count-errors 'grep -F ERROR | wc -l'
./count-errors < service.log
```

## Compatibility

The reference target is GNU tools under `LC_ALL=C` and upstream jq. External stages use installed programs, so BSD tools on macOS can give different results.

| Area | Behavior |
|---|---|
| grep | Go regex matching is Unicode-aware. GNU ERE intervals such as `{,}` and `{,1}`, stacked quantifiers and escaped EREs go to installed grep. |
| sort and cut | Byte positions for cut. Sort uses installed tools outside C, POSIX and C.UTF-8. Unsupported key modifiers and delimiter forms use installed tools. |
| wc | A single explicit operand includes its name. Stdin and `-i` print counts alone. Multiple operands use installed wc. |
| jq | Native selectors and lookups retain object order. Projections follow query order. Merges use installed jq. Numeric expressions can turn `1.0` into `1`. |
| Text and exit status | Use LF-delimited text without NULs. The rightmost failing group determines status. A final grep with no matches returns 1. |

[Compatibility CI](https://github.com/bpradana/pipec/actions/workflows/compatibility.yml) reports native passes, fallback passes and exclusions separately. The local full selection passed 148 GNU grep, 11 GNU sort and 12 jq cases, including 24 grep and 8 jq fallbacks. Those cases cover a subset of upstream fixtures. [Pilot feedback guide](pilot.md).

### Limits

See the [native command table](reference.md#native-commands) for supported flags. Keep shell expansions and redirections in the calling shell. For exact system behavior, use an explicit executable path to bypass native dispatch.

Frequency tables and numeric sorts use memory. Set `PIPEC_MAX_KEYS` to cap distinct keys. Malformed JSON records can produce partial output and a failing exit code. See [error handling](reference.md#errors-and-json-recovery) and [memory use](reference.md#parallelism-and-memory).
