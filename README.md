# go-time

Parse timestamps and calculate elapsed time or calendar dates across time zones in Go

## Features

- **[Add elapsed time](#add-24-hours-to-a-timestamp)** to an instant with a known UTC offset.
- **[Schedule a local event](#keep-the-same-local-time-tomorrow)** and handle skipped or repeated times at daylight saving transitions.
- **[Resolve ambiguous dates](#let-the-caller-resolve-ambiguity)** by showing candidates or setting the expected date order.
- **[Interpret relative dates](#read-relative-dates)** using a locale, reference instant and time zone.
- **[Save a timestamp](#format-and-store-values)** alongside its zone or convert it to a standard Go `time.Time`.

## Install

The core package and the optional `natural` parser use only the standard library.
Use [Go 1.27.5 or later](go.mod) with access to the private module.

```sh
GOPRIVATE='github.com/agentable/*' go get github.com/agentable/go-time
```

## Add 24 hours to a timestamp

A timestamp with an offset identifies one instant. `ParseInstant` converts it
to UTC. `Add` returns a new instant and reports overflow.

```go
package main

import (
	"fmt"
	"log"

	gotime "github.com/agentable/go-time"
)

func main() {
	start, err := gotime.ParseInstant("2026-03-07T12:00:00-05:00")
	if err != nil {
		log.Fatal(err)
	}
	end, err := start.Add(24 * gotime.Hour)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(start, end)
}
```

```text
2026-03-07T17:00:00Z 2026-03-08T17:00:00Z
```

## Keep the same local time tomorrow

New York moved its clocks forward on March 8, 2026. Starting at noon the day
before, 24 elapsed hours take you to 1 pm. A calendar day takes you to noon.

Add this to `main` after the first example.

```go
zone, err := gotime.LoadZone("America/New_York")
if err != nil {
	log.Fatal(err)
}
local, err := start.In(zone)
if err != nil {
	log.Fatal(err)
}
result, err := local.AddPeriod(gotime.Days(1))
if err != nil {
	log.Fatal(err)
}
tomorrow, err := result.Only()
if err != nil {
	log.Fatal(err)
}
elapsed, err := end.In(zone)
if err != nil {
	log.Fatal(err)
}
fmt.Println(elapsed.Time(), tomorrow.Time()) // 13:00:00 12:00:00
```

`AddPeriod` returns a `LocalResolution`. Its `Only()` method returns
`ErrNonexistentTime` for a skipped time and `ErrDuplicateTime` for a repeated
time. Inspect `Candidates()` or choose `Earliest()` or `Latest()` for a repeated
time. Both choices reject gaps.

For a one-time reminder, show each candidate with its UTC offset. Save the
chosen `Instant()` and zone ID so reopening the reminder preserves the choice.
If there are no candidates, ask for another time.
[Runnable reminder example](example_test.go)

To measure a calendar change in days, apply the whole `Period` with
`endDate, err := startDate.Add(p)`, check the error, then call
`startDate.DaysUntil(endDate)`. The same offset can move different dates in
opposite directions. For an elapsed duration, `magnitude, err := d.Abs()`
reports `ErrOverflow` for the minimum signed duration.
[Arithmetic and overflow](SPECS/40-computation.md)

## Choose a parser

| Input | Call | Result |
| --- | --- | --- |
| Timestamp with `Z` or an offset | `ParseInstant(s)` | UTC `Instant` |
| Local date and time, zone known | `ParseDateTime(s, zone)` | A unique `DateTime` or an error |
| Local date and time, zone undecided | `ParseLocalDateTime(s)` | A `LocalDateTime` to `Resolve(zone)` later |
| Date or clock reading | `ParseDate(s)`, `ParseTime(s)` | `Date` or `Time` |
| Elapsed time or calendar shift | `ParseDuration("PT24H")`, `ParsePeriod("P1D")` | `Duration` or `Period` |
| Time window | `ParseInterval(s)` | An `Interval` including its start and excluding its end |

Use `LoadZone` for exact IANA names, `ResolveZone` for case-insensitive IANA
or Windows names, and `UTC()` for UTC. A numeric offset identifies the
instant in a timestamp. It supplies no rules for subsequent calendar days.

Named zones use the database bundled with the program. System updates and
`ZONEINFO` have no effect. Use `t.In(zone.Location())` for the same rules in
Go's `time` package. To adopt new rules, rebuild with updated time zone data.
[Time zone sources](SPECS/50-timezone.md#zone-identity-and-sources)

### Let the caller resolve ambiguity

Use `Parse` when the input kind can vary or you need warnings and alternatives.
For example, `04/05/2026` could be April 5 or May 4.

```go
parsed := gotime.Parse("04/05/2026")
switch parsed.Status() {
case gotime.StatusResolved:
	fmt.Println(parsed.Value(), parsed.Warnings())
case gotime.StatusAmbiguous:
	for _, candidate := range parsed.Candidates() {
		fmt.Println(candidate.Value())
	}
case gotime.StatusInvalid:
	fmt.Println(parsed.Err().Hint)
}
```

If the order is known, pass `gotime.WithDateOrder(gotime.DateOrderDayFirst)`
to `ParseDate` for May 4. With no order specified, the typed parser returns
an error matching `gotime.ErrAmbiguousDate`. Use `errors.Is` for the reason
and `errors.As` with `*gotime.TimeError` for details.

### Read relative dates

Import `github.com/agentable/go-time/natural` and reuse `zone` and `start`
above. The locale selects the grammar. The reference instant and zone
determine the local date.

```go
date, err := natural.ParseDate("明天", "zh-Hans", zone, start)
if err != nil {
	log.Fatal(err)
}
fmt.Println(date) // 2026-03-08
```

For a time of day, `natural.ParseDateTime("明天下午两点半", "zh-Hans", zone, start)`
resolves to 2:30 pm on March 8. The same phrase without `下午` requests
2:30 am, a skipped time in New York that day, and returns `ErrNonexistentTime`.

Slash dates follow the same rules in every locale. Even with `"en-US"`,
`natural.ParseDate` reports `ErrAmbiguousDate` for `04/05/2026`. When a
source mixes relative dates with known month-first dates, use
`natural.Parse` and check the result before using it.

```go
r := natural.Parse("04/05/2026", "en-US",
	natural.WithZone(zone), natural.WithReference(start),
	natural.WithDateOrder(gotime.DateOrderMonthFirst),
)
if d, ok := r.Date(); ok {
	fmt.Println(d) // 2026-04-05
}
```

For expressions such as “in 2 hours”, `natural.ParseDuration` only needs
the text and locale. See [supported inputs and locales](SPECS/20-parsing.md).

## Format and store values

Use `Std()` on `Instant`, `DateTime`, or `Duration` to format with Go's
`time` package. `Interval.StdRange()` returns both endpoints.
[Standard-library conversions](SPECS/30-formatting.md)

`DateTime.String()` keeps whole-minute offsets from `-23:59` through `+23:59`.
For larger offsets or offsets that include seconds, it uses UTC to preserve
the instant. Use `dt.Std()` for local display.

Scalar values encode as text. Use `encoding/json/v2` for `DateTime` objects
with `instant` and `zone`, and `Interval` objects with `start` and `end`.
Named zones store their identifier. After a rule update, the same instant
may display a different local time. If exact replay matters, retain the
original TZif bytes, name and instant separately. Use `LoadZoneFromTZData`
to reapply those rules. Encoding a custom zone returns `ErrInvalidZone`.
[Zero values and wire formats](SPECS/10-domain-model.md)

When reloading JSON, [decode into a temporary value](SPECS/10-domain-model.md#decoding-a-value-or-a-document)
and replace the old value only after the entire document succeeds.
For [zone keys](SPECS/10-domain-model.md#zone-keys), normalize the zero zone
to `UTC()` before insertion and lookup. Both encode as `"UTC"`.

## Development

Run [`task check`](Taskfile.yml) to build, lint and verify dependencies.

[Contributor guide](AGENTS.md) · [Specifications](SPECS/00-overview.md)

## License

[Agentable Commercial License](LICENSE)
