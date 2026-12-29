# 3. Unknown is not zero

Status: accepted, 2026-12-29

## Context

The dataset uses 0 g, position (0, 0) and the year 2101 where the value is
unknown or wrong. An assistant repeats what a tool says, so "found at 0, 0"
becomes a false statement to a person.

## Decision

The parser turns impossible values into unknown (`nil`, `?` in text, `null` in
JSON) and adds a note to the meteorite. Unknown values never match a range
filter and sort last in both directions.

## Consequences

Totals can differ from other tools that count zeros as values. The notes and the
README say so. A fuzz test guards that no impossible value gets through.
