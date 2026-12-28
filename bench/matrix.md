# End-to-end pipeline benchmark

41 workloads, 7 execution rounds per workload. Each pipec configuration matched Bash output length and SHA-256 before timing.

The benchmark ran on `Linux-7.2.9-orbstack-00391-g2b298d05fbd4-aarch64-with-glibc2.36` with `go version go1.26.10 linux/arm64`, `GOMAXPROCS=6` and `LC_ALL=C`.

Times are medians in milliseconds, including startup. Speedup divides Bash time by pipec time. Ratios above 1× favor pipec. Direct runs the CLI. Serial runs the CLI with GOMAXPROCS=1. Binary runs the saved program. Build measures compilation separately.

Median direct speedup across workloads was **3.75×**. The range was 0.91× (`scale-100`) to 52.17× (`json-object`).

- Direct CLI was faster than Bash on 40 of 41 cases.
- Prebuilt executable was faster than Bash on 41 of 41 cases.
- Single-core CLI was faster than Bash on 36 of 41 cases.

These counts describe this test matrix. They do not predict the mix of jobs on another system. See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).

## Unpipe screenshot workloads

These separate synthetic trials compare fresh pipec processes with Bash. The 41-workload statistics exclude these trials. See [inputs and session timings](README.md#unpipe-screenshot-workloads) and [raw samples](challenge-results.jsonl).

| Workload | Bash | pipec | Speedup |
| --- | ---: | ---: | ---: |
| Top five IPs | 899.90 ms | 19.99 ms | 45.02× |
| Top ten requests | 1,618.76 ms | 31.84 ms | 50.84× |
| All error paths | 1,704.77 ms | 10.77 ms | 158.34× |

## Wall time

| Case | MiB | Unix | Direct | Direct speedup | Binary | Binary speedup | Serial | Build |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 0.007 | 1.46 | 1.61 | 0.91× | 1.12 | 1.30× | 1.79 | 62.23 |
| scale-10000 | 0.701 | 4.00 | 2.80 | 1.43× | 2.19 | 1.83× | 2.77 | 66.27 |
| scale-100000 | 7.013 | 24.06 | 13.06 | 1.84× | 9.86 | 2.44× | 12.60 | 70.13 |
| scale-1000000 | 70.127 | 144.71 | 21.16 | 6.84× | 21.12 | 6.85× | 107.28 | 66.74 |
| scale-3000000 | 210.380 | 415.05 | 51.19 | 8.11× | 51.58 | 8.05× | 316.85 | 60.12 |
| wc | 70.127 | 21.44 | 9.81 | 2.19× | 7.15 | 3.00× | 11.34 | 61.91 |
| grep | 70.127 | 45.58 | 18.03 | 2.53× | 15.85 | 2.88× | 40.76 | 59.16 |
| filters | 70.127 | 150.12 | 17.85 | 8.41× | 16.44 | 9.13× | 86.30 | 61.16 |
| project | 70.127 | 114.44 | 28.51 | 4.01× | 25.73 | 4.45× | 59.32 | 62.46 |
| frequency | 70.127 | 307.60 | 33.90 | 9.07× | 28.06 | 10.96× | 74.23 | 61.43 |
| top10 | 70.127 | 308.85 | 36.19 | 8.53× | 30.78 | 10.03× | 71.97 | 57.34 |
| regex | 70.127 | 67.09 | 32.30 | 2.08× | 34.55 | 1.94× | 108.42 | 54.90 |
| external-first | 70.127 | 56.14 | 17.70 | 3.17× | 15.18 | 3.70× | 41.40 | 53.75 |
| external-middle | 70.127 | 60.98 | 18.60 | 3.28× | 15.99 | 3.81× | 86.50 | 69.68 |
| external-last | 70.127 | 66.03 | 25.43 | 2.60× | 22.27 | 2.97× | 83.34 | 65.56 |
| external-only | 70.127 | 62.27 | 29.14 | 2.14× | 28.49 | 2.19× | 29.29 | 75.72 |
| alternation | 70.127 | 68.55 | 19.34 | 3.54× | 16.96 | 4.04× | 54.45 | 68.41 |
| repeat | 70.127 | 131.87 | 42.43 | 3.11× | 45.79 | 2.88× | 177.38 | 66.39 |
| unique-shuffled | 14.199 | 242.53 | 78.31 | 3.10× | 82.02 | 2.96× | 89.97 | 62.25 |
| freq-shuffled | 14.199 | 387.12 | 109.46 | 3.54× | 103.42 | 3.74× | 117.49 | 66.84 |
| numeric | 6.570 | 156.82 | 71.65 | 2.19× | 72.35 | 2.17× | 77.90 | 53.87 |
| numeric-top | 6.570 | 92.70 | 16.04 | 5.78× | 14.21 | 6.52× | 52.56 | 59.72 |
| match-1pct | 27.180 | 29.72 | 13.71 | 2.17× | 12.53 | 2.37× | 24.84 | 65.36 |
| match-20pct | 27.180 | 42.29 | 13.16 | 3.21× | 12.14 | 3.48× | 23.95 | 64.00 |
| match-90pct | 27.180 | 74.18 | 11.14 | 6.66× | 10.89 | 6.81× | 19.02 | 60.10 |
| match-100pct | 27.180 | 61.56 | 11.29 | 5.45× | 8.88 | 6.93× | 18.14 | 65.65 |
| keys-1 | 27.180 | 116.50 | 18.93 | 6.16× | 17.51 | 6.65× | 31.85 | 62.67 |
| keys-256 | 27.180 | 134.95 | 21.02 | 6.42× | 19.67 | 6.86× | 35.49 | 62.88 |
| keys-65536 | 27.180 | 135.69 | 35.83 | 3.79× | 37.19 | 3.65× | 61.15 | 61.55 |
| keys-500000 | 27.180 | 154.55 | 41.22 | 3.75× | 41.52 | 3.72× | 70.85 | 58.27 |
| line-64B | 32.000 | 84.32 | 12.52 | 6.74× | 10.55 | 7.99× | 18.63 | 61.41 |
| line-4096B | 32.000 | 23.66 | 7.09 | 3.34× | 7.42 | 3.19× | 9.32 | 68.88 |
| line-262144B | 32.000 | 10.88 | 5.74 | 1.90× | 3.84 | 2.83× | 4.95 | 50.58 |
| line-524288B | 32.000 | 11.72 | 6.46 | 1.82× | 5.50 | 2.13× | 7.48 | 62.74 |
| json-selector | 4.830 | 215.45 | 9.47 | 22.75× | 8.31 | 25.93× | 10.85 | 50.57 |
| json-interpreter | 4.830 | 215.92 | 9.77 | 22.10× | 7.91 | 27.29× | 11.00 | 64.04 |
| json-projection | 4.830 | 186.41 | 6.58 | 28.35× | 5.62 | 33.20× | 8.82 | 60.36 |
| json-not-equal | 4.830 | 229.92 | 6.52 | 35.25× | 6.06 | 37.93× | 9.29 | 63.85 |
| json-object | 4.830 | 339.31 | 6.50 | 52.17× | 5.62 | 60.41× | 8.42 | 61.54 |
| json-array | 4.830 | 273.21 | 5.92 | 46.17× | 5.68 | 48.09× | 8.44 | 59.53 |
| json-two-jq | 4.830 | 233.37 | 6.58 | 35.48× | 5.57 | 41.90× | 8.62 | 58.89 |

## Throughput, CPU and variation

Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. MAD is median absolute deviation of elapsed time in milliseconds.

| Case | Unix MiB/s | Direct MiB/s | Binary MiB/s | Unix CPU | Direct CPU | Binary CPU | Unix MAD | Direct MAD | Binary MAD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 4.73 | 4.28 | 6.14 | 2.79 | 1.82 | 1.14 | 0.02 | 0.02 | 0.03 |
| scale-10000 | 175.47 | 250.78 | 320.90 | 5.42 | 2.93 | 2.14 | 0.09 | 0.03 | 0.16 |
| scale-100000 | 291.41 | 536.99 | 711.14 | 28.06 | 13.18 | 9.92 | 0.82 | 0.22 | 0.10 |
| scale-1000000 | 484.60 | 3314.28 | 3320.87 | 283.21 | 92.78 | 89.46 | 0.98 | 0.70 | 1.77 |
| scale-3000000 | 506.88 | 4109.71 | 4078.40 | 846.15 | 275.00 | 274.76 | 5.13 | 0.82 | 4.14 |
| wc | 3270.53 | 7146.31 | 9807.94 | 21.24 | 15.92 | 14.43 | 0.30 | 0.98 | 1.37 |
| grep | 1538.64 | 3889.66 | 4424.68 | 45.93 | 45.98 | 44.56 | 0.38 | 0.99 | 1.34 |
| filters | 467.15 | 3929.33 | 4264.84 | 213.11 | 61.58 | 62.93 | 2.13 | 1.66 | 0.99 |
| project | 612.81 | 2459.55 | 2725.91 | 114.22 | 70.98 | 68.41 | 0.46 | 2.54 | 1.39 |
| frequency | 227.98 | 2068.94 | 2499.26 | 315.59 | 104.23 | 103.45 | 1.65 | 2.92 | 0.88 |
| top10 | 227.06 | 1937.58 | 2278.10 | 316.78 | 91.39 | 89.44 | 0.58 | 1.80 | 1.43 |
| regex | 1045.19 | 2171.11 | 2029.78 | 66.83 | 128.98 | 119.52 | 0.50 | 2.33 | 2.10 |
| external-first | 1249.16 | 3961.07 | 4620.59 | 57.92 | 48.55 | 46.06 | 0.82 | 0.32 | 0.16 |
| external-middle | 1149.92 | 3769.85 | 4385.94 | 91.12 | 69.00 | 65.73 | 1.91 | 0.88 | 1.41 |
| external-last | 1061.98 | 2757.64 | 3148.79 | 69.63 | 67.99 | 65.91 | 0.23 | 1.61 | 0.72 |
| external-only | 1126.23 | 2406.13 | 2461.80 | 62.91 | 29.43 | 28.63 | 0.28 | 0.15 | 0.20 |
| alternation | 1022.97 | 3626.37 | 4135.81 | 68.34 | 60.50 | 59.18 | 0.64 | 1.42 | 2.54 |
| repeat | 531.80 | 1652.92 | 1531.39 | 132.06 | 191.54 | 201.94 | 0.25 | 1.57 | 3.00 |
| unique-shuffled | 58.55 | 181.31 | 173.11 | 774.41 | 117.43 | 123.89 | 16.55 | 2.43 | 2.05 |
| freq-shuffled | 36.68 | 129.72 | 137.30 | 943.42 | 146.05 | 143.73 | 11.98 | 3.50 | 2.64 |
| numeric | 41.89 | 91.69 | 90.81 | 568.74 | 93.89 | 95.89 | 1.30 | 0.68 | 1.19 |
| numeric-top | 70.87 | 409.69 | 462.24 | 473.79 | 55.22 | 56.67 | 4.14 | 0.46 | 2.04 |
| match-1pct | 914.59 | 1982.18 | 2169.00 | 30.75 | 27.67 | 26.31 | 0.15 | 0.65 | 0.58 |
| match-20pct | 642.70 | 2065.96 | 2238.86 | 44.66 | 26.45 | 24.72 | 0.51 | 0.70 | 1.92 |
| match-90pct | 366.38 | 2438.96 | 2496.53 | 86.49 | 21.36 | 20.33 | 5.67 | 0.50 | 0.52 |
| match-100pct | 441.48 | 2408.27 | 3060.09 | 104.49 | 20.56 | 19.05 | 1.15 | 1.29 | 1.01 |
| keys-1 | 233.30 | 1436.03 | 1551.97 | 120.42 | 40.47 | 40.10 | 1.30 | 0.99 | 0.72 |
| keys-256 | 201.40 | 1292.92 | 1381.93 | 137.71 | 45.22 | 42.45 | 0.59 | 1.23 | 0.97 |
| keys-65536 | 200.31 | 758.55 | 730.89 | 140.90 | 79.13 | 78.54 | 0.48 | 1.63 | 2.64 |
| keys-500000 | 175.87 | 659.33 | 654.59 | 156.97 | 74.44 | 76.56 | 0.90 | 1.73 | 1.18 |
| line-64B | 379.52 | 2556.11 | 3032.60 | 85.17 | 21.17 | 19.91 | 0.48 | 0.37 | 0.40 |
| line-4096B | 1352.67 | 4512.13 | 4315.58 | 24.09 | 11.44 | 10.74 | 0.35 | 0.45 | 0.71 |
| line-262144B | 2941.99 | 5575.88 | 8326.83 | 11.08 | 7.22 | 6.32 | 0.04 | 0.30 | 0.49 |
| line-524288B | 2729.91 | 4956.63 | 5820.30 | 11.94 | 7.40 | 6.11 | 0.27 | 0.69 | 0.40 |
| json-selector | 22.42 | 509.94 | 581.18 | 216.25 | 15.72 | 14.47 | 0.57 | 2.01 | 1.22 |
| json-interpreter | 22.37 | 494.28 | 610.34 | 217.21 | 16.61 | 13.77 | 0.55 | 0.92 | 0.29 |
| json-projection | 25.91 | 734.54 | 860.13 | 186.60 | 10.93 | 9.07 | 0.43 | 0.57 | 0.35 |
| json-not-equal | 21.01 | 740.40 | 796.84 | 230.16 | 11.96 | 9.53 | 0.22 | 0.14 | 0.43 |
| json-object | 14.23 | 742.56 | 859.82 | 339.54 | 10.23 | 8.54 | 1.42 | 0.36 | 0.49 |
| json-array | 17.68 | 816.23 | 850.14 | 273.18 | 10.39 | 8.78 | 0.65 | 0.96 | 0.24 |
| json-two-jq | 20.70 | 734.21 | 867.08 | 295.59 | 10.39 | 8.37 | 0.65 | 0.17 | 0.44 |

## Reference commands

- scale-100, scale-10000, scale-100000, scale-1000000, scale-3000000 use `grep -F api | cut -d ' ' -f 3 | grep -F user1 | wc -l`.
- wc uses `wc -l`.
- grep uses `grep -F ERROR | wc -l`.
- filters uses `grep -F api | grep -vF debug | grep -F ERROR | wc -l`.
- project uses `cut -d ' ' -f 3`.
- frequency, keys-1, keys-256, keys-65536, keys-500000 use `cut -d ' ' -f 3 | sort | uniq -c`.
- top10 uses `cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10`.
- regex uses `grep -ic '^0.*error'`.
- external-first uses `cat | grep -F ERROR | wc -l`.
- external-middle uses `grep -F ERROR | tr a-z A-Z | grep -F API | wc -l`.
- external-last uses `grep -F ERROR | cut -d ' ' -f 3 | head -n 9999999`.
- external-only uses `cat | tr a-z A-Z`.
- alternation uses `grep -c '\(INFO\|WARN\)'`.
- repeat uses `grep 'user[0-9]\{3\} ' | wc -l`.
- unique-shuffled uses `sort -u`.
- freq-shuffled uses `sort | uniq -c`.
- numeric uses `sort -rn`.
- numeric-top uses `sort -rn | head -n 10`.
- match-1pct, match-20pct, match-90pct, match-100pct use `grep -F ERROR | cut -d ' ' -f 3 | wc -l`.
- line-64B, line-4096B, line-262144B, line-524288B use `grep -F END | wc -l`.
- json-selector uses `jq -r 'select(.level == "ERROR") | .user' | sort | uniq -c`.
- json-interpreter uses `jq -r '(select(.level == "ERROR") | .user)' | sort | uniq -c`.
- json-projection uses `jq -r '.user' | wc -l`.
- json-not-equal uses `jq -r 'select(.level != "ERROR") | .user' | wc -l`.
- json-object uses `jq -c '{level,user}' | wc -l`.
- json-array uses `jq -c '[.user,.level]' | wc -l`.
- json-two-jq uses `jq -c '.user' | jq -r '.' | wc -l`.
