# End-to-end pipeline benchmark

All times are medians in milliseconds. Ratios above 1× favor pipec. The cached column measures the default CLI including startup and cache lookup. The binary column runs the saved executable directly.

- Cached CLI was faster than Bash on 20 of 31 cases.
- Prebuilt executable was faster than Bash on 22 of 31 cases.
- Empty pipec cache was faster than Bash on 3 of 31 cases.

These counts describe this test matrix. They do not predict the mix of jobs on another system. See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).

## Wall time

| Case | MiB | Unix | Cached | Cached speedup | Binary | Binary speedup | Miss | Build | Break-even runs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 0.007 | 4.30 | 6.76 | 0.64× | 1.69 | 2.54× | 241.17 | 52.48 | n/a |
| scale-10000 | 0.701 | 5.11 | 7.75 | 0.66× | 2.22 | 2.30× | 189.54 | 51.74 | n/a |
| scale-100000 | 7.013 | 25.96 | 13.30 | 1.95× | 7.84 | 3.31× | 184.58 | 36.75 | 14 |
| scale-1000000 | 70.127 | 266.64 | 73.78 | 3.61× | 63.30 | 4.21× | 218.91 | 40.22 | 1 |
| scale-3000000 | 210.380 | 754.10 | 189.76 | 3.97× | 190.87 | 3.95× | 378.68 | 48.78 | 1 |
| wc | 70.127 | 20.69 | 38.34 | 0.54× | 34.43 | 0.60× | 224.59 | 42.92 | n/a |
| grep | 70.127 | 90.53 | 60.16 | 1.50× | 44.59 | 2.03× | 262.52 | 62.61 | 7 |
| filters | 70.127 | 157.25 | 76.91 | 2.04× | 69.60 | 2.26× | 221.75 | 39.99 | 2 |
| project | 70.127 | 128.05 | 58.02 | 2.21× | 48.60 | 2.63× | 216.79 | 38.81 | 3 |
| frequency | 70.127 | 363.80 | 100.84 | 3.61× | 103.02 | 3.53× | 294.69 | 45.83 | 1 |
| external-first | 70.127 | 73.98 | 67.86 | 1.09× | 64.08 | 1.15× | 242.55 | 39.88 | 29 |
| external-middle | 70.127 | 71.06 | 73.71 | 0.96× | 72.00 | 0.99× | 269.03 | 42.24 | n/a |
| external-last | 70.127 | 54.15 | 59.94 | 0.90× | 56.91 | 0.95× | 229.02 | 43.57 | n/a |
| external-only | 70.127 | 100.20 | 106.61 | 0.94× | 96.16 | 1.04× | 301.12 | 38.56 | n/a |
| match-1pct | 27.180 | 26.83 | 25.68 | 1.04× | 21.98 | 1.22× | 155.59 | 36.86 | 113 |
| match-20pct | 27.180 | 36.61 | 27.71 | 1.32× | 22.02 | 1.66× | 169.18 | 38.37 | 16 |
| match-90pct | 27.180 | 83.01 | 31.73 | 2.62× | 25.34 | 3.28× | 171.08 | 45.03 | 3 |
| match-100pct | 27.180 | 75.66 | 32.05 | 2.36× | 26.91 | 2.81× | 181.34 | 36.15 | 4 |
| keys-1 | 27.180 | 130.49 | 50.59 | 2.58× | 46.47 | 2.81× | 188.25 | 37.55 | 2 |
| keys-256 | 27.180 | 151.26 | 52.42 | 2.89× | 44.94 | 3.37× | 197.32 | 41.26 | 2 |
| keys-65536 | 27.180 | 152.07 | 145.90 | 1.04× | 157.55 | 0.97× | 261.32 | 42.54 | 19 |
| keys-500000 | 27.180 | 189.98 | 684.35 | 0.28× | 762.74 | 0.25× | 964.01 | 49.00 | n/a |
| line-64B | 32.000 | 93.49 | 27.00 | 3.46× | 20.69 | 4.52× | 166.20 | 37.94 | 3 |
| line-4096B | 32.000 | 34.99 | 18.08 | 1.94× | 11.72 | 2.99× | 214.99 | 55.02 | 12 |
| line-262144B | 32.000 | 93.57 | 20.83 | 4.49× | 12.86 | 7.27× | 176.03 | 52.33 | 3 |
| line-524288B | 32.000 | 32.60 | 27.69 | 1.18× | 26.42 | 1.23× | 195.78 | 46.40 | 35 |
| json-selector | 4.830 | 156.26 | 65.47 | 2.39× | 64.09 | 2.44× | 330.84 | 49.54 | 3 |
| json-interpreter | 4.830 | 143.33 | 264.13 | 0.54× | 299.24 | 0.48× | 558.56 | 44.11 | n/a |
| json-projection | 4.830 | 114.57 | 192.43 | 0.60× | 168.97 | 0.68× | 431.05 | 50.80 | n/a |
| json-array | 4.830 | 196.91 | 274.77 | 0.72× | 284.43 | 0.69× | 488.96 | 47.44 | n/a |
| json-two-jq | 4.830 | 146.05 | 230.54 | 0.63× | 213.15 | 0.69× | 470.39 | 46.59 | n/a |

## Throughput, CPU and variation

Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. MAD is median absolute deviation of elapsed time in milliseconds.

