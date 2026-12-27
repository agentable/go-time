package gotime_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"time"

	gotime "github.com/agentable/go-time"
	"github.com/agentable/go-time/natural"
)

func mustDate(year int, month time.Month, day int) gotime.Date {
	d, err := gotime.NewDate(year, month, day)
	if err != nil {
		panic(err)
	}
	return d
}

func mustTime(hour, minute, second int) gotime.Time {
	tm, err := gotime.NewTime(hour, minute, second)
	if err != nil {
		panic(err)
	}
	return tm
}

func mustDateTime(d gotime.Date, tm gotime.Time, z gotime.Zone) gotime.DateTime {
	dt, err := gotime.NewDateTime(d, tm, z)
	if err != nil {
		panic(err)
	}
	return dt
}

// Parse accepts ISO 8601, RFC 3339, slash dates, durations, periods, and
// intervals. The three-status result model (Resolved / Ambiguous / Invalid)
// lets callers handle any input without panicking.
func ExampleParse() {
	r := gotime.Parse("2026-03-27T13:00:00+09:00")
	if r.Status() != gotime.StatusResolved {
		fmt.Println("unexpected status:", r.Status())
		return
	}
	i, _ := r.Instant()
	fmt.Println(i)

	// Output:
	// 2026-03-27T04:00:00Z
}

// Package natural adds optional multi-locale natural-language parsing on top of
// gotime's formal parser and civil-time resolver.
func Example_naturalParse() {
	ref := gotime.InstantFromStd(time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC))
	d, err := natural.ParseDate("明天", "zh-Hans", gotime.MustLoadZone("Asia/Shanghai"), ref)
	if err != nil {
		panic(err)
	}
	fmt.Println(d)

	// Output:
	// 2026-03-31
}

func Example_slashDateOrder() {
	const input = "04/05/2026"
	result := natural.Parse(input, "en-US")
	fmt.Println(result.Status(), len(result.Candidates()))

	// The source specifies day first, independently of the grammar.
	result = natural.Parse(input, "en-US", natural.WithDateOrder(gotime.DateOrderDayFirst))
	if d, ok := result.Date(); ok {
		fmt.Println(d)
	}

	// Output:
	// ambiguous 2
	// 2026-05-04
}

func ExampleDuration_Abs() {
	d, err := (-5 * gotime.Minute).Abs()
	if err != nil {
		panic(err)
	}
	fmt.Println(d)
	_, err = gotime.Duration(math.MinInt64).Abs()
	fmt.Println(errors.Is(err, gotime.ErrOverflow))

	// Output:
	// PT5M
	// true
}

// Calendar math preserves wall-clock time across DST transitions and clamps
// end-of-month overflows. Exact math always adds precise durations.
func ExampleDateTime_AddPeriod() {
	zone := gotime.MustLoadZone("America/New_York")

	jan31 := mustDateTime(
		mustDate(2026, time.January, 31),
		mustTime(12, 0, 0),
		zone,
	)
	febResolution, err := jan31.AddPeriod(gotime.Months(1))
	if err != nil {
		panic(err)
	}
	feb, err := febResolution.Only()
	if err != nil {
		panic(err)
	}
	fmt.Println("Jan 31 + 1 month:", feb.Date())

	exact, err := jan31.Add(48 * gotime.Hour)
	if err != nil {
		panic(err)
	}
	fmt.Println("Jan 31 + 48h:", exact.Date(), exact.Time())

	// Output:
	// Jan 31 + 1 month: 2026-02-28
	// Jan 31 + 48h: 2026-02-02 12:00:00
}

