# go-time

Zero-dependency Go time values, parsing, and checked arithmetic for
`github.com/agentable/go-time`. Use the README for caller examples and the
specifications for public contracts.

## Commands

Run these from the repository root with Go 1.27.5.

| Command | Purpose |
| --- | --- |
| `task deps:update` | Update and tidy module dependencies |
| `go fix ./...` | Apply fixes supported by the current Go toolchain |
| `task test` | Run the race-enabled suite and executable examples |
| `task lint` | Check module tidiness, formatting, vet, and golangci-lint |
| `task verify` | Run dependency, lint, YAML, race, and vulnerability checks |

## Working in this repository

Trace elapsed arithmetic in instants and calendar arithmetic in civil values.
Preserve the original precision, the supplied zone rules, and any unresolved
alternatives at the API boundary.

1. Read the owning specification and inspect the public entry point, callers,
   tests, and generators before editing. Reproduce bugs at the nearest public
   entry point and start with a small end-to-end change.
2. For implementation work, consult two relevant references when available.
   Use their terminology and comparable behavior to test local design choices.
3. Prefer standard-library behavior and existing helpers. Preserve exact
   arithmetic, explicit context, zero external dependencies, and typed errors.
   Keep edits scoped and preserve local changes in nested repositories.
4. Verify observable behavior with the focused suite and `task verify`.
   Report failed and skipped checks and reconcile any drift between code,
   contracts, and examples.

## Architecture

| Path | Responsibility |
| --- | --- |
| Root package (`gotime`) | Compact value types, checked arithmetic, formal parser, and native text/JSON v2 codecs |
| `natural/` | Optional multi-locale natural-language parser layered on `gotime` |
| `internal/zone/` | Bundled TZif data, process-cached immutable snapshots, and O(1) civil-time resolution |
| `internal/zone/gen/` | Unified locked generator for IANA catalog, Windows mapping, and provenance verification |

Keep calendar periods and elapsed durations in separate types. Keep display,
persistence, and scheduling policy in callers. A single parser drives both
diagnostic and typed results. A single civil-time resolver handles both formal
and natural input.

## Specification index

| Specification | Read for |
| --- | --- |
| [Overview](SPECS/00-overview.md) | Scope, ownership, and verification |
| [Domain model](SPECS/10-domain-model.md) | Value identities, zero values, and wire formats |
| [Parsing](SPECS/20-parsing.md) | Input domains, context, and ambiguity |
| [Formatting](SPECS/30-formatting.md) | Bridges to standard-library and caller formatters |
| [Computation](SPECS/40-computation.md) | Checked arithmetic, comparisons, and interval algebra |
| [Time zones](SPECS/50-timezone.md) | Loaders, rule snapshots, and DST resolution |
| [Errors](SPECS/60-errors.md) | Sentinel identity, hints, and decoding errors |
| [API surface](SPECS/70-api-surface.md) | Entry points, ownership, and concurrency |
| [Integration](SPECS/80-integration.md) | Consumer scope and precision boundaries |

## Coding constraints

- Keep the module zero-dependency (Go standard library only).
- Return stable error identities through `errors.Is` and keep structured
  details accessible through `errors.As`. Never interpolate untrusted caller
  input into `TimeError.Message` or `TimeError.Hint`; raw input belongs solely
  in `TimeError.Input`.
- For time arithmetic, write the distinct operation directly. Use
  `dt.Add(24 * Hour)` for elapsed time and `dt.AddPeriod(Days(1))` for a
  calendar date change.
- Keep value receivers immutable and assign decoded values only after
  validation. Keep `ParseResult`, `Candidate`, `LocalDateTime`, and
  `LocalResolution` internals private.
- Regenerate catalogs via `internal/zone/gen` from locked inputs in
  `internal/zone/sources.json`, keeping IANA `zone.tab` and `zoneinfo.zip`
  versions in lockstep.

### Forbidden

- Introduce external runtime dependencies, hidden clocks or process-local
  timezone defaults, implicit lossy conversions, display formatters, or
  scheduling policy.
- Reimplement a dependency to work around a defect, encode prose as unused
  runtime data, add policy-only gates, or add tests that only mirror specs.

## Dependency issue reporting

Record any toolchain or stdlib defect (name, version, trigger, expected and
observed results, error output, and suggested workaround) in a local untracked
note under `reports/<dependency-name>.md` (`reports/*` is gitignored). Continue
work that is independent of the defect.

## References

| Reference | Relevant evidence |
| --- | --- |
| [Time](.references/time-rs/) | Value semantics, units, and checked arithmetic |
| [date-fns](.references/date-fns/) | Calendar arithmetic and format boundaries |
| [Day.js](.references/dayjs/) | Parse and timezone input conventions |
| [Moment Timezone](.references/moment-timezone/) | Named zones and offset changes |
| [Pendulum](.references/pendulum/) | Civil time and DST boundaries |

## Skills

| Skill | Use when |
| --- | --- |
| [agent-md-writing](.agents/skills/agent-md-writing/SKILL.md) | Updating this guide |
| [readme-writing](.agents/skills/readme-writing/SKILL.md) | Updating caller-facing examples |
| [spec-writing](.agents/skills/spec-writing/SKILL.md) | Changing contract and design documentation |
