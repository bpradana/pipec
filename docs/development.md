# Development

Install mise, Bash, GNU coreutils, GNU grep, jq, curl, wget and Python 3.11 or later. The differential tests need a jq build that preserves decimal literals. Check that `echo 1.0 | jq -c .` prints `1.0`. Race tests need a C compiler. Review mise.toml before trusting the checkout.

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

## Release builds

The release workflow tests once and builds a Linux/macOS by amd64/arm64 matrix. Each job uploads a ZIP artifact with the binary, installer, license and README. Run it manually or push a version tag. Publishing the artifacts is separate. Check for an existing `pc` command before installing a shortcut.
