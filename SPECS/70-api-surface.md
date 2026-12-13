# API surface

Callers use the root `gotime` package. Use a typed parser for a known value
and the diagnostic parser when the input domain is open. Inspect parse
status before using a comma-ok value accessor. Select a civil-time
occurrence before using it as an appointment or timeline endpoint.

| Operation | Entry points | Caller obligation |
| --- | --- | --- |
| Read the current time | `Now`, `NowIn`, `TodayIn` | Choose a zone for a civil view |
| Make civil values | `NewDate`, `NewTime`, `NewTimeNanos`, `NewLocalDateTime`, `NewDateTime` | Supply a complete civil date and a deliberate zone when needed |
| Project an existing timestamp | `InstantFromTime`, `DateTimeFromTime`, `DateFromTime`, `TimeFromTime`, `Instant.In`, `DateTime.In` | Handle checked conversion where the civil domain can overflow |
| Check JSON representability | `Instant.ValidateWire` | Use when a caller needs to accept or reject an instant without encoding it |
| Convert epoch units | `UnixSeconds`, `UnixMillis`, `UnixNanos`, `Instant.UnixNano`, `Instant.UnixMilli` | Check scalar range failures |
| Read input | `Parse`, `ParseInstant`, `ParseDateTime`, `ParseLocalDateTime`, `ParseDate`, `ParseTime`, `ParseDuration`, `ParsePeriod`, `ParseInterval` | Set explicit context and handle the applicable result states |
| Resolve a local time | `LocalDateTime.Resolve`, `LocalResolution.Only` | Decide how to handle a fold or a gap |
| Construct duration, period, and interval | `Nanosecond` through `Hour`, `NewPeriod`, `Years`, `Months`, `Days`, `NewInterval`, `NewIntervalStartingAt`, `NewIntervalEndingAt` | Preserve exact or calendar units and handle endpoint errors |
| Read zone data | `LoadZone`, `LoadZoneFromTZData`, `ResolveZone`, `Zones`, `ZoneCatalogVersion` | Preserve custom source data when serializing |
| Hand off native values | `Std`, `StdRange`, `Zone.Location`, `Duration.Decompose` | Apply the receiving API's display and protocol policy |

## Construction and failure

Civil constructors and checked projections reject invalid dates and clocks
and require local years `0000..9999`. `NewDateTime` requires a unique civil
occurrence. `DateTimeFromTime` starts from an existing timeline point and
preserves that point in the requested zone. `Instant.In` and `DateTime.In`
validate the civil year after projection and match `ErrOverflow` on failure.

`Instant.ValidateWire()` applies the same checks as `Instant.MarshalJSON`.
It returns `nil` for an encodable instant, including the zero value. A UTC
year outside `0000..9999` matches `ErrOverflow`. With a valid year, a
nanosecond field outside `0..999999999` matches `ErrInvalidFormat`.

`UnixSeconds` checks the representable runtime range of `time.Time`. Millisecond
and nanosecond constructors accept all `int64` inputs. `UnixNano` and
`UnixMilli` check output range independently of each other and the JSON year
range. Millisecond output follows standard-library truncation.

`LocalResolution.Only` returns the single candidate for `LocalResolved`.
It reports the gap or fold for the corresponding states. Publicly
constructed zero, unknown, or contradictory states report a typed error.
`LocalResolved` with a candidate count other than one matches
`ErrInvalidTime`. Invalid local dates match `ErrInvalidDate`.

`MustLoadZone` is the only panicking public constructor and is intended for
constant identifiers. Callers can use the ordinary loader for variable input.

## Ownership

Value methods leave their receivers intact. A pointer JSON decoder requires
exclusive access and replaces the target only after successful validation.
Each parse call uses an independent option configuration.

`ParseResult.Warnings`, `ParseResult.Candidates`, and
`LocalResolution.Candidates` are slices owned by the caller. A result copy
aliases the backing arrays and the `ParseResult.Error` pointer. Coordinate
access or clone data before changing a published result, including nested
candidate slices and any error being edited. `Zones()` returns a sorted copy.
Treat the predefined `UTC` variable as read-only.

The [domain model](10-domain-model.md) owns concrete bidirectional JSON.
[Parsing](20-parsing.md) and [errors](60-errors.md) own diagnostic output.
