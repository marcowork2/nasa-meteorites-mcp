# 4. Text by default, JSON on request

Status: accepted, 2026-12-29

## Context

Everything a tool returns takes space in the context of the assistant. JSON
repeats every key on every row.

## Decision

Tools answer with one line per result and one header line. `format: "json"`
gives the full structure. A page has 25 results by default and 500 at most, and
says how to get the next one.

## Consequences

The text layout is for reading, not for parsing, and may change. Programs should
use JSON, or the `export` command for the whole dataset.
