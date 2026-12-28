# Time semantics

A local date and clock reading can identify zero, one, or multiple instants in
a named zone. Keep the civil value until the caller supplies zone rules and a
gap or fold policy. Use a duration for elapsed time and a period for calendar
movement across an offset change.

Applications receive time values that can carry an offset, depend on a local
clock, or represent elapsed or calendar time. `go-time` lets a caller parse a
value, inspect ambiguity, preserve intended precision, and perform checked
arithmetic. The package owns the value and its failure semantics. The caller
owns interaction, display, storage, and scheduling.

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
| Public value, error, and codec semantics | Root package (`gotime`) | Uses the Go standard library and `internal/zone` |
| Formal input parsing | [Scanner](../scan.go), [diagnostic parser](../parse.go) and [typed entry points](../parse_typed.go) | Share the input grammar. The [precision rules](20-parsing.md#supported-formal-inputs) distinguish warning-bearing results from typed values. |
| Optional natural-language parsing | `natural/` | Layers multi-locale grammars on top of `gotime.Parse` and `LocalDateTime.Resolve` |
| Rule snapshots and resolution | `internal/zone/` | Resolves explicit zone names using the bundled rules. Accepts isolated caller-supplied TZif data. See [zone sources](50-timezone.md#zone-identity-and-sources). |
| Data generation | `internal/zone/gen/` | Verifies locked inputs in `sources.json` and produces deterministic catalogs |

Formal and natural local date-times share the same civil-time resolver. The
rules snapshot owns both the standard-library location and the metadata for
finding valid occurrences. Callers handle gaps and folds before consuming a
`DateTime`.

Exact `Duration` and calendar `Period` remain distinct so every call makes its
unit of arithmetic explicit. A zone can affect a calendar operation; it cannot
change an `Instant`'s timeline identity.

## Dependencies

The module has **zero external dependencies**. It uses only the Go standard
library, including `encoding` text codecs and `encoding/json/v2` +
`encoding/json/jsontext`. The runtime loads no display locale data or remote
timezone rules.
