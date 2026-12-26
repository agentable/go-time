# API surface

Import `github.com/agentable/go-time` as `gotime` for formal values, parsing,
time zone snapshots and checked arithmetic. Add
`github.com/agentable/go-time/natural` for natural-language input.

| Operation | Entry points | Caller obligation |
| --- | --- | --- |
| Read current time | `Now`, `NowIn`, `TodayIn` | Supply an explicit `Zone` for civil dates |
| Construct civil values | `NewDate`, `NewTime`, `NewTimeNanos`, `NewLocalDateTime`, `NewDateTime` | Supply valid components and a deliberate `Zone` when resolving |
| Bridge stdlib `time` | `InstantFromStd`, `DateTimeFromStd`, `DateFromStd`, `TimeFromStd`, `Instant.In`, `DateTime.In`, `Std`, `StdRange`, `Zone.Location` | Handle `ErrOverflow` where civil year `0000..9999` can overflow |
| Convert Unix epochs | `Unix`, `UnixMilli`, `UnixNano`, `Instant.Unix`, `Instant.UnixMilli`, `Instant.UnixNano` | Handle `ErrOverflow` on checked conversions |
| Parse formal input | `Parse`, `ParseInstant`, `ParseDateTime(s, zone)`, `ParseLocalDateTime`, `ParseDate(s, opts...)`, `ParseTime`, `ParseDuration`, `ParsePeriod`, `ParseInterval(s, opts...)` | Handle status/errors; pass `WithZone` / `WithDateOrder` where applicable |
| Parse natural input | `natural.SupportsLocale`, `natural.Parse` | Supply a BCP-47 locale for grammar. Use `natural.WithDateOrder` for a known slash-date order. Relative dates and date-times require `WithZone` and `WithReference` from `natural`. |
| Parse a date or date-time | `natural.ParseDate`, `natural.ParseDateTime` | Supply text, locale, `Zone` and reference `Instant`. |
| Parse a span | `natural.ParseDuration`, `natural.ParsePeriod` | Supply text and locale. |
| Resolve local time | `LocalDateTime.Resolve`, `LocalResolution.{Status,Zone,Local,Candidates,Only,Earliest,Latest}` | Choose explicit policy for DST gaps and folds |
| Durations, periods, intervals | `Nanosecond`..`Hour`, `Years`, `Months`, `Days`, `Period{...}`, `NewInterval`, `NewIntervalStartingAt`, `NewIntervalEndingAt` | Keep elapsed `Duration` and calendar `Period` distinct |
| Measure distance | `Date.DaysUntil`, `Instant.Sub`, `DateTime.Sub`, `Duration.Abs` | Choose calendar days or elapsed time. Handle `ErrOverflow` for subtraction and duration magnitude. |
| Load zones | `UTC()`, `LoadZone`, `LoadZoneFromTZData`, `MustLoadZone`, `ResolveZone`, `Zones`, `ZoneCatalogVersion` | Retain custom TZif source bytes separately if persisting |
| Construct parse results | `NewCandidate`, `NewResolvedResult`, `NewAmbiguousResult`, `NewInvalidResult` | Supply concrete `Value` and homogeneous candidates |

## Construction and projection rules

- Civil constructors require years `0000..9999` and valid calendar/clock fields.
- `DateTime.Date()` and `DateTime.Time()` project the instant through the held
  `Zone`.
- `Unix(s)` checks `time.Time`'s runtime range; `UnixMilli` and `UnixNano` are
  total for all `int64` inputs. `Instant.Unix`, `UnixMilli`, and `UnixNano`
  check their respective `int64` ranges independently of the wire year range.
- `LocalResolution.Only`, `Earliest`, and `Latest` handle unique and folded
  occurrences without allocation; `Candidates()` returns a cloned slice. Zero
  `LocalResolution{}` returns `ErrInvalidTime`.
- `MustLoadZone` is the sole panicking public API.

## Ownership and concurrency

- Value-receiver methods leave the receiver unchanged. A caller that writes
  the exported fields of a `Period` needs exclusive access to that variable.
- All slice-returning accessors (`Zones()`, `ParseResult.Warnings()`,
  `ParseResult.Candidates()`, `Candidate.Warnings()`,
  `LocalResolution.Candidates()`) return fresh caller-owned copies so concurrent
  reads and caller mutations never alias internal state.
- Pointer decoders (`UnmarshalText`, `UnmarshalJSONFrom`) require caller-owned
  exclusive access and assign only after full validation.
- Each bundled name initializes its immutable snapshot once, safely across
  concurrent lookups.
