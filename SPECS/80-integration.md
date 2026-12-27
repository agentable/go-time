# Integration boundaries

`go-time` provides compact values, parsing, named timezone rule snapshots,
checked arithmetic, structured errors, and standard-library bridges.
Applications own input routing, presentation, host-local timezone discovery,
authorization, persistence, and scheduling or notification policy. Callers
decide how to handle ambiguous parses, DST gaps, and DST folds.

## External protocol translation

Validate a wire or schema protocol's own presence, default, multiplicity, and
lexical grammar before translating into `go-time` values:

- Keep presence distinct from zero values: midnight (`00:00:00`), zero duration
  (`PT0S`), `0001-01-01`, and the zero `Instant` can all be deliberate values.
- Formal `ParseTime` accepts human shorthand (`09:30`), while strict wire
  decoding (`Time.UnmarshalText`) requires `HH:MM:SS[.fraction]`.

| Semantic concept | Computation boundary |
| --- | --- |
| Calendar date | Use `Date` without assigning a zone or midnight |
| Clock time | Use `Time` without converting to a `Duration` |
| Absolute timestamp | Use `Instant`; attach a `Zone` only for a civil view |
| Floating-point seconds | Quantize explicitly, check signed `int64` nanosecond bounds, and reject unrepresentable values when exactness is required |

`Duration` floating-point projections (`Seconds`, `Minutes`, `Hours`) follow
`time.Duration` and cannot represent every `int64` nanosecond exactly; persist
the canonical ISO 8601 text (`AppendText` / `String`) or `Nanoseconds()` when
exactness matters. `Period` has no implicit seconds conversion.

## Calendar events and weather observations

In `America/New_York`, use `LocalDateTime.Resolve` for a calendar entry.
For an observation with an explicit offset, use `ParseInstant` and
`Instant.In` or project a Go timestamp with `DateTimeFromStd`.

| Local calendar input | Weather timestamp | Result in New York |
| --- | --- | --- |
| `2026-11-01T01:30:00`, first choice | `2026-11-01T01:30:00-04:00` | 01:30 at 05:30 UTC |
| `2026-11-01T01:30:00`, second choice | `2026-11-01T01:30:00-05:00` | 01:30 at 06:30 UTC |
| `2026-03-08T02:30:00`, no choice | `2026-03-08T02:30:00-05:00` | Only the observation has an instant. It projects to 03:30 at 07:30 UTC. |

Store the chosen instant and zone together as [`DateTime` JSON](10-domain-model.md#wire-invariants).
The [round-trip test](../datetime_json_test.go) distinguishes both occurrences.
After a [rule update](50-timezone.md#zone-identity-and-sources), resolve future
events tied to a local clock again and check for new gaps or overlaps.
Keep recorded instants and fixed deadlines unchanged. To display an observation
under the new rules, project its stored instant into the updated zone.

## Storage precision

The wire domain permits years `0000..9999` and up to nine fractional-second
digits. Downstream runtimes with coarser precision (such as millisecond-only
environments) should retain the canonical ISO string when nanosecond fidelity
is required. Checked Unix epoch projections (`Instant.Unix`, `UnixMilli`,
`UnixNano`) enforce their own `int64` ranges independently of the wire year
range.

For SQL databases:

- Verify driver support for year `0000` and sub-microsecond precision before
  mapping `Date` or `Instant` to native database types; reject values with
  nonzero nanoseconds below the database's precision when exact round-trip is
  required.
- When storing UTC instants as bytewise-sortable text in SQLite or key-value
  stores, emit a fixed-width nanosecond format rather than trimmed canonical
  wire text.
