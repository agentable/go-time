# Formatting boundary

`go-time` does not format for human display. It provides semantic values and
bridges to standard-library types; localized rendering belongs to the caller.

## Rationale

Time semantics (ISO 8601, IANA zones, exact nanosecond arithmetic) are stable
over decades. Locale display rules and CLDR formatting change frequently.
Keeping display out of `go-time` preserves zero dependencies and long-term
stability.

## Bridges

```go
func (i  Instant)  Std() time.Time
func (dt DateTime) Std() time.Time
func (iv Interval) StdRange() (start, end time.Time)
func (d  Duration) Std() time.Duration
func (z  Zone)     Location() *time.Location
```

Convert standard-library values back with:

```go
func InstantFromStd(t time.Time) Instant
func DateTimeFromStd(t time.Time, z Zone) (DateTime, error)
func DateFromStd(t time.Time) (Date, error)
func TimeFromStd(t time.Time) Time
```

- `DateFromStd`, `DateTimeFromStd` and `Instant.In` check the local year
  using the offset in effect at that instant before converting the year to
  `int`. Years outside `0000..9999` return `ErrOverflow` on both 32-bit and
  64-bit platforms. A local date can be valid while the UTC year is outside
  that range. In that case projection succeeds and UTC encoding fails.
- `Date` and `Time` expose public civil components (`Year`/`Month`/`Day` and
  `Hour`/`Minute`/`Second`/`Nanosecond`) without forcing timezone resolution.
- `Period` exposes exported `Years`, `Months`, and `Days` fields directly.
- `Duration.String()` returns canonical ISO 8601 (`"PT1H30M"`). For Go's
  standard `"1h30m0s"` formatting, call `d.Std().String()`.

## Allowed

- Standard-library bridges (`Std`, `StdRange`, `Location`, `*FromStd`),
  canonical ISO 8601 `String()` / `AppendText` wire forms, and public civil
  component accessors.
- Callers rendering via `time.Time.Format`, external i18n/Intl formatters,
  templates, or loggers outside this module.

## Forbidden

- No formatter types, `Locale`, `HourCycle`, `Calendar`, or `Style` types.
- No display methods (`Format`, `Render`) or CLDR display-locale assets.
- No display i18n or formatting dependencies.
