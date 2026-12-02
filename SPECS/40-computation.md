# Computation

Use Duration to add signed elapsed nanoseconds and Period to move a calendar
date. These operations use different types and entry points. An exact
24-hour step and the same local clock reading on the following calendar
day can land at different instants across a DST transition.

## Exact arithmetic

`Instant.Add` checks the runtime `time.Time` range. `DateTime.Add` also checks
the civil year in the held zone. Both return a zero result and
`ErrOverflow` when the exact result cannot be represented. Zero duration
has identity semantics. The endpoints of the duration range remain valid
when the result fits.

`Instant.Sub`, `DateTime.Sub`, and `Interval.Length` return elapsed duration
or `ErrOverflow`. Long intervals retain their endpoints even when the
length overflows. `Duration.Abs()` follows stdlib saturation of
`MinInt64` to `MaxInt64`.

## Calendar arithmetic

`Date.Add` and `DateTime.AddPeriod` clamp the day to the destination month's
last day when applying months or years. For example, adding one month to
January 31 yields February 28 in a nonleap year. An invalid Date matches
`ErrInvalidDate`. Arithmetic beyond the civil year range matches
`ErrOverflow`.

`DateTime.AddPeriod` preserves local clock fields and resolves the resulting
civil value using the original zone. The result carries gap or fold state
when applicable. `Date.DaysUntil` returns a signed count of calendar-day
boundaries and validates both dates. Calendar decompositions and balancing
between years, months, and days belong to callers.

`Period.Add`, `Sub`, `Negate`, and `Abs` check each signed `int32` component.
Period text preserves the full signed component domain.

## Ordering and intervals

`Compare` returns -1, 0, or 1. Instant and DateTime order by timeline point,
Date by calendar day, and Time by local clock fields. Use standard-library
selection helpers with these comparators.

| Operation | Contract |
| --- | --- |
| Construction | Start is inclusive and end is exclusive. Equality is a valid empty interval. End before start matches `ErrIntervalReversed`. |
| Length construction and expansion | Duration inputs must be nonnegative. Checked endpoint overflow propagates. |
| Contains and overlap | Empty intervals contain no time. Touching endpoints do not overlap. |
| Adjacency and intersection | Adjacency compares an end against the other start. Intersection returns a nonempty overlap and `true` when one exists. |
| Union | A gap matches `ErrIntervalsDisjoint`. An empty anchor inside or at a boundary can join the other interval. Two empty intervals join only at identical anchors. |
| Shift and bridges | `Shift` moves both endpoints by the exact signed duration. `StdRange` returns the UTC standard-library endpoints. |

Interval owns no iteration cadence. The [formatting contract](30-formatting.md)
owns output projection.

## Verification

The date and calendar tests cover month-end and leap transitions.
DateTime, Instant, and Interval tests exercise DST behavior and exact
overflow. Interval tests cover empty, adjacent, and disjoint ranges.
