package gotime

import (
	"fmt"
	"time"

	"golang.org/x/text/language"
)

type slashDateOrder uint8

const (
	slashMonthFirst slashDateOrder = iota + 1
	slashDayFirst
)

var slashDateOrders = map[string]slashDateOrder{
	"US": slashMonthFirst,
	"GB": slashDayFirst,
	"AU": slashDayFirst,
}

// parseSlashDate resolves "a/b/year" using a closed locale policy:
//
//   - A supported locale selects its documented slash order.
//   - An unsupported locale tries both; if exactly one parses as a valid
//     calendar date, or both identify the same date, return it; otherwise
//     return Ambiguous candidates so
//     the caller can pick.
//
// scanSlashDate scans 1..2 digits / 1..2 digits / 4 digits without regexes.
func scanSlashDate(s string) (a, b, year int, ok bool) {
	a, i, ok := scan1Or2Digits(s, 0)
	if !ok || i >= len(s) || s[i] != '/' {
		return 0, 0, 0, false
	}
	b, i, ok = scan1Or2Digits(s, i+1)
	if !ok || i+5 != len(s) || s[i] != '/' {
		return 0, 0, 0, false
	}
	year, ok = parseFourDigits(s[i+1:])
	if !ok {
		return 0, 0, 0, false
	}
	return a, b, year, true
}

func parseSlashDate(input string, a, b, year int, cfg *config) ParseResult {
	if order, ok := slashDateOrderForTag(cfg.lang); ok {
		return resolvedSlashDate(input, a, b, year, order == slashMonthFirst, cfg)
	}

	monthFirstValid := validateDateComponents(year, a, b) == ""
	dayFirstValid := validateDateComponents(year, b, a) == ""
	switch {
	case monthFirstValid && dayFirstValid && a == b:
		return resolvedSlashDate(input, a, b, year, true, cfg)
	case monthFirstValid && dayFirstValid:
		return ambiguousSlashDate(input, a, b, year, cfg)
	case monthFirstValid && !dayFirstValid:
		return resolvedSlashDate(input, a, b, year, true, cfg)
	case dayFirstValid && !monthFirstValid:
		return resolvedSlashDate(input, a, b, year, false, cfg)
	default:
		return invalidResult(
			input,
			ErrInvalidDate,
			fmt.Sprintf("slash date %q has no valid month/day interpretation", input),
			"provide a real calendar date or use ISO 8601 form YYYY-MM-DD",
		)
	}
}

func slashDateOrderForTag(tag language.Tag) (slashDateOrder, bool) {
	if tag.IsRoot() || len(tag.Variants()) != 0 {
		return 0, false
	}
	for _, extension := range tag.Extensions() {
		if extension.Type() != 'u' {
			return 0, false
		}
	}

	base, script, region := tag.Raw()
	if base.String() != "en" {
		return 0, false
	}
	if scriptCode := script.String(); scriptCode != "Zzzz" && scriptCode != "Latn" {
		return 0, false
	}
	order, ok := slashDateOrders[region.String()]
	return order, ok
}

func resolvedSlashDate(input string, a, b, year int, monthFirst bool, cfg *config) ParseResult {
	var month, day int
	if monthFirst {
		month, day = a, b
	} else {
		day, month = a, b
	}
	if msg := validateDateComponents(year, month, day); msg != "" {
		return invalidResult(input, ErrInvalidDate, msg,
			"Provide a valid calendar date")
	}
	d := dateFromComponents(year, time.Month(month), day)
	r := resolvedResult(input, KindDate, cfg)
	r.date = d
	return r
}

func ambiguousSlashDate(input string, a, b, year int, cfg *config) ParseResult {
	c1 := resolvedSlashDate(input, a, b, year, true, cfg)
	c1.Warnings = append(c1.Warnings, Warning{
		Code:    WarnInferredCalendar,
		Message: "month-first interpretation (e.g. en-US)",
		Hint:    "pass WithInputLocale(language.AmericanEnglish) or use ISO 8601 YYYY-MM-DD",
	})
	c2 := resolvedSlashDate(input, a, b, year, false, cfg)
	c2.Warnings = append(c2.Warnings, Warning{
		Code:    WarnInferredCalendar,
		Message: "day-first interpretation (e.g. en-GB)",
		Hint:    "pass WithInputLocale(language.BritishEnglish) or use ISO 8601 YYYY-MM-DD",
	})
	return ParseResult{
		status:     StatusAmbiguous,
		kind:       KindDate,
		Input:      input,
		Reference:  cfg.relativeTo,
		Candidates: []ParseResult{c1, c2},
		ambiguity:  ambiguityDateOrder,
	}
}
