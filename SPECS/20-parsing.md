# Parsing

## Overview

Parsing converts formal time strings (root package `gotime`) and optional
multi-locale natural-language expressions (subpackage `gotime/natural`) into
typed value objects. Determinism wins: formal ISO 8601 / RFC 3339 formats are
always tried first.

There are two entry layers in `gotime`:

- **Typed parsers**: `ParseInstant`, `ParseDateTime`, `ParseLocalDateTime`,
  `ParseDate`, `ParseTime`, `ParseDuration`, `ParsePeriod`, `ParseInterval`.
  Each returns `(T, error)` and accepts only the context/options applicable to `T`.
- **Diagnostic parser**: `Parse(input string, opts ...Option) ParseResult`.
  Never returns a Go `error`; semantic states (`StatusResolved`,
  `StatusAmbiguous`, `StatusInvalid`) live on the immutable `ParseResult`.

## Supported formal inputs

| Input | Example | Result kind |
| --- | --- | --- |
| RFC 3339 / ISO offset datetime | `2026-03-27T13:00:00+09:00`, `2026-03-27t04:00:00z` | `KindInstant` |
| ISO local datetime | `2026-03-27T13:00:00` | `KindLocalDateTime`, or `KindDateTime` with `WithZone` |
| Compact datetime | `20260327T130000`, `20260327T130000+0900` | `KindLocalDateTime` without offset, `KindInstant` with offset |
| ISO calendar / compact / ordinal / week date | `2026-03-27`, `20260327`, `2026-086`, `2026-W13-5` | `KindDate` |
| Incomplete year-month or ISO week | `2026-03`, `2026-W13` | `StatusInvalid` (`ErrInvalidDate`) with hint |
| Slash date | `04/05/2026` | `KindDate` or `StatusAmbiguous` (controlled by `DateOrder`) |
| 24h / 12h clock time | `15:00`, `08:30:45.123`, `3:30 PM` | `KindTime` |
| ISO clock duration | `PT1H30M`, `-PT30M`, `PT0S` | `KindDuration` |
| Calendar period | `P1Y3M`, `P2W`, `P+1Y-2M+3D` | `KindPeriod` |
| ISO interval | `2026-03-27T00:00:00Z/2026-03-28T00:00:00Z`, `2026-03-27T09:00:00Z/PT9H` | `KindInterval` |

- Years `0000..9999` are accepted; `0000` is a real year.
- Minute-precision datetimes default seconds to zero; fractional seconds require
  explicit seconds. Offsets accept `Z`, `z`, `±HH:MM`, or `±HHMM`; hour-only
  `±HH` is rejected with `ErrInvalidZone`.
- `P{date-only}` routes to `Period` and `PT{time-only}` routes to `Duration`.
  Mixed date+time spans (e.g. `P1DT2H`) and empty `T` separators (`P1DT`)
  return `ErrInvalidFormat`.
- `Period` supports per-component signs (`P+1Y-2M+3D`), but rejects combining a
  leading sign with component signs (`-P-1Y`).
- Diagnostic `Parse` truncates fractional seconds beyond 9 digits with
  `WarnTruncatedPrecision`; typed parsers reject truncated precision with
  `ErrInvalidFormat`.

## Options (value type)

`Option` is an immutable, zero-allocation value struct; `Option{}` is a no-op:

```go
type DateOrder uint8

const (
    DateOrderStrict DateOrder = iota // infer when unique, else StatusAmbiguous
    DateOrderMonthFirst              // MM/DD/YYYY
    DateOrderDayFirst                // DD/MM/YYYY
)

func WithZone(zone Zone) Option
func WithDateOrder(order DateOrder) Option
```

- `WithZone(Zone{})` explicitly selects UTC. Omitting `WithZone` leaves formal
  local datetimes as `KindLocalDateTime`.
- Typed signatures require or restrict options at compile time:
  - `ParseInstant(s)`, `ParseLocalDateTime(s)`, `ParseTime(s)`,
    `ParseDuration(s)`, `ParsePeriod(s)` take no options.
  - `ParseDateTime(s, zone)` requires `zone`.
  - `ParseDate(s, opts...)` accepts `WithDateOrder`.
  - `ParseInterval(s, opts...)` accepts `WithZone`.

## ParseResult, Candidate, and Value

`ParseResult` (≤ 144 B) and `Candidate` (≤ 96 B) are compact, flat, immutable
value types with all fields unexported:

