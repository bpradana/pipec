# End-to-end pipeline benchmark

All times are medians in milliseconds. Ratios above 1× favor pipec. Direct measures the default CLI. Serial sets GOMAXPROCS=1. The binary column runs the saved executable directly.

- Direct CLI was faster than Bash on 33 of 33 cases.
- Prebuilt executable was faster than Bash on 33 of 33 cases.
- Single-core CLI was faster than Bash on 31 of 33 cases.

These counts describe this test matrix. They do not predict the mix of jobs on another system. See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).

## Wall time

| Case | MiB | Unix | Direct | Direct speedup | Binary | Binary speedup | Serial | Build |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 0.007 | 8.29 | 5.46 | 1.52× | 4.37 | 1.90× | 2.56 | 127.44 |
| scale-10000 | 0.701 | 13.50 | 8.21 | 1.64× | 6.24 | 2.16× | 6.40 | 80.57 |
| scale-100000 | 7.013 | 52.72 | 20.74 | 2.54× | 21.11 | 2.50× | 20.82 | 123.31 |
| scale-1000000 | 70.127 | 250.96 | 34.06 | 7.37× | 27.61 | 9.09× | 97.79 | 90.79 |
| scale-3000000 | 210.380 | 856.66 | 72.28 | 11.85× | 76.99 | 11.13× | 251.62 | 81.63 |
| wc | 70.127 | 20.03 | 7.36 | 2.72× | 7.15 | 2.80× | 19.22 | 49.66 |
| grep | 70.127 | 68.40 | 16.38 | 4.18× | 16.93 | 4.04× | 54.55 | 44.06 |
| filters | 70.127 | 151.79 | 26.58 | 5.71× | 24.48 | 6.20× | 91.72 | 44.01 |
| project | 70.127 | 133.29 | 63.03 | 2.11× | 63.81 | 2.09× | 62.37 | 49.04 |
| frequency | 70.127 | 389.42 | 59.62 | 6.53× | 53.57 | 7.27× | 150.65 | 60.96 |
| top10 | 70.127 | 399.52 | 52.39 | 7.63× | 50.71 | 7.88× | 122.18 | 72.19 |
| regex | 70.127 | 83.70 | 36.67 | 2.28× | 33.80 | 2.48× | 126.81 | 68.36 |
| external-first | 70.127 | 75.36 | 21.35 | 3.53× | 17.39 | 4.33× | 66.07 | 64.32 |
| external-middle | 70.127 | 77.42 | 22.18 | 3.49× | 25.82 | 3.00× | 65.21 | 57.85 |
| external-last | 70.127 | 63.17 | 31.91 | 1.98× | 35.94 | 1.76× | 77.67 | 59.12 |
| external-only | 70.127 | 130.66 | 54.74 | 2.39× | 60.87 | 2.15× | 56.37 | 59.59 |
| match-1pct | 27.180 | 42.97 | 17.26 | 2.49× | 25.18 | 1.71× | 36.73 | 84.54 |
| match-20pct | 27.180 | 40.57 | 16.28 | 2.49× | 17.73 | 2.29× | 39.36 | 61.88 |
| match-90pct | 27.180 | 94.81 | 18.03 | 5.26× | 18.24 | 5.20× | 41.92 | 66.36 |
| match-100pct | 27.180 | 116.45 | 18.71 | 6.22× | 18.51 | 6.29× | 40.20 | 51.72 |
| keys-1 | 27.180 | 124.22 | 24.51 | 5.07× | 27.78 | 4.47× | 48.82 | 50.87 |
| keys-256 | 27.180 | 181.44 | 35.95 | 5.05× | 38.35 | 4.73× | 59.77 | 79.34 |
| keys-65536 | 27.180 | 136.17 | 55.07 | 2.47× | 51.30 | 2.65× | 84.27 | 57.51 |
| keys-500000 | 27.180 | 173.31 | 53.09 | 3.26× | 63.99 | 2.71× | 93.59 | 64.49 |
| line-64B | 32.000 | 119.32 | 12.43 | 9.60× | 14.47 | 8.25× | 32.26 | 65.30 |
| line-4096B | 32.000 | 45.17 | 10.13 | 4.46× | 7.16 | 6.31× | 15.03 | 67.26 |
| line-262144B | 32.000 | 54.21 | 5.82 | 9.31× | 6.48 | 8.36× | 12.05 | 65.48 |
| line-524288B | 32.000 | 60.41 | 10.39 | 5.82× | 12.46 | 4.85× | 12.23 | 60.69 |
| json-selector | 4.830 | 137.13 | 69.99 | 1.96× | 65.94 | 2.08× | 63.04 | 56.38 |
| json-interpreter | 4.830 | 164.76 | 71.47 | 2.31× | 70.08 | 2.35× | 70.25 | 56.82 |
| json-projection | 4.830 | 116.63 | 69.69 | 1.67× | 65.20 | 1.79× | 58.50 | 55.55 |
| json-array | 4.830 | 186.23 | 63.46 | 2.93× | 66.40 | 2.80× | 66.35 | 50.00 |
| json-two-jq | 4.830 | 144.26 | 79.97 | 1.80× | 88.41 | 1.63× | 82.68 | 65.18 |

## Throughput, CPU and variation

Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. MAD is median absolute deviation of elapsed time in milliseconds.

