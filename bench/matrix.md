# End-to-end pipeline benchmark

41 workloads, 7 execution rounds per workload. Each pipec configuration matched Bash output length and SHA-256 before timing.

The benchmark ran on `Linux-7.2.9-orbstack-00391-g2b298d05fbd4-aarch64-with-glibc2.36` with `go version go1.26.10 linux/arm64`, `GOMAXPROCS=6` and `LC_ALL=C`.

Times are medians in milliseconds, including startup. Speedup divides Bash time by pipec time. Ratios above 1× favor pipec. Direct runs the CLI. Serial runs the CLI with GOMAXPROCS=1. Binary runs the saved program. Build measures compilation separately.

Median direct speedup across workloads was **3.39×**. The range was 0.85× (`scale-100`) to 10.38× (`scale-3000000`).

- Direct CLI was faster than Bash on 40 of 41 cases.
- Prebuilt executable was faster than Bash on 41 of 41 cases.
- Single-core CLI was faster than Bash on 35 of 41 cases.

These counts describe this test matrix. They do not predict the mix of jobs on another system. See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).

## Wall time

| Case | MiB | Unix | Direct | Direct speedup | Binary | Binary speedup | Serial | Build |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 0.007 | 1.42 | 1.66 | 0.85× | 1.08 | 1.31× | 1.70 | 57.12 |
| scale-10000 | 0.701 | 3.57 | 2.52 | 1.42× | 1.99 | 1.79× | 2.57 | 60.83 |
| scale-100000 | 7.013 | 22.79 | 11.29 | 2.02× | 10.17 | 2.24× | 10.82 | 63.43 |
| scale-1000000 | 70.127 | 141.56 | 23.74 | 5.96× | 20.65 | 6.85× | 87.42 | 50.77 |
| scale-3000000 | 210.380 | 533.02 | 51.34 | 10.38× | 57.09 | 9.34× | 255.27 | 57.16 |
| wc | 70.127 | 19.85 | 6.93 | 2.87× | 6.71 | 2.96× | 12.71 | 67.62 |
| grep | 70.127 | 44.24 | 16.45 | 2.69× | 15.00 | 2.95× | 50.47 | 63.51 |
| filters | 70.127 | 151.60 | 20.65 | 7.34× | 20.88 | 7.26× | 85.18 | 58.01 |
| project | 70.127 | 113.48 | 61.46 | 1.85× | 58.95 | 1.92× | 60.02 | 56.60 |
| frequency | 70.127 | 310.18 | 52.81 | 5.87× | 39.38 | 7.88× | 101.45 | 83.35 |
| top10 | 70.127 | 306.71 | 47.03 | 6.52× | 37.38 | 8.21× | 102.15 | 64.64 |
| regex | 70.127 | 68.15 | 27.29 | 2.50× | 24.86 | 2.74× | 110.55 | 53.61 |
| external-first | 70.127 | 55.05 | 13.97 | 3.94× | 14.58 | 3.78× | 50.84 | 52.76 |
| external-middle | 70.127 | 62.18 | 17.27 | 3.60× | 16.61 | 3.74× | 63.62 | 64.96 |
| external-last | 70.127 | 65.06 | 23.37 | 2.78× | 21.62 | 3.01× | 59.55 | 63.26 |
| external-only | 70.127 | 62.70 | 44.38 | 1.41× | 43.13 | 1.45× | 44.14 | 59.16 |
| alternation | 70.127 | 72.35 | 19.37 | 3.74× | 15.90 | 4.55× | 56.16 | 67.05 |
| repeat | 70.127 | 128.88 | 40.55 | 3.18× | 37.89 | 3.40× | 177.03 | 64.63 |
| unique-shuffled | 14.199 | 254.27 | 96.92 | 2.62× | 98.78 | 2.57× | 92.50 | 52.28 |
| freq-shuffled | 14.199 | 376.71 | 120.45 | 3.13× | 121.56 | 3.10× | 114.64 | 64.60 |
| numeric | 6.570 | 159.95 | 82.52 | 1.94× | 82.77 | 1.93× | 77.29 | 69.34 |
| numeric-top | 6.570 | 95.53 | 69.29 | 1.38× | 67.17 | 1.42× | 71.92 | 59.13 |
| match-1pct | 27.180 | 29.27 | 13.95 | 2.10× | 13.98 | 2.09× | 30.50 | 64.17 |
| match-20pct | 27.180 | 41.20 | 14.37 | 2.87× | 13.32 | 3.09× | 32.00 | 54.22 |
| match-90pct | 27.180 | 64.01 | 16.34 | 3.92× | 15.70 | 4.08× | 36.09 | 55.39 |
| match-100pct | 27.180 | 58.15 | 15.52 | 3.75× | 16.14 | 3.60× | 36.33 | 61.42 |
| keys-1 | 27.180 | 115.36 | 24.11 | 4.78× | 25.29 | 4.56× | 45.28 | 58.33 |
| keys-256 | 27.180 | 132.35 | 29.76 | 4.45× | 28.11 | 4.71× | 47.19 | 51.43 |
| keys-65536 | 27.180 | 133.69 | 33.40 | 4.00× | 34.67 | 3.86× | 60.70 | 63.19 |
| keys-500000 | 27.180 | 152.99 | 40.62 | 3.77× | 41.87 | 3.65× | 71.62 | 60.48 |
| line-64B | 32.000 | 82.63 | 10.81 | 7.64× | 10.04 | 8.23× | 21.84 | 60.78 |
| line-4096B | 32.000 | 21.75 | 6.31 | 3.45× | 5.72 | 3.80× | 7.99 | 66.30 |
| line-262144B | 32.000 | 10.93 | 3.56 | 3.07× | 3.65 | 3.00× | 4.75 | 56.76 |
| line-524288B | 32.000 | 11.32 | 6.14 | 1.84× | 5.29 | 2.14× | 5.88 | 57.40 |
| json-selector | 4.830 | 214.64 | 63.30 | 3.39× | 61.06 | 3.52× | 62.81 | 56.24 |
| json-interpreter | 4.830 | 214.76 | 63.12 | 3.40× | 61.58 | 3.49× | 63.34 | 58.84 |
| json-projection | 4.830 | 185.22 | 57.59 | 3.22× | 56.78 | 3.26× | 58.05 | 60.98 |
| json-not-equal | 4.830 | 231.04 | 60.30 | 3.83× | 59.37 | 3.89× | 59.98 | 53.34 |
| json-object | 4.830 | 339.76 | 62.58 | 5.43× | 59.72 | 5.69× | 61.00 | 62.24 |
| json-array | 4.830 | 272.95 | 64.13 | 4.26× | 62.77 | 4.35× | 64.37 | 52.81 |
| json-two-jq | 4.830 | 234.51 | 78.45 | 2.99× | 75.71 | 3.10× | 89.64 | 64.84 |

