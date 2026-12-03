# go-time

Go time values, parsing, and checked arithmetic for `github.com/agentable/go-time`.
Use the README for caller examples and the specifications for public contracts.

## Commands

Run these from the repository root with Go 1.27.4.

| Command | Purpose |
| --- | --- |
| `task deps:update` | Update and tidy module dependencies |
| `go fix ./...` | Apply fixes supported by the current Go toolchain |
| `task test` | Run the race-enabled suite and executable examples |
| `task lint` | Check module tidiness, formatting, vet, and golangci-lint |
| `task verify` | Run dependency, lint, YAML, race, and vulnerability checks |

## Working in this repository

Trace elapsed arithmetic in instants and calendar arithmetic in civil values. Preserve the original precision, the supplied zone rules and any unresolved alternatives at the API boundary.

1. Read the owning specification and inspect the public entry point, callers,
   tests, and generators before editing. Reproduce bugs at the nearest public
   entry point and start with a small end-to-end change.
2. For implementation work, consult two relevant references when available.
   Use their terminology and comparable behavior to test local design choices.
3. Prefer standard-library behavior and existing helpers. Preserve exact
   arithmetic, explicit context, and typed errors. Keep edits scoped and
   preserve local changes in nested repositories.
4. Verify observable behavior with the focused suite and `task verify`.
   Report failed and skipped checks and reconcile any drift between code,
   contracts, and examples.

## Architecture

| Path | Responsibility |
| --- | --- |
| Root package | Value types, arithmetic, parser, and JSON codecs |
| `internal/natural/` | Controlled input grammars that produce civil components |
| `internal/zone/` | Bundled TZif data, immutable snapshots, and civil-time resolution |
| `internal/zone/geniana/`, `internal/zone/genwindows/` | Generated IANA catalog and Windows name mapping |
| `internal/zone/genlock/` | Provenance checks for generator inputs |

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

- Return stable error identities through `errors.Is` and keep structured
  details accessible through `errors.As`. Preserve causes and report actionable
  hints.
- For time arithmetic, write the distinct operation directly. Use
  `dt.Add(24 * Hour)` for elapsed time and `dt.AddPeriod(Days(1))` for a
  calendar date change.
- Keep value receivers immutable and assign decoded values only after
  validation. Keep `ParseResult` discriminators private.
- Regenerate catalogs from the locked inputs. Keep compiled artifacts and
  fixture test data with their generators.

### Forbidden

- Introduce hidden clocks or process-local timezone defaults, implicit lossy
  conversions, display formatters, or scheduling policy.
- Reimplement a dependency to work around a defect, encode prose as unused
  runtime data, add policy-only gates, or add tests that only mirror specs.

## Dependency issue reporting

Record the dependency name and version, trigger, expected and observed results,
error output, and any suggested workaround in `reports/<dependency-name>.md`.
Continue work that is independent of the defect.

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