| Case | Unix MiB/s | Direct MiB/s | Binary MiB/s | Unix CPU | Direct CPU | Binary CPU | Unix MAD | Direct MAD | Binary MAD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 0.83 | 1.26 | 1.58 | 14.96 | 4.14 | 3.32 | 1.86 | 1.43 | 1.27 |
| scale-10000 | 51.94 | 85.35 | 112.33 | 24.15 | 9.32 | 6.45 | 5.63 | 2.45 | 1.41 |
| scale-100000 | 133.01 | 338.10 | 332.26 | 80.57 | 18.80 | 21.39 | 17.12 | 4.00 | 2.06 |
| scale-1000000 | 279.43 | 2058.92 | 2539.90 | 434.46 | 140.49 | 127.33 | 48.65 | 7.93 | 3.78 |
| scale-3000000 | 245.58 | 2910.51 | 2732.60 | 1329.40 | 386.98 | 411.38 | 51.19 | 10.94 | 12.16 |
| wc | 3501.61 | 9522.92 | 9807.94 | 19.24 | 25.05 | 25.22 | 1.21 | 0.55 | 0.57 |
| grep | 1025.23 | 4280.98 | 4141.92 | 75.28 | 69.81 | 75.87 | 3.19 | 1.38 | 1.57 |
| filters | 461.99 | 2638.23 | 2864.54 | 309.94 | 122.70 | 122.16 | 5.53 | 3.00 | 1.83 |
| project | 526.14 | 1112.54 | 1098.98 | 131.56 | 64.93 | 65.09 | 9.08 | 7.45 | 6.34 |
| frequency | 180.08 | 1176.19 | 1309.17 | 443.59 | 229.15 | 218.47 | 49.18 | 23.20 | 14.11 |
| top10 | 175.53 | 1338.65 | 1383.01 | 462.32 | 226.05 | 211.37 | 30.06 | 10.68 | 6.69 |
| regex | 837.83 | 1912.22 | 2074.82 | 83.35 | 177.88 | 172.62 | 4.73 | 6.25 | 2.38 |
| external-first | 930.53 | 3284.16 | 4032.36 | 111.56 | 87.45 | 76.58 | 13.11 | 0.73 | 1.77 |
| external-middle | 905.85 | 3162.00 | 2716.41 | 149.15 | 97.83 | 108.01 | 12.00 | 3.26 | 5.73 |
| external-last | 1110.15 | 2197.71 | 1951.00 | 108.67 | 110.99 | 115.22 | 5.26 | 3.72 | 1.49 |
| external-only | 536.70 | 1280.99 | 1152.09 | 151.24 | 55.47 | 62.45 | 13.85 | 3.76 | 5.38 |
| match-1pct | 632.51 | 1575.00 | 1079.59 | 47.64 | 39.97 | 55.77 | 6.57 | 1.36 | 2.57 |
| match-20pct | 669.91 | 1669.11 | 1532.72 | 57.78 | 36.15 | 38.31 | 1.72 | 2.79 | 0.62 |
| match-90pct | 286.67 | 1507.39 | 1489.79 | 141.05 | 44.64 | 41.44 | 14.10 | 0.90 | 1.35 |
| match-100pct | 233.40 | 1452.84 | 1468.38 | 172.22 | 48.85 | 44.34 | 5.65 | 0.89 | 1.93 |
| keys-1 | 218.81 | 1108.92 | 978.32 | 149.01 | 68.08 | 73.19 | 8.09 | 0.76 | 3.33 |
| keys-256 | 149.80 | 756.08 | 708.73 | 214.16 | 85.44 | 92.97 | 10.34 | 2.55 | 5.82 |
| keys-65536 | 199.60 | 493.55 | 529.86 | 162.12 | 139.69 | 136.16 | 7.50 | 2.38 | 7.39 |
| keys-500000 | 156.82 | 511.96 | 424.76 | 204.89 | 126.44 | 156.24 | 15.13 | 5.56 | 8.99 |
| line-64B | 268.18 | 2574.00 | 2211.62 | 130.76 | 39.12 | 36.34 | 2.81 | 0.99 | 2.83 |
| line-4096B | 708.36 | 3157.38 | 4472.40 | 60.68 | 19.32 | 16.70 | 8.38 | 2.92 | 0.75 |
| line-262144B | 590.33 | 5495.45 | 4937.51 | 60.60 | 12.75 | 12.66 | 24.78 | 0.30 | 0.61 |
| line-524288B | 529.74 | 3080.77 | 2568.84 | 62.87 | 23.46 | 24.43 | 11.60 | 0.58 | 1.61 |
| json-selector | 35.22 | 69.00 | 73.25 | 140.74 | 69.47 | 64.22 | 3.89 | 5.49 | 4.07 |
| json-interpreter | 29.31 | 67.58 | 68.92 | 168.87 | 71.40 | 72.63 | 11.21 | 2.29 | 7.12 |
| json-projection | 41.41 | 69.30 | 74.07 | 118.09 | 67.43 | 65.95 | 2.72 | 11.35 | 6.65 |
| json-array | 25.93 | 76.10 | 72.74 | 189.36 | 65.27 | 65.84 | 2.38 | 4.30 | 3.55 |
| json-two-jq | 33.48 | 60.39 | 54.63 | 204.91 | 85.17 | 95.69 | 6.30 | 3.10 | 3.41 |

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
