# NASA Meteorites MCP

[![CI](https://github.com/marcowork2/nasa-meteorites-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/marcowork2/nasa-meteorites-mcp/actions/workflows/ci.yml)
[![Live sources](https://github.com/marcowork2/nasa-meteorites-mcp/actions/workflows/live.yml/badge.svg)](https://github.com/marcowork2/nasa-meteorites-mcp/actions/workflows/live.yml)

An [MCP](https://modelcontextprotocol.io) server that lets an AI assistant
search all 45,716 meteorites of NASA's *Meteorite Landings* dataset, and the
fireballs that NASA/JPL reports today. One static binary, no API key.

> Which meteorites fell within 100 km of Utrecht?

```text
3 meteorites match, showing 1-3
id | name | class | mass | fall and year | lat, lon
24135 | Utrecht | L6 | 9.7 kg | fell 1843 | 52.11667, 5.18333 | 5.2 km
24103 | Uden | LL7 | 710 g | fell 1840 | 51.65, 5.61667 | 59.6 km
10019 | Ellemeet | Diogenite | 1.47 kg | fell 1925 | 51.75, 4 | 85.6 km
source: TidyTuesday mirror of the NASA dataset (June 2019)
```

## Tools

| Tool | What it does |
| --- | --- |
| `meteorite_search` | Find meteorites by name, class, fall, year, mass, or distance to a place. Sorted and paged, so every row can be reached |
| `meteorite_get` | One meteorite by id or exact name, with notes about unusable values |
| `meteorite_stats` | Counts, total mass and the largest one per class, fall, year, decade or century |
| `fireball_search` | Fireballs from the live [NASA/JPL Fireball API](https://ssd-api.jpl.nasa.gov/doc/fireball.html) |
| `asteroid_approaches` | Asteroids and comets that pass the Earth, past and future, from the live [close-approach API](https://ssd-api.jpl.nasa.gov/doc/cad.html) |
| `impact_risk` | Objects for which NASA cannot rule out an impact yet, with the probability, from the live [Sentry list](https://cneos.jpl.nasa.gov/sentry/) |

All tools are read-only. They answer in compact text, or in JSON with
`format: "json"`.

### Ready-made questions

Clients that support MCP prompts offer these in their menu:

| Prompt | Question |
| --- | --- |
| `meteorites-near` | Which meteorites came down near a place? |
| `sky-this-month` | What passes the Earth soon, and is it dangerous? |
| `meteorite-report` | What does the data say about one meteorite? |

## Install

With Go:

```bash
go install github.com/marcowork2/nasa-meteorites-mcp/cmd/nasa-meteorites-mcp@latest
```

Then add `nasa-meteorites-mcp` as a command to your MCP client. Or use Docker, for
any client that reads an `mcpServers` block:

```json
{
  "mcpServers": {
    "nasa-meteorites": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "ghcr.io/marcowork2/nasa-meteorites-mcp:latest"]
    }
  }
}
```

Binaries for Linux, macOS and Windows are on the
[releases page](https://github.com/marcowork2/nasa-meteorites-mcp/releases). This
proves that a download was built here, from the tagged commit:

```bash
gh attestation verify nasa-meteorites-mcp_*.tar.gz -R marcowork2/nasa-meteorites-mcp
```

To get all the data at once, without an assistant:

```bash
nasa-meteorites-mcp export > meteorites.jsonl
nasa-meteorites-mcp export geojson > meteorites.geojson   # for QGIS or a web map
nasa-meteorites-mcp export csv > meteorites.csv           # for a spreadsheet
```

Every export has all rows. In GeoJSON a meteorite without a usable position has
no geometry, as [RFC 7946](https://www.rfc-editor.org/rfc/rfc7946#section-3.2)
describes.

## Where the data comes from

NASA took the *Meteorite Landings* file offline: in December 2026 its official
address answers 404. The server therefore tries these sources in order:

1. The official NASA address, so it recovers by itself if the file returns.
2. A public copy of the NASA file from June 2019, pinned to one commit and
   verified with a SHA-256 checksum.

Every answer names the source that was used. The list is a snapshot: it ends in
2013. The data was compiled by The Meteoritical Society; for current entries use
the [Meteoritical Bulletin Database](https://www.lpi.usra.edu/meteor/).

The dataset is downloaded on first use and cached for a week in the cache folder
of the user. `METEORITES_CACHE_DIR` changes that folder.

### Values that cannot be right

The dataset has known faults. The server does not pass them on as facts: it
reports the value as unknown and says why.

| In the dataset | Rows | Why it is dropped |
| --- | ---: | --- |
| Position (0, 0) | 6,214 | A placeholder in the Atlantic Ocean |
| Mass of 0 g | 19 | Not a mass |
| Longitude outside ±180° | 1 | Meridiani Planum was found by a rover on Mars |
| Year 2101 | 1 | In the future |

## How it is built

```text
cmd/nasa-meteorites-mcp   command line, wiring
internal/server           MCP tools, text and JSON output
internal/dataset          sources, checksum, disk cache
internal/meteorite        model, CSV parser, search, statistics (no I/O)
internal/fireball         fireballs from NASA/JPL
internal/asteroid         asteroids from NASA/JPL
internal/jpl              what the NASA/JPL APIs have in common
internal/export           JSON lines, GeoJSON and CSV
internal/fetch            HTTP with size limit and bounded retry
```

The reasons behind the design are in the
[decision records](docs/architecture/decisions).

## Quality gates

Every pull request must pass one required check, `quality-gate`, which needs:

| Gate | Tool |
| --- | --- |
| Style and static analysis | golangci-lint with gosec, tidy `go.mod` |
| Tests in random order with the race detector, at least 95% coverage | `go test` |
| Tests on macOS and Windows | GitHub Actions matrix |
| Fuzzing of the CSV parser | Go fuzzing |
| Known vulnerabilities, secrets in the history | govulncheck, gitleaks |
| Workflow correctness and security | actionlint, zizmor |
| The container speaks MCP, read-only and without network | `scripts/smoke.sh` |

A daily job asks the real NASA services, so a source that disappears is noticed.
Actions and base images are pinned by hash and updated by Dependabot. A tag
builds the release: binaries, checksums, SBOMs and a multi-platform image.

```bash
make            # lint, tests with coverage gate, vulnerabilities, build
make fuzz       # fuzz the parser
make test-live  # the tools against the real services
make smoke      # the binary over standard input and output
```

See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## License

The code is under the [MIT license](LICENSE). The data is not part of this
repository. This project is not affiliated with or endorsed by NASA.
