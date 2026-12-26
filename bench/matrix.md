# End-to-end pipeline benchmark

All times are medians in milliseconds. Ratios above 1× favor pipec. Direct measures the default CLI. Serial sets GOMAXPROCS=1. The binary column runs the saved executable directly.

- Direct CLI was faster than Bash on 26 of 33 cases.
- Prebuilt executable was faster than Bash on 26 of 33 cases.
- Single-core CLI was faster than Bash on 25 of 33 cases.

These counts describe this test matrix. They do not predict the mix of jobs on another system. See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).

## Wall time

| Case | MiB | Unix | Direct | Direct speedup | Binary | Binary speedup | Serial | Build |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 0.007 | 4.12 | 1.93 | 2.14× | 2.58 | 1.60× | 2.05 | 59.97 |
| scale-10000 | 0.701 | 6.03 | 3.51 | 1.72× | 3.75 | 1.61× | 2.96 | 51.25 |
| scale-100000 | 7.013 | 30.92 | 13.33 | 2.32× | 13.71 | 2.26× | 12.59 | 67.05 |
| scale-1000000 | 70.127 | 289.20 | 25.14 | 11.50× | 25.17 | 11.49× | 90.60 | 45.12 |
| scale-3000000 | 210.380 | 852.66 | 90.84 | 9.39× | 89.84 | 9.49× | 292.51 | 88.36 |
| wc | 70.127 | 19.84 | 13.14 | 1.51× | 14.97 | 1.32× | 37.31 | 63.25 |
| grep | 70.127 | 73.06 | 20.53 | 3.56× | 17.35 | 4.21× | 60.45 | 53.22 |
| filters | 70.127 | 132.38 | 23.82 | 5.56× | 24.70 | 5.36× | 82.45 | 45.06 |
| project | 70.127 | 131.29 | 58.34 | 2.25× | 61.98 | 2.12× | 63.26 | 46.32 |
| frequency | 70.127 | 373.12 | 37.29 | 10.01× | 44.49 | 8.39× | 108.39 | 55.89 |
| top10 | 70.127 | 347.65 | 37.60 | 9.25× | 39.35 | 8.84× | 104.12 | 53.85 |
| regex | 70.127 | 79.63 | 480.74 | 0.17× | 466.12 | 0.17× | 1908.14 | 52.32 |
| external-first | 70.127 | 76.07 | 75.66 | 1.01× | 73.64 | 1.03× | 75.65 | 47.70 |
| external-middle | 70.127 | 74.54 | 87.12 | 0.86× | 85.69 | 0.87× | 84.48 | 61.83 |
| external-last | 70.127 | 55.40 | 61.30 | 0.90× | 62.92 | 0.88× | 62.74 | 51.73 |
| external-only | 70.127 | 118.35 | 113.08 | 1.05× | 109.75 | 1.08× | 110.27 | 53.20 |
| match-1pct | 27.180 | 28.93 | 13.35 | 2.17× | 13.55 | 2.13× | 28.58 | 53.47 |
| match-20pct | 27.180 | 41.04 | 21.79 | 1.88× | 20.78 | 1.98× | 32.21 | 62.49 |
| match-90pct | 27.180 | 91.70 | 18.72 | 4.90× | 17.15 | 5.35× | 36.59 | 56.13 |
| match-100pct | 27.180 | 118.14 | 21.09 | 5.60× | 24.24 | 4.87× | 41.15 | 63.38 |
| keys-1 | 27.180 | 130.30 | 26.53 | 4.91× | 25.29 | 5.15× | 56.49 | 52.26 |
| keys-256 | 27.180 | 153.34 | 26.19 | 5.85× | 29.89 | 5.13× | 61.90 | 54.83 |
| keys-65536 | 27.180 | 145.81 | 161.85 | 0.90× | 162.89 | 0.90× | 175.46 | 72.19 |
| keys-500000 | 27.180 | 206.32 | 967.90 | 0.21× | 895.68 | 0.23× | 983.75 | 81.16 |
| line-64B | 32.000 | 119.66 | 14.19 | 8.44× | 14.79 | 8.09× | 29.77 | 56.36 |
| line-4096B | 32.000 | 37.73 | 6.34 | 5.95× | 6.58 | 5.73× | 15.90 | 61.31 |
| line-262144B | 32.000 | 39.88 | 5.98 | 6.66× | 6.36 | 6.27× | 10.76 | 52.04 |
| line-524288B | 32.000 | 58.74 | 27.80 | 2.11× | 27.26 | 2.16× | 20.81 | 54.22 |
| json-selector | 4.830 | 167.18 | 69.26 | 2.41× | 67.48 | 2.48× | 65.80 | 55.68 |
| json-interpreter | 4.830 | 156.57 | 451.04 | 0.35× | 436.65 | 0.36× | 439.81 | 90.03 |
| json-projection | 4.830 | 135.74 | 63.16 | 2.15× | 61.41 | 2.21× | 67.66 | 67.51 |
| json-array | 4.830 | 206.76 | 355.10 | 0.58× | 362.26 | 0.57× | 368.98 | 57.53 |
| json-two-jq | 4.830 | 148.38 | 81.08 | 1.83× | 78.79 | 1.88× | 84.94 | 58.07 |

