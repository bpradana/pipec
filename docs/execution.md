# How pipec runs a pipeline

[Command reference](reference.md) · [Resource controls](reference.md#parallelism-and-memory) · [Benchmarks](benchmarks.md)

Use `pipec explain` to see which commands pipec combines. The actual algorithm can also depend on the file size and the values in the input. The thresholds below describe the current implementation.

## Scanning and filtering

On regular files of at least 16 MiB, pipec can split input at record boundaries and use one worker per 8 MiB, up to `GOMAXPROCS`. Filters and projections preserve output order. Streaming input stays serial within each group.

For adjacent fixed-string filters, pipec samples up to 32 KiB of buffered records and tests the most selective predicate first. It keeps predicates on the same side of any operation that changes the text. ASCII case translation processes eight bytes at a time and preserves non-ASCII bytes.

## JSON output

On regular files starting at 512 KiB, standalone raw field lookups, recognized raw selectors and compact object or array projections can run in parallel. Workers read newline-aligned blocks of about 1 MiB, up to the job limit. Each worker reuses its input, parser and output buffers. The writer publishes completed blocks in input order.

Compact string fields and simple nested lookups can be read directly. More complex rows are validated before the worker extracts values. If a block contains an unsupported value, multiline JSON or an oversized record, pipec discards unpublished blocks and resumes the streaming decoder at the first uncommitted offset. Pipes and general queries retain their existing behavior. Statistics use the streaming path.

## JSON reductions

For flat JSON objects with unescaped UTF-8 string values, simple raw field lookups and selectors can count, deduplicate or group directly in parallel. Compact object and array projections followed by `wc -l` can validate records and count them without building output. A compact field lookup followed by `jq -r '.' | wc -l` can also use a single scan.

If a record needs the general decoder, pipec discards speculative results and restarts at the input offset where the query began. General jq queries on large regular files evaluate batches in input order.

## Ordering and counting

Ordinary and numeric sorts followed by `head` or `tail` use a bounded heap. Field sorts such as `sort -k3,3 | head -5` also use a bounded heap with `head`. Workers compare the primary field before copying a candidate. Ties use the remaining keys and then the whole line. A full field sort caches parsed keys and sorts chunks in parallel. Single-key regular files from 256 KiB to 1 GiB can use offsets into one input buffer. For lines already in tie-break order, pipec can group offsets by field and sort only the distinct fields. It checks the ordering across the entire file before writing output.

Simple literal substitutions and deletions that preserve LF can share a pass with other line operations. They retain a missing final newline until a command such as `cut` or `grep` adds one.

For limits up to 4,096, pipec can use one worker per MiB up to `GOMAXPROCS`. A final line count can skip ordering and trailing field projections. The count still includes a partial last record when `cut` or `sort` would have added its terminating newline.

A frequency ranking (`sort | uniq -c | sort -rn`, optionally followed by
`head`) can count directly into an array of 65,536 counters per worker.
For regular inputs from 4 MiB to below 4 GiB, pipec checks for three shapes.

- A single field from `cut` with one varying decimal number between constant text fragments.
- A literal grep followed by a first-field cut with a common dotted prefix and two decimal octets. ARM64 builds can scan 64 candidate positions at once for three-byte literals.
- A raw jq selector on compact two-string objects with the test field first and a decimal ID at the end of the projected value.

Each scan checks the format of every key it counts. Values with leading
zeros, out-of-range IDs or unfamiliar layouts trigger a retry through the
general engine. The file mapping is read-only and can use memory outside
the Go heap. Key limits and stage statistics disable this optimization.

## Radix sorting

On regular files of at least 256 KiB, radix sorting uses two key buffers capped at 256 MiB combined. The short path handles up to 16,777,216 keys. The wide path handles up to 8,388,608 keys.

- `sort`, `sort -r`, `sort -u` and `sort | uniq -c` accept keys up to 16 bytes long without NULs, including keys produced by fused filters or projections. For a first key of 17–64 bytes, pipec can also store its leading bytes once and sort the remaining 16-byte suffixes. All subsequent keys must share that prefix and fit the suffix width. A mismatch triggers a full retry before output. An initial sample with many duplicates favors hash aggregation. A distinct-key limit disables radix sorting.
- `sort -n` and `sort -rn` accept signed 64-bit integers written in canonical decimal form, such as `0`, `12` and `-42`.

If any row cannot be represented exactly, pipec rereads the file from its starting offset before writing output. The general numeric comparator preserves decimal precision and breaks ties by the entire line. General frequency and unique queries use hash tables or sorted batches. Grouped top-N limits the final selection only. Plain sort buffers all rows. Large individual records and JSON results must fit in memory.

## Snapshot storage

Preparation creates a new owner-only file and refuses to replace an existing
path. The snapshot contains a fixed header and a complete input copy.
It reflects the input at preparation time. Use a stable source and a new
destination for each snapshot. Treat snapshots as immutable and keep them
as private as the source file. Interrupted preparation may leave an
incomplete destination. Use a new path for the next attempt.

Direct prepared execution checks the header checksum and file length. It
trusts the payload for fast queries. Session startup also checks the full
payload digest. The index stores a newline count and a bitmap of hashed
three-byte sequences. Single literal grep counts can skip scanning when a
sequence is absent. Possible matches are checked against the actual input.
Other pipelines read the snapshot payload through the ordinary engine.

## Session protocol and caching

A session accepts one pipeline per line on stdin (up to 1 MiB), skips
empty lines and concatenates stdout in request order. It continues after
query errors and exits with status 1 if any request failed. A prepared session retains the
128 most recently used literal counts for patterns up to 4096 bytes,
including reuse between positive and inverted searches.

A prepared session can also reuse one frequency ranking across different limits.
For example, these queries scan the snapshot once if the ranking fits.

```sh
printf '%s\n' 'sort | uniq -c | sort -rn | head -5' 'sort | uniq -c | sort -rn | head -20' | pipec session --prepared access.pipec
```

The ranking must fit in 100,000 distinct keys and 4 MiB of key bytes.
The engine retains the complete ranking for eligible single-stage text
queries, simple jq field projections and specialized jq selectors. Changing
the filter or projection requires a new scan. The session pays for sorting
the retained keys on the first request. A direct query with a small
`head` limit uses a bounded heap.