- `Value` is a sealed interface (`Instant`, `DateTime`, `LocalDateTime`, `Date`,
  `Time`, `Duration`, `Period`, `Interval`) enabling exhaustive type switches on
  `r.Value()` and `c.Value()`.
- Zero-allocation comma-ok accessors (`Instant()`, `DateTime()`,
  `LocalDateTime()`, `Date()`, `Time()`, `Duration()`, `Period()`, `Interval()`)
  return `(zero, false)` unless `Status() == StatusResolved` and `Kind()` matches.
- `Warnings()` and `Candidates()` return fresh caller-owned copies.
- `ParseResult` has no JSON codec; serialize concrete values directly.
- Minimal invariant-enforcing constructors (`NewCandidate`, `NewResolvedResult`,
  `NewAmbiguousResult`, `NewInvalidResult`) allow companion packages such as
  `gotime/natural` to produce valid `ParseResult` values.

## Ambiguity and intervals

- **Slash dates**: With `DateOrderStrict`, zero valid calendar interpretations
  return `ErrInvalidDate`, one resolves cleanly, and two distinct valid dates
  return `StatusAmbiguous` (`ErrAmbiguousDate` in typed `ParseDate`) with two
  `Candidate` values carrying `WarnInferredCalendar`.
- **DST resolution**: Local datetimes with `WithZone` use `LocalDateTime.Resolve`.
  Gaps return `StatusInvalid` (`ErrNonexistentTime`); folds return
  `StatusAmbiguous` (`ErrDuplicateTime` in typed parsers) with chronological
  `DateTime` candidates carrying `WarnDuplicateTime`.
- **Intervals**: Endpoints must resolve to `Instant` or `DateTime` (never bare
  dates or natural text). Both endpoints are validated before ambiguity; the
  first error in input order wins and carries the complete interval as `Input`.
  Ambiguous endpoints produce the chronological, deduplicated set of non-reversed
  `Interval` candidates (`0` valid → `ErrIntervalReversed`, `1` → `StatusResolved`,
  `2+` → `StatusAmbiguous` / `ErrDuplicateTime`).

## Optional natural-language subpackage (`github.com/agentable/go-time/natural`)

Callers that do not need natural language never import or compile `natural/`.

```go
func SupportsLocale(locale string) bool
func Parse(input, locale string, opts ...Option) gotime.ParseResult
func ParseDateTime(input, locale string, zone gotime.Zone, ref gotime.Instant) (gotime.DateTime, error)
func ParseDate(input, locale string, zone gotime.Zone, ref gotime.Instant) (gotime.Date, error)
func ParseDuration(input, locale string) (gotime.Duration, error)
func ParsePeriod(input, locale string) (gotime.Period, error)
```

Options (`natural.Option` value struct): `WithZone`, `WithReference`, `WithDateOrder`.

- **Locales (zero external dependencies)**: ASCII case-insensitive BCP-47
  matching for `ar`, `en`, `hi`, `ja`, `ko`, `fr`, `de`, `es`, `pt`, `ru`,
  `zh-Hans`, and `zh-Hant` (bare `zh` without script is unsupported). For slash
  dates, `en-US` implies month-first and `en-GB`/`en-AU` imply day-first unless
  overridden by `WithDateOrder`.
- **Formal-first**: `natural.Parse` runs `gotime.Parse` first and falls back to
  the controlled grammar only when formal parsing reports `ErrInvalidFormat` on
  non-empty input.
- **Explicit context**: Relative date/datetime phrases (`tomorrow`, `明天下午三点半`)
  require both `WithReference` (else `ErrInvalidFormat`) and `WithZone` (else
  `ErrInvalidZone`). The reference instant is projected into `zone` to obtain the
  reference civil date; natural datetimes resolve through `LocalDateTime.Resolve`
  just like formal input. Relative durations (`in 2 hours`) and periods
  (`in 3 days`, `3天后`) require neither option.
- **Grammar rules**: Day/week/month/year units always produce `Period`;
  second/minute/hour units produce `Duration`. CJK weeks follow Monday–Sunday
  calendar weeks; English `next`/`last` follow next/previous occurrence. Hindi
  `कल`/`परसों` return `StatusAmbiguous` (`±1`/`±2` days). Chinese month-only
  phrases (`下个月`/`上个月`) return `ErrInvalidDate`; `本月底` resolves to month-end.
  Chinese numerals validate canonical decimal compositions through thousands.
