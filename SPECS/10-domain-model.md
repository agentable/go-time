# Domain model

## Value and wire identity

A concrete value carries its own semantics. Zero-value validity and runtime
range are independent of the wire grammar. Use [API surface](70-api-surface.md)
for construction and [computation](40-computation.md) for arithmetic.

| Value | Authority and use | JSON |
| --- | --- | --- |
| Instant | One UTC timeline point with nanosecond precision. Runtime range follows `time.Time`, with separate checked epoch projections. | UTC RFC 3339 string |
| DateTime | An Instant projected with a held Zone. The instant owns ordering and equality. The zone owns the local date and clock view. | Object with canonical UTC `instant` and named `zone` |
| LocalDateTime | A calendar date and a clock reading awaiting resolution against a Zone. | `"YYYY-MM-DDTHH:MM:SS[.fraction]"` |
| Date | A Gregorian calendar day. Year is in `0000..9999`. Calendar queries validate the components they consume. | `"YYYY-MM-DD"` |
| Time | A local clock reading in nanosecond precision. A date and zone are needed to derive a timeline point. | `"HH:MM:SS[.fraction]"` |
| Duration | Exact elapsed time as signed `int64` nanoseconds. Fractional unit projections follow the standard library. | ISO time-duration string, for example `"PT1H30M"` |
| Period | A calendar offset with signed `int32` years, months, and days. It has component signs. Overall direction requires a reference date. | Package-defined lossless text, including mixed signs such as `"P+1Y-2M+3D"` |
| Interval | A half-open UTC range with two Instant endpoints. A zero-length range is valid. | Object with `start` and `end` Instant strings |
| Zone | A label, source kind, and immutable snapshot of the loaded rule bytes. | A named Zone string, for example `"Asia/Tokyo"` |

A Date's `Weekday`, `ISOWeek`, and `YearDay` require a valid complete day.
`DaysInMonth` validates only year and month. `IsLeapYear` is a total
Gregorian year query, including year zero. Invalid full-date queries use
`ErrInvalidDate`.

## Zero values

| Value | Meaning and behavior |
| --- | --- |
| `Instant{}`, `DateTime{}` | Go's zero instant in UTC, encodable as year 0001. Checked conversions still enforce their target ranges. |
| `LocalDateTime{}`, `Date{}` | Invalid date components. Marshal and full-date operations match `ErrInvalidDate`. Zero local resolution produces `LocalInvalid`. |
| `Time{}` | Valid midnight, encodes as `"00:00:00"` |
| `Duration(0)` | Zero elapsed time, encodes as `"PT0S"` |
| `Period{}` | No calendar shift, encodes as `"P0D"` |
| `Interval{}` | Empty range at the zero instant, encodes equal endpoints |
| `Zone{}` | UTC semantics, encodes as `"UTC"`. `IsZero` describes the representation. |
| `LocalResolution{}` | Missing resolution state. `Only` returns `ErrInvalidTime`. |

## Wire invariants

- An Instant and both Interval endpoints accept
  `YYYY-MM-DDTHH:MM:SS[.fraction](Z|±HH:MM)`. Digits have fixed component
  widths, uppercase separators, and a one- to nine-digit decimal-point
  fraction. The offset hours and minutes are bounded to `00..23` and
  `00..59`. The normalized UTC year must be in `0000..9999`.
  On marshal the instant uses `Z` and removes fractional trailing zeros.
- DateTime requires the exact canonical UTC spelling of its `instant`.
  Unmarshal decodes that instant and applies the named zone. Explicit TZif
  rules require a caller-managed persistence strategy. Zone and DateTime
  JSON reject custom snapshots with `ErrInvalidZone`.
- Time and LocalDateTime require seconds. They use the same strict fractional
  grammar as Instant. A date is attached with a literal `T` in LocalDateTime.
  Calendar and clock components must be valid. Leap seconds are outside the
  clock domain.
- Duration uses ISO clock-only components with decimal seconds for
  sub-second precision. Period preserves its individual signed calendar
  components. Both reject values outside their domains.
- Required object names and their meanings are stable. Decode rejects unknown
  fields, wrong types, missing fields, and invalid identities. A failed decode
  leaves the destination intact. Re-encoding a package-generated payload
  after decode preserves its bytes. The owning type determines the precise
  failure category described in [errors](60-errors.md).

`wire_json_test.go` and the concrete JSON suites cover type and field
validation, precision rejection, UTC normalization, and stable round trips.