// A one-time reminder needs a specific instant, even when the clock repeats.
func ExampleDateTime_AddPeriod_reminder() {
	zone := gotime.MustLoadZone("America/New_York")
	tomorrow := func(input string) []gotime.DateTime {
		start, err := gotime.ParseDateTime(input, zone)
		if err != nil {
			panic(err)
		}
		result, err := start.AddPeriod(gotime.Days(1))
		if err != nil {
			panic(err)
		}
		return result.Candidates()
	}

	const layout = "15:04 -07:00"
	choices := tomorrow("2026-10-31T01:30:00")
	for _, choice := range choices {
		fmt.Println(choice.Std().Format(layout))
	}

	// The user picks the second occurrence. Schedule just that instant.
	reminder := choices[1].Instant()
	fmt.Println("Schedule", reminder)
	reopened, err := reminder.In(zone)
	if err != nil {
		panic(err)
	}
	fmt.Println("Reopened", reopened.Std().Format(layout))

	if len(tomorrow("2026-03-07T02:30:00")) == 0 {
		fmt.Println("Choose another time")
	}

	// Output:
	// 01:30 -04:00
	// 01:30 -05:00
	// Schedule 2026-11-01T06:30:00Z
	// Reopened 01:30 -05:00
	// Choose another time
}

// Even a zero calendar shift resolves the local time again.
func ExampleDateTime_AddPeriod_repeatedTime() {
	local, err := gotime.ParseLocalDateTime("2026-11-01T01:30:00")
	if err != nil {
		panic(err)
	}
	second, err := local.Resolve(gotime.MustLoadZone("America/New_York")).Latest()
	if err != nil {
		panic(err)
	}
	exact, err := second.Add(0)
	if err != nil {
		panic(err)
	}
	fmt.Println("Elapsed", exact.Instant())

	result, err := second.AddPeriod(gotime.Days(0))
	if err != nil {
		panic(err)
	}
	_, err = result.Only()
	fmt.Println("Repeated", errors.Is(err, gotime.ErrDuplicateTime))
	for _, choice := range result.Candidates() {
		fmt.Println("Candidate", choice.Instant())
	}

	// Output:
	// Elapsed 2026-11-01T06:30:00Z
	// Repeated true
	// Candidate 2026-11-01T05:30:00Z
	// Candidate 2026-11-01T06:30:00Z
}

// Std returns the underlying time.Time. Use it to bridge a DateTime to any
// API expecting a stdlib time.Time — for example, a formatter.
func ExampleDateTime_Std() {
	zone := gotime.MustLoadZone("Asia/Tokyo")
	dt := mustDateTime(
		mustDate(2026, time.March, 27),
		mustTime(13, 0, 0),
		zone,
	)

	fmt.Println(dt.Std().Format("2006-01-02 15:04 MST"))

	// Output:
	// 2026-03-27 13:00 JST
}

// DateTime values serialize to a stable JSON representation.
func Example_jsonMarshal() {
	zone := gotime.MustLoadZone("Asia/Tokyo")
	dt := mustDateTime(
		mustDate(2026, time.March, 27),
		mustTime(13, 0, 0),
		zone,
	)

	b, _ := json.Marshal(dt, jsontext.WithIndent("  "))
	fmt.Println(string(b))

	// Output:
	// {
	//   "instant": "2026-03-27T04:00:00Z",
	//   "zone": "Asia/Tokyo"
	// }
}

func ExampleParseResult() {
	r := gotime.Parse("PT1H")
	d, ok := r.Duration()
	fmt.Println(r.Status(), r.Kind(), d, ok)
	_, clockOK := r.Time()
	fmt.Println("clock:", clockOK)

	ambiguous := gotime.Parse("04/05/2026")
	fmt.Println(ambiguous.Status(), ambiguous.Kind(), len(ambiguous.Candidates()))
	candidate, _ := ambiguous.Candidates()[0].Date()
	fmt.Println(candidate)

	invalid := gotime.Parse("")
	fmt.Println(invalid.Status(), invalid.Err().Code)
	var zero gotime.ParseResult
	_, ok = zero.Duration()
	fmt.Println("zero:", ok)
	// Output:
	// resolved duration PT1H true
	// clock: false
	// ambiguous date 2
	// 2026-04-05
	// invalid INVALID_FORMAT
	// zero: false
}
