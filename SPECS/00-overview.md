# Time semantics

Applications receive time values that can carry an offset, depend on a local
clock, or represent elapsed or calendar time. go-time lets a caller parse a
value, inspect ambiguity, preserve the intended precision, and perform the
corresponding arithmetic. The package owns the value and its failure
semantics. The caller owns interaction, display, storage, and scheduling.

## Spec coverage

| Coverage | Authority | Observable evidence |
| --- | --- | --- |
| Consumer flow, public entry points, concurrency | [API surface](70-api-surface.md) | Executable examples and typed parser tests |
| Identity, zero values, wire formats | [Domain model](10-domain-model.md) | Constructors and concrete JSON tests |
| Accepted input, ambiguity, diagnostics | [Parsing](20-parsing.md) | Formal, natural, typed, and interval parser tests |
| Timeline and calendar arithmetic | [Computation](40-computation.md) | Leap date, DST, and overflow tests |
| Explicit and bundled zone data | [Time zones](50-timezone.md) | Resolution, snapshot, and generator tests |
| Failure identities and caller-owned detail | [Errors](60-errors.md) | Sentinel and typed cause assertions |
| Output projection | [Formatting](30-formatting.md) | Stdlib bridge examples |
| Product boundaries and precision | [Integration](80-integration.md) | Consumer precision rules and wire round-trip tests |
| Architecture, dependencies, coding, verification | This document and [Agents.md](../Agents.md) | Native module graph and `task verify` |

## Architecture

| Area | Owned paths | Direction |
| --- | --- | --- |
| Public value and error semantics | Root package | Uses the standard library and the internal timezone boundary |
| Input parsing | Root `parse*.go` | Builds the same values for diagnostic and typed entry points |
| Controlled natural grammar | `internal/natural/` | Returns civil components to the parser for zone resolution |
| Rule snapshots and resolution | `internal/zone/` | Reads bundled or caller-supplied TZif without ambient zone configuration |
| Data generation | `internal/zone/geniana/`, `internal/zone/genwindows/`, `internal/zone/genlock/` | Verifies locked inputs and produces deterministic catalogs |

The parser determines which value the input denotes. Formal and natural
local date-times share the civil-time resolver. The rules snapshot owns
both the standard-library location and the metadata for finding the valid
occurrences. A caller handles gaps and folds before consuming a DateTime.

Exact Duration and calendar Period remain distinct so a call makes its unit
of arithmetic explicit. A zone can affect a calendar operation. It cannot
change an Instant's timeline identity.

## Dependencies and verification

Use the standard library for clocks, arithmetic bridges, and Go 1.27.4's
native `encoding/json/v2` and `encoding/json/jsontext` for wire boundaries.
Use `golang.org/x/text/language` for BCP-47 input tags and
`github.com/google/go-cmp/cmp` for test comparisons. The runtime loads no
display locale data or remote time zone rules.

From the repository root, run `task verify` for module tidiness, format,
vet, lint, YAML, race, and vulnerabilities. Run `go test -race -count=1 ./...`
to verify the value, parsing, conversion, JSON, and generated-data suites
with executable examples.
