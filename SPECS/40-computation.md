# Computation

Use `Duration` to add signed elapsed nanoseconds and `Period` to move a
calendar date. These operations use distinct types and entry points: an exact
24-hour step (`24 * Hour`) and a calendar day step (`Days(1)`) can land at
different instants across a DST transition.

## Exact arithmetic

`Instant.Add` checks the full `int64` second range matching `time.Time`.
`DateTime.Add` also checks that the projected civil year in the held zone stays
within `0000..9999`. Both return a zero value and `ErrOverflow` on overflow.

`Instant.Sub`, `DateTime.Sub`, and `Interval.Length` return exact elapsed
`Duration` or `ErrOverflow`. Long intervals retain their endpoints even when
their length exceeds `Duration`. `Duration.Abs()` matches stdlib saturation of
`math.MinInt64` to `math.MaxInt64`.

## Calendar arithmetic

`Date.Add` and `DateTime.AddPeriod` apply years and months with end-of-month
clamping (e.g., January 31 + 1 month → February 28 in a non-leap year) before
adding calendar days. Arithmetic leaving years `0000..9999` returns
`ErrOverflow`.

`DateTime.AddPeriod` preserves wall-clock `Time()` and resolves the target
`LocalDateTime` in the original zone, returning a `LocalResolution` whose gap
or fold state remains explicit.

`Date.DaysUntil(other)` is total and error-free, returning the signed number of
calendar-day boundaries from `d` to `other`. Calendar queries (`Weekday`,
`YearDay`, `ISOWeek`, `DaysInMonth`, `IsLeapYear`) are total O(1) integer
operations.

`Period.Add`, `Sub`, `Negate`, and `Abs` check each signed `int32` component
and return `ErrOverflow` on overflow.

## Ordering and intervals

`Compare` returns `-1`, `0`, or `1`: `Instant` and `DateTime` order by timeline
point, `Date` by calendar day, `Time` by local clock reading, and
`LocalDateTime` lexicographically by `Date` then `Time`.

| Operation | Contract |
| --- | --- |
| Construction (`NewInterval`, `NewIntervalStartingAt`, `NewIntervalEndingAt`) | Half-open `[start, end)`. Equal endpoints form a valid empty interval. `end < start` returns `ErrIntervalReversed`; negative lengths return `ErrInvalidDuration`; endpoint overflow propagates `ErrOverflow`. |
| `IsEmpty`, `Equal` | `IsEmpty` tests `[t, t)` without overflowing on long intervals; `Equal` compares endpoints. |
| `Contains`, `Overlaps` | Empty intervals contain no instant; touching `[a, b)` and `[b, c)` do not overlap. |
| `Adjacent`, `Intersect` | `Adjacent` checks `iv.end == other.start` or vice versa. `Intersect` returns the non-empty overlap and `true`, or `(Interval{}, false)`. |
| `Union` | Overlapping, adjacent, or contained empty intervals combine into `[min(start), max(end))`. A gap returns `ErrIntervalsDisjoint`. |
| `Shift`, `StdRange` | `Shift(d)` shifts both endpoints by exact signed `d` with overflow checks. `StdRange` bridges both UTC endpoints to `time.Time`. |

Interval owns no iteration cadence; output projection belongs to
[formatting](30-formatting.md).
