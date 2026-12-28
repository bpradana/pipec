#!/bin/sh
# Download pinned Linux ARM64 binaries. Mount only the benchmark tools.
set -eu
if [ "$#" -eq 0 ]; then
  exec python3 -c '
import subprocess, sys, tempfile
with tempfile.TemporaryDirectory() as tmp:
    sys.exit(subprocess.call(["sh", sys.argv[1], tmp]))
' "$0"
fi
mkdir -p bin
report=$(mktemp "$PWD/bin/duckdb.XXXXXX")
tmp=$1
echo "Writing the benchmark to $report"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o "$tmp/pipec" .
cp bench/duckdb.py bench/run.py "$tmp/"
cd "$tmp"
download() {
  curl -fLsS --retry 2 "$1" -o "$2"
  printf '%s  %s\n' "$3" "$2" | shasum -a 256 -c -
}
download https://github.com/duckdb/duckdb/releases/download/v2.0.1/duckdb-cli-linux-arm64.tar.gz d.tgz 84e37891fcc45c887e30220f51a4914995cd8174139e87f8efd311ac83c956a7
download https://github.com/johnkerl/miller/releases/download/v6.25.0/miller-6.25.0-linux-arm64.tar.gz m.tgz 6ef30f543fca1d7fa8b243b7117b8dcf38d8d5c412181287eddef4e967420cb9
download https://github.com/01mf02/jaq/releases/download/v3.2.0/jaq-aarch64-unknown-linux-gnu jaq 9c2d8d8958413f4c8a6e13bcecf9ed70c719f6ba22deb36f1960ed5b8b999e60
tar xf d.tgz duckdb
tar xOf m.tgz miller-6.25.0-linux-arm64/mlr > mlr
chmod +x mlr jaq duckdb
bench() {
  docker run --rm --platform linux/arm64 -e RUNS="${RUNS:-7}" -e SEED="${SEED:-73}" -e RIVALS="${RIVALS:-}" -e ONLY="${ONLY:-}" --network none --cpuset-cpus=0-5 -v "$PWD:/bench:ro" -w /tmp -e GOMAXPROCS=6 -e LC_ALL=C python:3.13-slim-trixie@sha256:8ecf205d1da0963036b80808e1d91b2a92c6eb305ecf9e663b5b4934e33d0f1f python -B "$@"
}
if [ -n "${ROWS:-}" ]; then
  bench /bench/duckdb.py "$ROWS" > "$report"
else
  bench /bench/duckdb.py 10000 100000 1000000 > "$report"
fi
python3 -B "$OLDPWD/bench/duckdb_report.py" "$report"
