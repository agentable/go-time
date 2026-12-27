# Contributing to go-time

Start with the [caller examples](README.md). Trace elapsed time through
`Instant` and calendar changes through civil values. Preserve precision, zone
rules and every unresolved alternative until the caller makes a choice.

## Commands

Run from the module root with the Go version in [go.mod](go.mod). The
[Taskfile](Taskfile.yml) uses `GOWORK=off` to check this module in isolation.

[`task help`](Taskfile.yml) lists the available tasks. `task fmt:check` checks
formatting without rewriting Go files.

| Command | Purpose |
| --- | --- |
| `task check` | Build, lint and verify module dependencies without running tests |
| `task test` | Run the race-enabled suite and executable examples |
| `task lint` | Check module tidiness, formatting, vet, and golangci-lint |
| `task verify` | Run `task check` plus YAML, race and vulnerability checks |

Use `go fix ./...` or `task deps:update` only for requested source or
dependency maintenance. Both can change files.

## Working in this repository

1. Check Git status and preserve local work, including nested repositories.
   Read the relevant specification, public API, callers, tests and generators.
2. Reproduce failures at the public entry point. For implementation work,
   compare two relevant references when available and permitted.
3. Make the smallest complete change. Prefer existing helpers and the Go
   standard library. Keep the module free of external dependencies.
4. Run `task check` during development. Reserve `task verify` for the final
   changes immediately before committing, when tests are enabled. If tests
   are excluded, also skip the `test` job in [Lefthook](lefthook.yml).
   Report failures or skips.
   Keep examples and specifications aligned with observable behavior.

## Architecture

| Path | Responsibility |
| --- | --- |
| Root package (`gotime`) | Compact value types, checked arithmetic, formal parser, and native text/JSON v2 codecs |
| `natural/` | Optional multi-locale natural-language parser layered on `gotime` |
| `internal/zone/` | Local time resolution using bundled named rules or caller-supplied TZif snapshots |
| `internal/zone/gen/` | IANA catalog and Windows mapping generation from locked inputs |

Keep typed parsers consistent with `Parse`. Route local times from formal
and natural input through the same resolver. Use the locale for grammar and
an explicit date order for slash dates. Leave presentation, persistence and
scheduling to callers.

## Specification index

| Specification | Read for |
| --- | --- |
| [Overview](SPECS/00-overview.md) | Scope, ownership and dependencies |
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
  details accessible through `errors.As`. Never interpolate untrusted caller
  input into `TimeError.Message` or `TimeError.Hint`. Store raw input only
  in `TimeError.Input`.
- Keep `dt.Add(24 * Hour)` distinct from `dt.AddPeriod(Days(1))`. The latter
  returns a `LocalResolution`. Test unique, skipped and repeated local times.
- Keep value receivers immutable and assign decoded values only after
  validation. Keep `ParseResult`, `Candidate`, `LocalDateTime`, and
  `LocalResolution` internals private.
- Keep named zone lookup independent of host files and `ZONEINFO`. Use
  `LoadZoneFromTZData` for document rules and synthetic transitions.
- Regenerate catalogs via `internal/zone/gen` from locked inputs in
  `internal/zone/sources.json`, keeping IANA `zone.tab` and `zoneinfo.zip`
  versions in lockstep.

### Forbidden

- Hidden clocks, implicit system time zones and silent loss of precision.
- Private replacements for faulty dependencies, unused runtime copies of
  prose, policy-only checks and tests that repeat specification text.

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

## Agent skills

| Skill | When to use |
| --- | --- |
| [code-simplifying](.agents/skills/code-simplifying/SKILL.md) | Simplify names and control flow without changing behavior. |
| [modernizing](.agents/skills/modernizing/SKILL.md) | Use language and standard library features supported by the module's Go version. |
| [go-best-practices](.agents/skills/go-best-practices/SKILL.md) | Check Go naming, error handling, interfaces, and tests. |
| [code-review](.agents/skills/code-review/SKILL.md) | Review the diff for correctness, regressions, and missing tests. |
