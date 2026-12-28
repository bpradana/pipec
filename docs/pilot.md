# Daily log processing pilot

Invite ten volunteers who already process logs daily. Start with a private, read-only sample.

## Check each pipeline

1. Inspect the [execution plan](guide.md#check-a-pipeline) with `pipec explain`.
2. Run the original command and pipec separately. Use `--warn-external` to see which programs run.
3. Compare exit status and output before timing. Use `verify` only with read-only tools.
4. Time each command five times on the same data and record the median.

## Report findings

Share the following manually, with sensitive arguments, paths, IPs and record contents replaced by synthetic examples.

- OS, pipec version and reference tool versions
- Pipeline, input size, line count, key lengths and repetition
- Expected and actual status, first differing output and fallback reason
- Median elapsed time across five runs of each command

## Weekly review

Track unique active volunteers, unresolved mismatches, native coverage and slower workloads weekly. Turn each reproducible difference into a regression test. No telemetry or automatic shell changes are required.

Keep the proposed Zsh widget disabled until two consecutive pilot weeks and compatibility runs have no unresolved correctness regressions. Before enabling it, test native-only planning, untouched shell syntax and history, bypass behavior and unchanged execution for unsupported commands.
