// Package bench holds the benchmarks `make bench` runs at 1M synthetic listens (build tag bench; internal/synth):
// ingest throughput against its floor (ADR-0013) and the cost of the other bulk operations, recorded in ADR-0013;
// an export's import, whose Go heap must stay under its bound (ADR-0018), also for the largest crafted export the limits
// allow (4 GiB; it needs 12 GiB of free disk space under the user's cache directory, else it is skipped); and the statistics' p95 against their
// budgets (ADR-0013), also on a real export when CASSETTA_BENCH_EXPORT names one.
package bench
