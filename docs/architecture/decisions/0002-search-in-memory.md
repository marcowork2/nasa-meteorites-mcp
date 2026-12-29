# 2. Search in memory

Status: accepted, 2026-12-29

## Context

The dataset has 45,716 rows, 3.7 MB as CSV, and does not change while the server
runs.

## Decision

Load it once into a slice and scan the slice for each query.

## Rejected

- **SQLite**: a dependency, a schema and an import step, for a scan that takes
  milliseconds.
- **A spatial index**: `BenchmarkSearchNear` measures the distance search over
  45,000 rows. It has to become a problem first.

## Consequences

No database and no dependencies beyond the MCP SDK. A dataset that is a hundred
times larger would need another choice.
