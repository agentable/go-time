# go-time

Zero-dependency Go time values, parsing, named timezone rule snapshots, and
checked exact/calendar arithmetic.

## Install

Use the Go toolchain declared in `go.mod`:

```sh
go get github.com/agentable/go-time
```

Import the core package as `gotime`, and optionally import
`github.com/agentable/go-time/natural` when you need multi-locale
natural-language input.

## Parse a timestamp

Use a typed parser when your application knows the expected value. Typed
parsers accept only the options that apply to their target type.

```go
package main

import (
	"fmt"
	"log"

	gotime "github.com/agentable/go-time"
)

func main() {
	start, err := gotime.ParseInstant("2026-03-27T13:00:00+09:00")
	if err != nil {
		log.Fatal(err)
	}

	end, err := start.Add(45 * gotime.Minute)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(start, end)
}
```

```text
2026-03-27T04:00:00Z 2026-03-27T04:45:00Z
```

| Value | Use for |
| --- | --- |
| `Instant` | A UTC timeline point such as an event timestamp |
| `DateTime` | A timeline point with named zone rules for local display and calendar arithmetic |
| `LocalDateTime` | A civil date and wall clock awaiting a zone |
| `Date` and `Time` | A calendar day or time of day on its own |
| `Duration` and `Period` | Elapsed nanoseconds or calendar years, months, and days |
| `Interval` | A half-open UTC range with an inclusive start and exclusive end |

## Read user input

`Parse` returns an immutable `ParseResult` when the input type or
interpretation can vary. A bare slash date such as `04/05/2026` can yield two
calendar dates. Present both candidates to the caller, or supply an explicit
order with `WithDateOrder`.

```go
result := gotime.Parse("04/05/2026")
switch result.Status() {
case gotime.StatusResolved:
	switch v := result.Value().(type) {
	case gotime.Date:
		fmt.Println(v)
	case gotime.Instant:
		fmt.Println(v)
	}
case gotime.StatusAmbiguous:
	for _, candidate := range result.Candidates() {
		if date, ok := candidate.Date(); ok {
			fmt.Println(date)
		}
	}
case gotime.StatusInvalid:
	fmt.Println(result.Err().Hint)
}
```

For relative natural-language input such as `"tomorrow"` or `"明天下午三点半"`,
import the optional `natural` subpackage and pass an explicit BCP-47 locale,
zone, and reference instant:

```go
zone, err := gotime.LoadZone("America/New_York")
if err != nil {
	return err
}

date, err := natural.ParseDate("tomorrow", "en", zone, reference)
if err != nil {
	return err
}
fmt.Println(date)
```

Use `errors.Is(err, gotime.ErrAmbiguousDate)` for control flow and `errors.As`
with `*gotime.TimeError` to inspect `Code`, `Message`, `Input`, and `Hint`.

## Resolve local times and compute

Use `ParseLocalDateTime` when input has a date and clock reading but no offset,
or `ParseDateTime(input, zone)` when you already have the target zone. Passing
a loaded zone to `LocalDateTime.Resolve` classifies unique occurrences,
spring-forward gaps, and fall-back folds explicitly:

- `Only()` returns the sole occurrence or `ErrNonexistentTime` / `ErrDuplicateTime`.
- `Earliest()` and `Latest()` pick the first or last occurrence across folds while still rejecting gaps.
- `Candidates()` returns all chronological occurrences.
- Use `dt.Add(24 * gotime.Hour)` for an exact 24-hour shift.
- Use `dt.AddPeriod(gotime.Days(1))` for a calendar day shift preserving wall-clock time.
- Use `gotime.NewInterval(start, end)` for a half-open window with `Contains`, `Overlaps`, `Adjacent`, `Intersect`, `Union`, `Shift`, and `Length`.

Use `LoadZone` for strict IANA configuration and `ResolveZone` for
case-insensitive IANA or Windows names entered by a user. Use `gotime.UTC()`
for the immutable UTC zone.

## Format or store values

Call `Std()` on `Instant`, `DateTime`, or `Duration` (or `StdRange()` on
`Interval` and `Location()` on `Zone`) to bridge to standard-library APIs and
external formatters. Convert stdlib values back with `InstantFromStd`,
`DateTimeFromStd`, `DateFromStd`, and `TimeFromStd`.

The seven scalar types (`Instant`, `Date`, `Time`, `LocalDateTime`, `Duration`,
`Period`, `Zone`) implement `encoding.TextAppender`, `encoding.TextMarshaler`,
and `encoding.TextUnmarshaler`, so they work natively with `encoding/json/v2`,
`encoding/json`, JSON map keys, `flag.TextVar`, and `log/slog`.

`DateTime` and `Interval` implement Go 1.27's streaming `json.MarshalerTo` and
`json.UnmarshalerFrom` as closed JSON objects (`{"instant","zone"}` and
`{"start","end"}`). Custom TZif zones loaded via `LoadZoneFromTZData` cannot
be represented by name alone and return `ErrInvalidZone` on encode.

## Development

Run `task verify` from the repository root for the race suite, examples,
lint, and vulnerability checks.

[Contributor guide](AGENTS.md) · [Specifications](SPECS/00-overview.md)

## License

[agentable Commercial License](LICENSE)
