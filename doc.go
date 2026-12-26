// Package gotime converts time expressions into precise, compact, computable
// value objects with zero external dependencies.
//
// # Parse entry points
//
// Two layers, picked by what you know up front:
//
//   - Typed helpers — [ParseInstant], [ParseDateTime], [ParseLocalDateTime],
//     [ParseDate], [ParseTime], [ParseDuration], [ParsePeriod],
//     [ParseInterval]. Each returns (T, error) and accepts only the options
//     applicable to T.
//   - [Parse] — diagnostic / dispatch entry. Returns an immutable [ParseResult]
//     with Status, Kind, Value, Candidates, Warnings, and Err. Reach for it
//     when the input kind is open or when ambiguity candidates and warnings
//     matter.
//
// For optional multi-locale natural-language parsing ("tomorrow", "明天下午三点半",
// "in 2 hours"), import package github.com/agentable/go-time/natural.
//
// # Current time
//
// [Now] / [NowIn] / [TodayIn] return the current moment or calendar date.
// There is no zero-argument Today: a calendar date requires an explicit zone.
//
// # Panic convention
//
// [MustLoadZone] panics only for invalid fixed IANA zone identifiers and is
// intended for package-level or test-time initialization.
//
// # Ownership and concurrency
//
// Value-receiver methods do not mutate their receiver. Pointer text and JSON
// decoders replace their target only after validation succeeds and require
// caller-provided exclusive access while decoding. Accessors returning slices
// ([ParseResult.Warnings], [ParseResult.Candidates], [Candidate.Warnings],
// [LocalResolution.Candidates], [Zones]) return fresh caller-owned copies.
//
// # Formatting is out of scope
//
// Localization and display formatting are intentionally out of scope. Bridge
// gotime values to an external renderer through [Instant.Std], [DateTime.Std],
// [Duration.Std], [Interval.StdRange], [Zone.Location], and the public civil
// accessors on [Date], [Time], and [Period].
//
// # Example — typed helper (most common)
//
//	dt, err := gotime.ParseDateTime("2026-03-27T13:00:00",
//	    gotime.MustLoadZone("Asia/Tokyo"),
//	)
//	if err != nil {
//	    return err
//	}
//	fmt.Println(dt.Std().Format("2006-01-02 15:04 MST"))
package gotime
