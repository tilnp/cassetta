// Package bench holds the benchmarks `make bench` runs at 1M synthetic listens (build tag bench; internal/synth):
// ingest throughput against its floor (ADR-0013) and the cost of the other bulk operations, recorded in ADR-0013;
// and an export's import, whose Go heap must stay under its bound (ADR-0018).
package bench
