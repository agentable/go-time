# Integration boundaries

go-time provides values, parsing, zone rules, arithmetic, structured errors,
and standard-library bridges. Applications own input routing, presentation,
host-local timezone discovery, authorization, persistence, and scheduler
or notification policy. Callers decide whether to request clarification or
apply a documented rule when a parse yields more than one interpretation.

## Protocol values

Validate a protocol's own grammar before translating into these values. For
example, Field owns presence, defaults, multiplicity, and lexical formats.
Its clock form requires seconds, while `ParseTime` also accepts `09:30`.
Separate absence from zero-value tests. Midnight, zero duration, and the
zero Instant can be provided values. A list of values has no interval
semantics.

| Protocol meaning | Computation boundary |
| --- | --- |
| Calendar date | Use Date without assigning a zone or midnight |
| Clock time | Use Time without converting to a duration |
| Absolute datetime | Use Instant and choose a Zone only for a civil view |
| Nonnegative binary64 seconds | Check conversion to signed nanoseconds and verify that conversion back preserves the normalized seconds |

Field seconds can round when passing through binary64 and underflow to zero.
Sub-nanosecond and very large normalized values can be valid in Field while
remaining outside exact Duration. Callers own explicit quantization and
must reject unrepresentable values when exact conversion is required.
Native Duration floating projections do not preserve every integer
nanosecond. Keep the ISO Duration string for exact native persistence.
Period has no implicit exact seconds projection.

## Storage precision

The wire domain permits years `0000..9999` and nine fractional digits.
Standard JavaScript Date offers a millisecond projection. Store the original
ISO string when greater precision is required. Unix nanosecond conversion
has an independent range and can overflow for an otherwise valid Instant.

For PostgreSQL date and timestamp values, validate the supported driver
mapping, including astronomical year zero where needed. Reject writes and
comparison thresholds when nonzero digits beyond microseconds prevent exact
translation. For SQLite, explicitly encode the text or use a checked
integer representation. Use fixed-width nanosecond UTC text with bytewise
ordering when an index must order all stored instants. Canonical wire
strings trim fractional zeros and are unsuitable for that bytewise index.
Verify product storage and comparison behavior with round-trip and
boundary tests using the actual driver and schema.