| Case | Unix MiB/s | Cached MiB/s | Binary MiB/s | Unix CPU | Cached CPU | Binary CPU | Unix MAD | Cached MAD | Binary MAD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 1.61 | 1.02 | 4.08 | 7.53 | 8.13 | 1.67 | 0.47 | 0.09 | 0.20 |
| scale-10000 | 137.16 | 90.46 | 315.56 | 9.90 | 9.28 | 2.13 | 0.56 | 0.78 | 0.25 |
| scale-100000 | 270.11 | 527.38 | 894.58 | 44.05 | 15.13 | 8.36 | 4.54 | 0.69 | 1.00 |
| scale-1000000 | 263.00 | 950.46 | 1107.81 | 421.28 | 73.56 | 63.94 | 34.17 | 3.54 | 2.33 |
| scale-3000000 | 278.98 | 1108.68 | 1102.20 | 1178.04 | 194.32 | 192.80 | 101.37 | 16.09 | 16.23 |
| wc | 3390.06 | 1829.03 | 2036.56 | 19.83 | 40.81 | 33.16 | 1.62 | 6.19 | 3.37 |
| grep | 774.62 | 1165.61 | 1572.56 | 94.77 | 61.48 | 45.92 | 18.00 | 9.11 | 6.46 |
| filters | 445.95 | 911.83 | 1007.53 | 320.95 | 82.11 | 68.77 | 13.26 | 2.62 | 8.35 |
| project | 547.65 | 1208.71 | 1442.88 | 127.66 | 60.09 | 48.03 | 7.23 | 2.74 | 2.74 |
| frequency | 192.76 | 695.45 | 680.71 | 416.86 | 104.27 | 107.66 | 26.53 | 6.00 | 15.61 |
| external-first | 947.86 | 1033.37 | 1094.33 | 108.74 | 91.52 | 85.22 | 4.01 | 3.82 | 3.10 |
| external-middle | 986.87 | 951.44 | 973.94 | 132.07 | 101.73 | 101.47 | 4.06 | 6.05 | 11.29 |
| external-last | 1295.14 | 1169.91 | 1232.15 | 93.71 | 65.52 | 58.98 | 4.63 | 3.97 | 6.53 |
| external-only | 699.83 | 657.81 | 729.30 | 120.36 | 129.23 | 120.54 | 8.95 | 13.89 | 5.03 |
| match-1pct | 1013.19 | 1058.57 | 1236.68 | 30.21 | 27.00 | 21.99 | 0.43 | 1.49 | 1.05 |
| match-20pct | 742.39 | 980.97 | 1234.49 | 51.51 | 27.43 | 22.23 | 2.23 | 0.64 | 0.21 |
| match-90pct | 327.42 | 856.49 | 1072.52 | 123.61 | 33.77 | 25.56 | 19.25 | 1.11 | 0.04 |
| match-100pct | 359.25 | 848.15 | 1009.84 | 124.39 | 34.39 | 25.52 | 25.02 | 4.13 | 2.65 |
| keys-1 | 208.30 | 537.27 | 584.95 | 153.25 | 51.40 | 48.15 | 14.47 | 5.33 | 4.24 |
| keys-256 | 179.69 | 518.54 | 604.85 | 177.16 | 55.59 | 45.38 | 9.37 | 4.26 | 1.93 |
| keys-65536 | 178.73 | 186.29 | 172.52 | 180.74 | 162.35 | 173.16 | 9.23 | 23.48 | 41.62 |
| keys-500000 | 143.07 | 39.72 | 35.63 | 227.27 | 802.25 | 919.07 | 37.98 | 33.48 | 135.24 |
| line-64B | 342.28 | 1185.32 | 1546.72 | 106.81 | 28.45 | 20.00 | 8.39 | 2.16 | 0.98 |
| line-4096B | 914.52 | 1769.81 | 2730.38 | 48.96 | 19.46 | 11.94 | 5.26 | 2.04 | 1.68 |
| line-262144B | 342.00 | 1536.32 | 2487.76 | 108.43 | 23.05 | 13.32 | 28.62 | 2.12 | 2.28 |
| line-524288B | 981.53 | 1155.61 | 1211.02 | 33.58 | 36.28 | 40.03 | 1.42 | 3.81 | 6.54 |
| json-selector | 30.91 | 73.76 | 75.35 | 159.83 | 66.69 | 61.79 | 7.23 | 1.84 | 3.33 |
| json-interpreter | 33.70 | 18.29 | 16.14 | 146.85 | 325.80 | 374.69 | 6.95 | 18.49 | 49.59 |
| json-projection | 42.15 | 25.10 | 28.58 | 116.62 | 227.14 | 200.96 | 3.93 | 25.94 | 4.31 |
| json-array | 24.53 | 17.58 | 16.98 | 199.51 | 328.31 | 332.87 | 8.56 | 35.20 | 36.54 |
| json-two-jq | 33.07 | 20.95 | 22.66 | 210.48 | 395.10 | 367.51 | 12.49 | 10.14 | 25.89 |

## Reference commands

- scale-100, scale-10000, scale-100000, scale-1000000, scale-3000000 use `grep -F api | cut -d ' ' -f 3 | grep -F user1 | wc -l`.
- wc use `wc -l`.
- grep use `grep -F ERROR | wc -l`.
- filters use `grep -F api | grep -vF debug | grep -F ERROR | wc -l`.
- project use `cut -d ' ' -f 3`.
- frequency, keys-1, keys-256, keys-65536, keys-500000 use `cut -d ' ' -f 3 | sort | uniq -c`.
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
