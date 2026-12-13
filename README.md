# go-time

Parse human and machine time input into Go values, resolve local times with
named timezone rules, and apply exact or calendar arithmetic.

## Install

Use the Go toolchain declared in go.mod and an account with access to the Agentable repository.

```sh
go get github.com/agentable/go-time
```

Go code imports the package as `gotime`.

## Parse a timestamp

Use a typed parser when your application knows the expected value. This example
converts an offset-bearing timestamp to UTC and moves it forward by 45 minutes.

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
| `LocalDateTime` | A date and wall clock awaiting a zone |
| `Date` and `Time` | A calendar day or time of day on its own |
| `Duration` and `Period` | Elapsed nanoseconds or calendar years, months, and days |
| `Interval` | A half-open UTC range with an inclusive start and exclusive end |

## Read user input

`Parse` returns a diagnostic result when the input type or interpretation can
vary. A bare slash date such as `04/05/2026` can yield two calendar dates.
Present both candidates to the caller, or supply an explicit slash-date locale
such as `en-US` or `en-GB` with `WithInputLocale`.

```go
result := gotime.Parse("04/05/2026")
switch result.Status() {
case gotime.StatusResolved:
	if date, ok := result.Date(); ok {
		fmt.Println(date)
	}
case gotime.StatusAmbiguous:
	for _, candidate := range result.Candidates {
		if date, ok := candidate.Date(); ok {
			fmt.Println(date)
		}
	}
case gotime.StatusInvalid:
	fmt.Println(result.Error.Hint)
}
```

Relative input such as `tomorrow` needs an input locale, an explicit zone, and
a reference instant. Supply all three so callers can reproduce the result.

```go
zone, err := gotime.LoadZone("America/New_York")
if err != nil {
	return err
}

date, err := gotime.ParseDate("tomorrow",
	gotime.WithInputLocale(language.English),
	gotime.WithZone(zone),
	gotime.WithReference(reference),
)
if err != nil {
	return err
}
fmt.Println(date)
```

Import `golang.org/x/text/language` for the locale tag and pass the request's
reference instant. Use `errors.Is(err, gotime.ErrAmbiguousDate)` for control flow
and `errors.As` with `*gotime.TimeError` to retrieve a diagnostic hint.

## Resolve local times and compute

Use `ParseLocalDateTime` when input has a date and clock reading but no offset.
Pass a loaded zone to `Resolve`. Its status distinguishes a unique occurrence,
a spring-forward gap, and a fall-back fold. `Only` returns the sole occurrence
or a typed error. For a fold, inspect the chronological candidates before
committing an appointment.

- Use `dt.Add(24 * gotime.Hour)` to move by exactly 24 hours.
- Use `dt.AddPeriod(gotime.Days(1))` to move the calendar date by one day while
  preserving the local clock reading. Inspect the returned `LocalResolution`.
- Use `gotime.NewInterval(start, end)` for a half-open window. Use `Contains`
  for membership and `Length` for checked elapsed time.

Use `LoadZone` for strict IANA configuration and `ResolveZone` for
case-insensitive IANA or Windows names entered by a user.

## Format or store values

Call `Std()` on `Instant`, `DateTime`, or `Duration` for standard-library APIs.
Use `dt.Std().Format(time.RFC3339Nano)` for display or
`interval.StdRange()` to transfer both endpoints.

Marshal concrete values with `encoding/json/v2`. Instants use UTC RFC 3339
strings. A named `DateTime` encodes both its UTC instant and zone ID.
An interval encodes start and end; durations and periods encode their
respective textual forms. Persist the source rules separately when using
custom TZif, or explicitly project a `DateTime` to UTC before marshaling.

Use `ValidateWire` when you need to check a native timestamp and keep its
`time.Time` value. The check uses the UTC instant. If you need JSON bytes,
marshal directly to run the same checks once.

```go
if err := gotime.InstantFromTime(timestamp).ValidateWire(); err != nil {
	return err
}
```

Keep a local appointment as a civil value until its zone is known. When scheduling across a daylight-saving transition, handle the gap or fold before converting it to an instant.

## Development

Run `task verify` from the repository root for the race suite, examples,
lint, and vulnerability checks.

[Contributor guide](Agents.md) · [Specifications](SPECS/00-overview.md)

## License

[agentable Commercial License](LICENSE)