## Throughput, CPU and variation

Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. MAD is median absolute deviation of elapsed time in milliseconds.

| Case | Unix MiB/s | Direct MiB/s | Binary MiB/s | Unix CPU | Direct CPU | Binary CPU | Unix MAD | Direct MAD | Binary MAD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 1.67 | 3.58 | 2.67 | 7.50 | 2.03 | 2.55 | 0.56 | 0.07 | 0.13 |
| scale-10000 | 116.30 | 199.82 | 187.03 | 11.11 | 3.93 | 3.73 | 0.33 | 0.41 | 0.27 |
| scale-100000 | 226.78 | 526.15 | 511.46 | 52.30 | 13.88 | 14.95 | 1.81 | 1.32 | 1.32 |
| scale-1000000 | 242.49 | 2789.45 | 2786.01 | 456.95 | 124.24 | 127.10 | 15.63 | 1.79 | 1.12 |
| scale-3000000 | 246.73 | 2315.99 | 2341.67 | 1358.26 | 404.85 | 403.70 | 40.47 | 10.62 | 21.06 |
| wc | 3535.33 | 5336.89 | 4683.24 | 19.39 | 50.90 | 59.31 | 1.52 | 1.87 | 1.35 |
| grep | 959.84 | 3415.49 | 4042.35 | 81.56 | 93.09 | 78.15 | 4.25 | 4.32 | 1.61 |
| filters | 529.72 | 2943.53 | 2838.57 | 285.13 | 111.81 | 115.89 | 12.35 | 1.64 | 1.46 |
| project | 534.12 | 1201.97 | 1131.46 | 130.62 | 59.74 | 62.51 | 6.32 | 1.34 | 4.09 |
| frequency | 187.95 | 1880.68 | 1576.31 | 430.82 | 169.57 | 176.43 | 14.98 | 0.72 | 3.31 |
| top10 | 201.71 | 1865.02 | 1782.26 | 399.44 | 178.85 | 180.39 | 3.30 | 3.88 | 1.61 |
| regex | 880.67 | 145.87 | 150.45 | 79.07 | 2795.49 | 2751.05 | 3.12 | 16.03 | 26.47 |
| external-first | 921.82 | 926.84 | 952.32 | 109.94 | 108.52 | 103.99 | 7.07 | 13.26 | 7.59 |
| external-middle | 940.81 | 804.94 | 818.37 | 147.65 | 114.61 | 113.17 | 6.54 | 10.00 | 6.03 |
| external-last | 1265.92 | 1144.01 | 1114.49 | 96.90 | 59.36 | 63.49 | 5.55 | 5.52 | 4.50 |
| external-only | 592.53 | 620.18 | 638.95 | 140.30 | 133.24 | 132.23 | 11.80 | 21.05 | 8.01 |
| match-1pct | 939.56 | 2035.93 | 2005.74 | 32.79 | 32.04 | 29.62 | 0.75 | 0.94 | 1.25 |
| match-20pct | 662.23 | 1247.63 | 1308.10 | 63.99 | 48.23 | 46.78 | 3.23 | 4.33 | 3.62 |
| match-90pct | 296.38 | 1451.83 | 1585.01 | 141.78 | 45.13 | 43.76 | 7.91 | 1.05 | 2.26 |
| match-100pct | 230.06 | 1288.81 | 1121.14 | 175.47 | 49.66 | 53.66 | 1.65 | 3.33 | 3.64 |
| keys-1 | 208.59 | 1024.53 | 1074.72 | 155.31 | 68.91 | 67.75 | 5.91 | 1.94 | 1.70 |
| keys-256 | 177.25 | 1037.71 | 909.39 | 176.98 | 68.15 | 73.25 | 6.07 | 1.48 | 1.11 |
| keys-65536 | 186.41 | 167.93 | 166.86 | 176.61 | 322.73 | 318.05 | 10.08 | 36.78 | 36.61 |
| keys-500000 | 131.74 | 28.08 | 30.35 | 245.29 | 1468.09 | 1344.56 | 10.90 | 101.14 | 100.95 |
| line-64B | 267.42 | 2255.75 | 2163.04 | 136.10 | 43.22 | 44.47 | 3.95 | 1.17 | 1.76 |
| line-4096B | 848.22 | 5046.52 | 4863.22 | 52.81 | 13.62 | 15.74 | 0.41 | 0.75 | 1.34 |
| line-262144B | 802.37 | 5347.59 | 5028.28 | 44.85 | 12.83 | 14.00 | 8.39 | 0.59 | 0.37 |
| line-524288B | 544.78 | 1151.20 | 1174.05 | 63.73 | 70.77 | 71.44 | 19.07 | 2.05 | 1.95 |
| json-selector | 28.89 | 69.73 | 71.57 | 172.66 | 73.35 | 68.27 | 22.05 | 9.05 | 1.52 |
| json-interpreter | 30.85 | 10.71 | 11.06 | 159.60 | 579.69 | 569.89 | 3.87 | 28.65 | 30.05 |
| json-projection | 35.58 | 76.47 | 78.64 | 138.99 | 61.30 | 62.47 | 3.25 | 1.98 | 2.87 |
| json-array | 23.36 | 13.60 | 13.33 | 210.93 | 433.64 | 441.66 | 14.00 | 5.11 | 8.30 |
| json-two-jq | 32.55 | 59.56 | 61.30 | 214.09 | 88.07 | 85.62 | 5.83 | 1.29 | 1.62 |

