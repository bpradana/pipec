# pipec

Run a quoted Unix pipeline in one command. pipec compiles the pipeline on first use, caches the executable, and runs it immediately. Later runs reuse the executable with fresh input.

```sh
pipec 'grep -F ERROR | grep -vF debug | wc -l' < access.log
```

Use pipec for repeated batch jobs over text logs and JSON streams. The compiler targets Linux and a documented subset of Unix behavior. Check output against your existing pipeline before deploying a new job.

## Install

Install with Go 1.25.5 or later.

```sh
go install github.com/bpradana/pipec@latest
bin=$(go env GOBIN)
export PATH="${bin:-$(go env GOPATH)/bin}:$PATH"
pipec version
```

If your Go proxy still serves a version that requires the `run` subcommand, install the tested revision with `go install github.com/bpradana/pipec@5c5f17617c4f`.

Keep Go on PATH for compilation and cached runs. The first build may download dependencies. Compiled executables run without Go. External stages require their programs on the target machine.

## Try it

```sh
printf 'INFO alice\nERROR bob\nERROR bob\n' |
  pipec "grep -F ERROR | cut -d ' ' -f 2 | sort | uniq -c"
#       2 bob
```

Quote the whole pipeline as one argument. Put input and output redirection in the calling shell. Inside the pipeline, single-quote delimiters, jq expressions, and URLs with special characters.

### Stream JSON

```sh
printf '%s\n' '{"level":"ERROR","user":"alice"}' |
  pipec "jq -r 'select(.level == \"ERROR\") | .user' | sort | uniq -c"
#       1 alice
```

A simple equality test and string projection can use a specialized selector. Other supported expressions use [gojq](https://github.com/itchyny/gojq). A JSON stage starts a new group, so it can follow a text filter or another JSON stage.

### Keep curl or wget

```sh
pipeline="curl -fsS --max-time 30 https://api.github.com/repos/golang/go | jq -r '.full_name' | wc -l"
pipec explain --external "$pipeline"
pipec --external "$pipeline"
```

```text
 1  external  "curl"
 2  native    jq (gojq) -> count lines
1 internal pipe(s)
```

```sh
pipec --external "wget -qO- https://api.github.com/repos/golang/go | jq -r '.full_name'"
```

The default mode rejects stages it cannot compile. With `--external`, unsupported executable names and option combinations can run as literal argument vectors. Check the plan first. External programs inherit the environment, working directory and stderr. They run only when the generated executable runs.

## Commands

| Command | Behavior |
| --- | --- |
| `pipec PIPELINE` | Compile if needed and run with inherited standard streams |
| `pipec run PIPELINE` | Explicit alias for the default behavior |
| `pipec build -o FILE PIPELINE` | Write a reusable executable to FILE |
| `pipec explain PIPELINE` | Print execution groups and pipe count without running the pipeline |
| `pipec emit PIPELINE` | Print formatted Go source for inspection |
| `pipec version` | Print build and Go versions |

Put `--external` before the quoted pipeline, after any explicit subcommand. Use `pipec help` for examples.

To save an executable for deployment, use the explicit build command.

```sh
pipec build -o users "jq -r '.user' | sort | uniq -c"
./users < events.jsonl
```

## Compatibility

| Native syntax | Behavior |
| --- | --- |
| `grep -F TEXT`, `grep -vF TEXT` | Match or exclude one literal pattern |
| `cut -d DELIMITER -f N` | Select one positive field index using a single-byte delimiter |
| `wc -l` | Count line endings |
| `sort \| uniq -c` | Count in a hash map, then sort distinct keys by byte value |
| `jq -r 'QUERY'`, `jq -c 'QUERY'` | Stream JSON values and produce raw strings or compact JSON |

- Use LF-delimited text without NULs and compare with GNU tools under `LC_ALL=C`. Native grep treats zero matches as a successful empty stream. Set the locale yourself for external tools.
- Use UTF-8 JSON with unique object keys. Object ordering, numbers, built-ins and error behavior can differ from system jq. Raw mode prints non-string values as compact JSON. Use an explicit executable path such as `/usr/bin/jq` with `--external` when exact system behavior matters.
- The parser accepts up to 256 literal commands joined by pipes. Shell expansions, redirects, assignments, control flow, functions and job control are unsupported. Use an installed executable for a shell builtin. Invalid native field numbers and malformed recognized jq queries are errors.
- A single native group runs directly. Mixed plans use one supervisor and one process per group. Kernel pipes carry data between groups. The supervisor returns the rightmost failing status, including upstream broken pipes. Program lookup failures return 127 and startup failures return 126. Output may be partial on failure.

## Operating a job

- **Trust boundary.** Only compile trusted pipelines. An external stage can run arbitrary programs with your permissions. Use a trusted PATH and pin dependencies in your deployment environment. Pipeline literals appear in generated source, binaries and caches. Keep tokens and passwords out of them.
- **Memory.** Long records and individual JSON values must fit in memory. Frequency counting retains distinct keys without disk spill. Set `PIPEC_MAX_KEYS=100000 ./users < events.jsonl` to fail when a new key would exceed that limit. The default is unlimited. Use process memory and time limits for large jobs.
- **Cache.** On Linux, `run` stores executables under `$XDG_CACHE_HOME/pipec` or `~/.cache/pipec`. The directory must be private to its owner. Builds publish by atomic rename. Remove unused entries when idle. There is no automatic eviction. For deployment, prefer a prebuilt binary and check its exit status before publishing results.
- **Performance.** [31-case benchmark](bench/matrix.md) and [methodology](bench/README.md) include both wins and regressions. Compilation can dominate short jobs. Generic gojq can cost more than system jq.

## Develop

Install [mise](https://mise.jdx.dev/), Bash, GNU coreutils, GNU grep, jq, curl, wget and Python 3.11 or later. Race tests also need a C compiler. Review mise.toml before trusting the checkout.

```sh
git clone https://github.com/bpradana/pipec.git
cd pipec
mise trust
mise install
mise run check
mise run race
mise run bench
mise run bench-full
```

Run `mise run fmt` to apply gofmt, goimports, and lint fixes including `wsl_v5`. The CLI builds to `bin/pipec`. Tests compare stdout with real utilities and exercise HTTP downloads through a loopback server. The benchmark writes `bin/results.json`. For a quick check, use `ROWS=20000 RUNS=1 mise run bench`.
