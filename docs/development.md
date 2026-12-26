# Development

Install mise, Bash, GNU coreutils, GNU grep, jq, curl, wget and Python 3.11 or later. Race tests need a C compiler. Review mise.toml before trusting the checkout.

```sh
git clone https://github.com/bpradana/pipec.git
cd pipec
mise trust
mise install
mise run check
mise run race
mise run fuzz
mise run bench-full
```

`mise run fmt` applies gofmt, goimports and lint fixes including wsl_v5. The fuzz target compares stdout and exit status against real tools using fixed command fragments and generated inputs. See [results](../bench/matrix.md), [methodology](../bench/README.md) and [raw samples](../bench/matrix.json).