## Throughput, CPU and variation

Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. MAD is median absolute deviation of elapsed time in milliseconds.

| Case | Unix MiB/s | Direct MiB/s | Binary MiB/s | Unix CPU | Direct CPU | Binary CPU | Unix MAD | Direct MAD | Binary MAD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 4.87 | 4.16 | 6.39 | 2.68 | 1.79 | 1.13 | 0.13 | 0.20 | 0.07 |
| scale-10000 | 196.41 | 278.46 | 351.82 | 5.17 | 2.67 | 2.00 | 0.40 | 0.07 | 0.06 |
| scale-100000 | 307.74 | 620.97 | 689.40 | 27.59 | 11.24 | 10.20 | 1.01 | 0.38 | 0.08 |
| scale-1000000 | 495.39 | 2953.83 | 3395.31 | 283.67 | 99.07 | 90.89 | 2.53 | 2.57 | 1.43 |
| scale-3000000 | 394.70 | 4098.19 | 3685.39 | 789.56 | 262.10 | 278.85 | 108.95 | 2.48 | 1.98 |
| wc | 3533.55 | 10123.68 | 10452.64 | 19.63 | 16.13 | 13.78 | 0.27 | 0.47 | 0.78 |
| grep | 1585.29 | 4263.03 | 4674.18 | 44.66 | 54.45 | 53.30 | 0.38 | 0.50 | 0.29 |
| filters | 462.58 | 3396.30 | 3359.37 | 211.46 | 90.52 | 87.71 | 2.98 | 0.51 | 2.46 |
| project | 617.97 | 1141.09 | 1189.50 | 113.28 | 61.80 | 59.24 | 0.55 | 1.66 | 0.22 |
| frequency | 226.09 | 1327.98 | 1780.95 | 319.52 | 136.28 | 129.95 | 1.38 | 14.44 | 1.98 |
| top10 | 228.64 | 1491.14 | 1876.05 | 316.20 | 124.10 | 119.21 | 0.75 | 0.93 | 2.70 |
| regex | 1028.99 | 2569.31 | 2821.32 | 67.97 | 118.18 | 114.95 | 0.18 | 1.77 | 1.39 |
| external-first | 1273.94 | 5019.09 | 4811.11 | 57.71 | 54.12 | 53.79 | 1.40 | 1.17 | 1.94 |
| external-middle | 1127.80 | 4061.32 | 4222.72 | 88.94 | 65.74 | 62.66 | 2.21 | 0.89 | 1.19 |
| external-last | 1077.89 | 3000.72 | 3243.31 | 68.52 | 66.80 | 66.22 | 0.79 | 1.82 | 0.55 |
| external-only | 1118.38 | 1579.97 | 1626.05 | 63.21 | 44.71 | 43.34 | 0.42 | 0.41 | 0.40 |
| alternation | 969.24 | 3621.13 | 4409.38 | 72.00 | 67.94 | 59.54 | 1.92 | 1.81 | 1.26 |
| repeat | 544.15 | 1729.39 | 1850.99 | 129.29 | 199.28 | 188.26 | 0.96 | 1.31 | 3.01 |
| unique-shuffled | 55.84 | 146.51 | 143.74 | 780.43 | 102.49 | 103.33 | 24.91 | 3.73 | 2.79 |
| freq-shuffled | 37.69 | 117.88 | 116.81 | 892.01 | 127.59 | 125.59 | 4.45 | 1.94 | 1.74 |
| numeric | 41.07 | 79.61 | 79.38 | 587.84 | 85.34 | 83.51 | 5.18 | 0.41 | 1.61 |
| numeric-top | 68.77 | 94.81 | 97.80 | 486.19 | 71.64 | 68.80 | 0.86 | 0.34 | 0.69 |
| match-1pct | 928.55 | 1947.95 | 1944.05 | 30.24 | 30.82 | 29.77 | 0.05 | 0.36 | 0.16 |
| match-20pct | 659.70 | 1891.82 | 2039.91 | 43.47 | 32.33 | 30.86 | 0.22 | 0.51 | 1.32 |
| match-90pct | 424.64 | 1663.28 | 1731.63 | 90.48 | 36.77 | 35.20 | 1.64 | 0.68 | 0.39 |
| match-100pct | 467.37 | 1751.16 | 1684.10 | 96.48 | 36.59 | 35.98 | 0.95 | 0.42 | 0.59 |
| keys-1 | 235.62 | 1127.23 | 1074.89 | 118.84 | 51.65 | 50.67 | 0.61 | 2.97 | 1.52 |
| keys-256 | 205.36 | 913.36 | 966.97 | 134.67 | 59.63 | 54.45 | 0.20 | 3.71 | 0.82 |
| keys-65536 | 203.31 | 813.67 | 783.86 | 137.61 | 73.29 | 72.61 | 1.54 | 2.56 | 2.89 |
| keys-500000 | 177.66 | 669.14 | 649.13 | 155.00 | 78.54 | 70.17 | 0.73 | 2.45 | 1.65 |
| line-64B | 387.25 | 2959.40 | 3188.52 | 83.04 | 23.02 | 21.50 | 0.11 | 0.57 | 0.39 |
| line-4096B | 1471.20 | 5071.32 | 5590.50 | 22.15 | 8.86 | 8.23 | 0.17 | 0.28 | 0.34 |
| line-262144B | 2929.06 | 8986.24 | 8779.15 | 11.10 | 5.33 | 4.38 | 0.22 | 0.50 | 0.20 |
| line-524288B | 2827.35 | 5210.03 | 6053.73 | 11.54 | 7.66 | 6.82 | 0.17 | 0.43 | 1.62 |
| json-selector | 22.50 | 76.29 | 79.10 | 215.48 | 64.71 | 61.32 | 0.89 | 0.30 | 0.61 |
| json-interpreter | 22.49 | 76.51 | 78.43 | 215.92 | 64.68 | 61.86 | 0.64 | 0.65 | 0.20 |
| json-projection | 26.08 | 83.87 | 85.06 | 185.33 | 57.93 | 56.91 | 0.95 | 0.14 | 0.35 |
| json-not-equal | 20.90 | 80.09 | 81.35 | 231.30 | 60.46 | 59.43 | 2.87 | 0.30 | 0.28 |
| json-object | 14.21 | 77.18 | 80.87 | 340.14 | 63.16 | 59.88 | 2.13 | 0.88 | 0.26 |
| json-array | 17.69 | 75.31 | 76.94 | 273.22 | 64.54 | 63.05 | 0.88 | 0.23 | 0.17 |
| json-two-jq | 20.59 | 61.56 | 63.79 | 297.37 | 85.92 | 82.84 | 0.86 | 1.41 | 0.63 |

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