## Reference commands

- scale-100, scale-10000, scale-100000, scale-1000000, scale-3000000 use `grep -F api | cut -d ' ' -f 3 | grep -F user1 | wc -l`.
- wc use `wc -l`.
- grep use `grep -F ERROR | wc -l`.
- filters use `grep -F api | grep -vF debug | grep -F ERROR | wc -l`.
- project use `cut -d ' ' -f 3`.
- frequency, keys-1, keys-256, keys-65536, keys-500000 use `cut -d ' ' -f 3 | sort | uniq -c`.
- top10 use `cut -d' ' -f3 | sort | uniq -c | sort -rn | head -n 10`.
- regex use `grep -ic '^0.*error'`.
- external-first use `cat | grep -F ERROR | wc -l`.
- external-middle use `grep -F ERROR | tr a-z A-Z | grep -F API | wc -l`.
- external-last use `grep -F ERROR | cut -d ' ' -f 3 | head -n 9999999`.
- external-only use `cat | tr a-z A-Z`.
- match-1pct, match-20pct, match-90pct, match-100pct use `grep -F ERROR | cut -d ' ' -f 3 | wc -l`.
- line-64B, line-4096B, line-262144B, line-524288B use `grep -F END | wc -l`.
- json-selector use `jq -r 'select(.level == "ERROR") | .user' | sort | uniq -c`.
- json-interpreter use `jq -r '(select(.level == "ERROR") | .user)' | sort | uniq -c`.
- json-projection use `jq -r '.user' | wc -l`.
- json-array use `jq -c '[.user,.level]' | wc -l`.
- json-two-jq use `jq -c '.user' | jq -r '.' | wc -l`.
