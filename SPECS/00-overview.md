# Time semantics

A local date and clock reading can identify zero, one or multiple instants in a named zone. Keep the civil value until the caller supplies zone rules and a gap or fold policy. Use a duration for elapsed time and a period for calendar movement across an offset change.

Applications receive time values that can carry an offset, depend on a local
clock, or represent elapsed or calendar time. go-time lets a caller parse a
value, inspect ambiguity, preserve the intended precision, and perform the
corresponding arithmetic. The package owns the value and its failure
semantics. The caller owns interaction, display, storage, and scheduling.

## Spec coverage

| Coverage | Authority |
| --- | --- |
| Consumer flow, public entry points, concurrency | [API surface](70-api-surface.md) |
| Identity, zero values, wire formats | [Domain model](10-domain-model.md) |
| Accepted input, ambiguity, diagnostics | [Parsing](20-parsing.md) |
| Timeline and calendar arithmetic | [Computation](40-computation.md) |
| Explicit and bundled zone data | [Time zones](50-timezone.md) |
| Failure identities and caller-owned detail | [Errors](60-errors.md) |
| Output projection | [Formatting](30-formatting.md) |
| Product boundaries and precision | [Integration](80-integration.md) |
| Package ownership and dependency direction | [Architecture](#architecture) |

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

## Dependencies

Use the standard library for clocks, arithmetic bridges, and Go’s
native `encoding/json/v2` and `encoding/json/jsontext` for wire boundaries.
Use `golang.org/x/text/language` for BCP-47 input tags. The runtime loads no
display locale data or remote time zone rules.
