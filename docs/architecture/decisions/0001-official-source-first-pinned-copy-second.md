# 1. Official source first, pinned copy second

Status: accepted, 2026-12-29

## Context

NASA's Meteorite Landings file is offline. The catalogue page at data.gov still
points to it, but the file answers 404 and the old API is gone. The license of
the dataset is "not specified".

## Decision

Try the official address first. If it fails, use the public copy in the
TidyTuesday repository, pinned to a commit and a SHA-256 checksum. Name the
source in every answer. Do not store the dataset in this repository.

## Rejected

- **Only the copy**: the server would never return to the official source.
- **Bundling the file**: simple and offline, but the license is unclear.
- **Reading the Meteoritical Bulletin Database**: more current, but it offers no
  API, and scraping it is not ours to decide.

## Consequences

The first call needs the network. While NASA is offline it costs one extra
request per download, and at most five seconds: the address sometimes stays
silent instead of answering 404. The daily live job shows when a source changes.
