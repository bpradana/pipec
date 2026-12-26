# End-to-end pipeline benchmark

41 workloads, 7 execution rounds per workload. Each pipec configuration matched Bash output length and SHA-256 before timing.

The benchmark ran on `Linux-7.2.9-orbstack-00391-g2b298d05fbd4-aarch64-with-glibc2.36` with `go version go1.26.10 linux/arm64`, `GOMAXPROCS=6` and `LC_ALL=C`.

Times are medians in milliseconds, including startup. Speedup divides Bash time by pipec time. Ratios above 1× favor pipec. Direct runs the CLI. Serial runs the CLI with GOMAXPROCS=1. Binary runs the saved program. Build measures compilation separately.

Median direct speedup across workloads was **3.33×**. The range was 0.34× (`unique-shuffled`) to 7.75× (`line-64B`).

- Direct CLI was faster than Bash on 38 of 41 cases.
- Prebuilt executable was faster than Bash on 38 of 41 cases.
- Single-core CLI was faster than Bash on 33 of 41 cases.

These counts describe this test matrix. They do not predict the mix of jobs on another system. See [methodology](README.md#expanded-suite) and [raw samples](matrix.json).

## Wall time

| Case | MiB | Unix | Direct | Direct speedup | Binary | Binary speedup | Serial | Build |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 0.007 | 2.31 | 1.99 | 1.16× | 1.18 | 1.97× | 1.92 | 61.41 |
| scale-10000 | 0.701 | 3.94 | 2.66 | 1.48× | 2.26 | 1.75× | 2.87 | 63.12 |
| scale-100000 | 7.013 | 24.45 | 10.82 | 2.26× | 10.16 | 2.41× | 10.86 | 63.21 |
| scale-1000000 | 70.127 | 147.99 | 26.80 | 5.52× | 22.42 | 6.60× | 88.64 | 68.02 |
| scale-3000000 | 210.380 | 429.69 | 57.52 | 7.47× | 61.33 | 7.01× | 259.82 | 65.95 |
| wc | 70.127 | 20.08 | 7.34 | 2.73× | 7.06 | 2.84× | 12.58 | 62.25 |
| grep | 70.127 | 45.09 | 14.50 | 3.11× | 13.23 | 3.41× | 50.12 | 60.43 |
| filters | 70.127 | 141.65 | 21.84 | 6.49× | 22.33 | 6.34× | 86.98 | 68.36 |
| project | 70.127 | 114.11 | 61.20 | 1.86× | 59.77 | 1.91× | 61.92 | 49.55 |
| frequency | 70.127 | 312.00 | 44.01 | 7.09× | 43.16 | 7.23× | 102.25 | 71.39 |
| top10 | 70.127 | 315.78 | 47.12 | 6.70× | 41.99 | 7.52× | 102.62 | 69.76 |
| regex | 70.127 | 69.43 | 26.20 | 2.65× | 25.48 | 2.72× | 112.96 | 55.63 |
| external-first | 70.127 | 57.61 | 17.27 | 3.34× | 15.72 | 3.66× | 54.14 | 69.20 |
| external-middle | 70.127 | 60.12 | 16.96 | 3.54× | 16.46 | 3.65× | 64.61 | 58.72 |
| external-last | 70.127 | 67.27 | 24.08 | 2.79× | 21.61 | 3.11× | 61.51 | 62.85 |
| external-only | 70.127 | 63.13 | 45.23 | 1.40× | 44.66 | 1.41× | 46.35 | 63.35 |
| alternation | 70.127 | 68.01 | 14.52 | 4.68× | 14.57 | 4.67× | 55.55 | 63.94 |
| repeat | 70.127 | 130.20 | 39.36 | 3.31× | 37.95 | 3.43× | 178.61 | 62.16 |
| unique-shuffled | 14.199 | 222.57 | 664.05 | 0.34× | 673.71 | 0.33× | 842.38 | 55.26 |
| freq-shuffled | 14.199 | 369.77 | 684.00 | 0.54× | 695.83 | 0.53× | 881.28 | 62.04 |
| numeric | 6.570 | 162.56 | 443.29 | 0.37× | 450.13 | 0.36× | 1010.65 | 63.80 |
| numeric-top | 6.570 | 95.67 | 69.17 | 1.38× | 68.20 | 1.40× | 70.93 | 58.71 |
| match-1pct | 27.180 | 30.40 | 14.45 | 2.10× | 13.80 | 2.20× | 31.80 | 67.16 |
| match-20pct | 27.180 | 43.25 | 15.42 | 2.80× | 14.37 | 3.01× | 32.95 | 65.59 |
| match-90pct | 27.180 | 77.39 | 16.34 | 4.74× | 16.20 | 4.78× | 36.91 | 57.12 |
| match-100pct | 27.180 | 85.78 | 16.21 | 5.29× | 16.34 | 5.25× | 37.23 | 61.53 |
| keys-1 | 27.180 | 117.52 | 28.44 | 4.13× | 30.57 | 3.84× | 50.09 | 64.81 |
| keys-256 | 27.180 | 133.88 | 32.58 | 4.11× | 33.31 | 4.02× | 53.22 | 61.30 |
| keys-65536 | 27.180 | 135.20 | 35.16 | 3.84× | 33.16 | 4.08× | 65.05 | 60.61 |
| keys-500000 | 27.180 | 154.35 | 40.82 | 3.78× | 39.21 | 3.94× | 71.50 | 60.15 |
| line-64B | 32.000 | 84.31 | 10.88 | 7.75× | 9.74 | 8.65× | 23.25 | 63.10 |
| line-4096B | 32.000 | 23.70 | 6.92 | 3.43× | 6.69 | 3.54× | 9.75 | 65.41 |
| line-262144B | 32.000 | 11.04 | 4.59 | 2.41× | 4.07 | 2.72× | 4.79 | 63.64 |
| line-524288B | 32.000 | 11.76 | 7.51 | 1.57× | 6.75 | 1.74× | 5.99 | 70.63 |
| json-selector | 4.830 | 218.17 | 63.71 | 3.42× | 63.86 | 3.42× | 64.55 | 59.52 |
| json-interpreter | 4.830 | 216.46 | 65.04 | 3.33× | 63.39 | 3.41× | 63.82 | 69.99 |
| json-projection | 4.830 | 187.17 | 58.70 | 3.19× | 57.75 | 3.24× | 58.35 | 69.59 |
| json-not-equal | 4.830 | 232.06 | 60.56 | 3.83× | 60.04 | 3.87× | 60.54 | 64.17 |
| json-object | 4.830 | 341.34 | 62.08 | 5.50× | 60.39 | 5.65× | 61.11 | 63.18 |
| json-array | 4.830 | 276.37 | 64.58 | 4.28× | 63.46 | 4.35× | 64.54 | 65.02 |
| json-two-jq | 4.830 | 234.42 | 77.10 | 3.04× | 76.82 | 3.05× | 91.22 | 69.31 |

## Throughput, CPU and variation

Throughput is input MiB divided by median elapsed seconds. CPU is cumulative child user and system time in milliseconds. MAD is median absolute deviation of elapsed time in milliseconds.

| Case | Unix MiB/s | Direct MiB/s | Binary MiB/s | Unix CPU | Direct CPU | Binary CPU | Unix MAD | Direct MAD | Binary MAD |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| scale-100 | 2.99 | 3.47 | 5.88 | 3.53 | 2.15 | 1.22 | 0.64 | 0.19 | 0.06 |
| scale-10000 | 177.92 | 263.60 | 310.53 | 6.09 | 2.92 | 2.32 | 0.27 | 0.15 | 0.11 |
| scale-100000 | 286.78 | 647.93 | 690.49 | 28.07 | 11.01 | 10.27 | 0.39 | 0.13 | 0.33 |
| scale-1000000 | 473.87 | 2617.16 | 3127.87 | 288.55 | 100.11 | 102.28 | 1.34 | 2.86 | 2.61 |
| scale-3000000 | 489.62 | 3657.26 | 3430.30 | 869.05 | 282.51 | 326.29 | 32.51 | 4.09 | 6.37 |
| wc | 3493.06 | 9552.75 | 9934.38 | 19.87 | 15.40 | 14.71 | 0.08 | 1.13 | 0.85 |
| grep | 1555.40 | 4836.00 | 5302.19 | 45.54 | 55.18 | 52.65 | 0.23 | 0.36 | 0.55 |
| filters | 495.06 | 3210.79 | 3140.19 | 220.62 | 95.41 | 94.48 | 4.59 | 2.20 | 0.50 |
| project | 614.53 | 1145.94 | 1173.36 | 113.92 | 61.52 | 59.92 | 0.34 | 0.22 | 0.04 |
| frequency | 224.77 | 1593.54 | 1624.66 | 317.50 | 145.66 | 142.86 | 2.01 | 1.94 | 1.47 |
| top10 | 222.07 | 1488.10 | 1669.96 | 328.95 | 142.28 | 155.86 | 3.78 | 3.74 | 4.38 |
| regex | 1010.02 | 2676.49 | 2752.23 | 69.21 | 123.89 | 115.86 | 0.27 | 0.56 | 0.45 |
| external-first | 1217.20 | 4061.08 | 4460.71 | 59.19 | 58.44 | 58.07 | 0.67 | 1.71 | 0.26 |
| external-middle | 1166.41 | 4134.35 | 4260.95 | 88.69 | 66.62 | 67.44 | 1.48 | 1.67 | 0.77 |
| external-last | 1042.50 | 2912.00 | 3245.41 | 71.04 | 69.78 | 68.30 | 0.32 | 4.25 | 2.11 |
| external-only | 1110.78 | 1550.41 | 1570.06 | 64.25 | 45.52 | 44.86 | 1.74 | 0.45 | 0.67 |
| alternation | 1031.17 | 4831.00 | 4811.77 | 67.67 | 56.26 | 57.68 | 0.25 | 1.38 | 2.00 |
| repeat | 538.61 | 1781.63 | 1848.12 | 130.42 | 187.45 | 181.87 | 0.47 | 3.26 | 1.69 |
| unique-shuffled | 63.80 | 21.38 | 21.08 | 666.61 | 792.64 | 816.25 | 2.25 | 3.50 | 10.57 |
| freq-shuffled | 38.40 | 20.76 | 20.41 | 877.75 | 820.97 | 837.26 | 3.26 | 6.28 | 1.17 |
| numeric | 40.41 | 14.82 | 14.60 | 582.93 | 1128.85 | 1109.14 | 3.75 | 11.46 | 11.27 |
| numeric-top | 68.67 | 94.98 | 96.33 | 494.91 | 71.22 | 70.14 | 6.94 | 0.08 | 0.41 |
| match-1pct | 894.01 | 1880.56 | 1969.12 | 31.26 | 32.02 | 31.38 | 0.71 | 0.17 | 0.80 |
| match-20pct | 628.37 | 1762.40 | 1891.82 | 45.67 | 33.51 | 32.25 | 0.32 | 0.58 | 0.69 |
| match-90pct | 351.20 | 1663.69 | 1677.66 | 86.20 | 37.48 | 36.39 | 1.11 | 0.22 | 0.40 |
| match-100pct | 316.87 | 1676.62 | 1663.28 | 93.50 | 37.27 | 37.01 | 1.95 | 0.79 | 0.27 |
| keys-1 | 231.28 | 955.69 | 889.01 | 121.52 | 65.92 | 62.80 | 0.99 | 0.82 | 1.66 |
| keys-256 | 203.01 | 834.35 | 815.94 | 136.92 | 71.47 | 64.95 | 0.72 | 1.40 | 1.68 |
| keys-65536 | 201.04 | 772.99 | 819.73 | 140.97 | 80.74 | 76.18 | 1.62 | 0.56 | 2.02 |
| keys-500000 | 176.09 | 665.86 | 693.22 | 157.59 | 81.47 | 76.64 | 0.94 | 0.94 | 1.95 |
| line-64B | 379.56 | 2941.18 | 3283.74 | 84.84 | 23.67 | 22.50 | 0.36 | 0.65 | 0.72 |
| line-4096B | 1349.93 | 4625.61 | 4783.26 | 24.16 | 10.23 | 9.08 | 0.18 | 0.29 | 0.27 |
| line-262144B | 2897.76 | 6974.72 | 7872.08 | 11.19 | 5.41 | 4.49 | 0.31 | 0.49 | 0.42 |
| line-524288B | 2721.78 | 4262.69 | 4744.26 | 11.89 | 7.73 | 7.24 | 0.10 | 1.08 | 1.40 |
| json-selector | 22.14 | 75.80 | 75.63 | 219.06 | 64.86 | 64.29 | 1.22 | 0.45 | 0.43 |
| json-interpreter | 22.31 | 74.26 | 76.19 | 217.48 | 66.30 | 64.46 | 0.28 | 1.14 | 1.15 |
| json-projection | 25.80 | 82.28 | 83.63 | 187.54 | 59.05 | 57.87 | 0.49 | 0.24 | 0.35 |
| json-not-equal | 20.81 | 79.75 | 80.44 | 232.36 | 60.80 | 60.20 | 0.92 | 0.20 | 0.30 |
| json-object | 14.15 | 77.80 | 79.97 | 341.73 | 62.51 | 60.56 | 2.13 | 0.42 | 0.31 |
| json-array | 17.48 | 74.78 | 76.10 | 275.68 | 64.97 | 63.64 | 2.80 | 0.28 | 0.11 |
| json-two-jq | 20.60 | 62.64 | 62.87 | 297.49 | 85.60 | 84.89 | 1.97 | 1.22 | 1.14 |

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
