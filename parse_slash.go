package gotime

import "time"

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

// parseSlashDate resolves "a/b/year" using cfg.dateOrder:
//
//   - DateOrderMonthFirst interprets as MM/DD/YYYY.
//   - DateOrderDayFirst interprets as DD/MM/YYYY.
//   - DateOrderStrict tries both; if exactly one is a valid calendar date, or
//     both identify the same date, it resolves; otherwise it returns StatusAmbiguous.
func parseSlashDate(input string, a, b, year int, cfg *config) ParseResult {
	switch cfg.dateOrder {
	case DateOrderStrict:
	case DateOrderMonthFirst:
		return resolvedSlashDate(input, a, b, year, true)
	case DateOrderDayFirst:
		return resolvedSlashDate(input, a, b, year, false)
	}

	monthFirstValid := validateDateComponents(year, a, b) == ""
	dayFirstValid := validateDateComponents(year, b, a) == ""
	switch {
	case monthFirstValid && dayFirstValid && a == b:
		return resolvedSlashDate(input, a, b, year, true)
	case monthFirstValid && dayFirstValid:
		return ambiguousSlashDate(input, a, b, year)
	case monthFirstValid && !dayFirstValid:
		return resolvedSlashDate(input, a, b, year, true)
	case dayFirstValid && !monthFirstValid:
		return resolvedSlashDate(input, a, b, year, false)
	default:
		return invalidResult(
			input,
			ErrInvalidDate,
			"slash date has no valid month/day interpretation",
			"provide a real calendar date or use ISO 8601 form YYYY-MM-DD",
		)
	}
}

func resolvedSlashDate(input string, a, b, year int, monthFirst bool) ParseResult {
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
	return resolvedDate(input, dateFromComponents(year, time.Month(month), day))
}

func ambiguousSlashDate(input string, a, b, year int) ParseResult {
	c1 := Candidate{
		kind:    kindDate,
		payload: parsedPayload{local: LocalDateTime{date: dateFromComponents(year, time.Month(a), b)}},
		warnings: []Warning{{
			Code:    WarnInferredCalendar,
			Message: "month-first interpretation (MM/DD/YYYY)",
			Hint:    "pass WithDateOrder(gotime.DateOrderMonthFirst) or use ISO 8601 YYYY-MM-DD",
		}},
	}
	c2 := Candidate{
		kind:    kindDate,
		payload: parsedPayload{local: LocalDateTime{date: dateFromComponents(year, time.Month(b), a)}},
		warnings: []Warning{{
			Code:    WarnInferredCalendar,
			Message: "day-first interpretation (DD/MM/YYYY)",
			Hint:    "pass WithDateOrder(gotime.DateOrderDayFirst) or use ISO 8601 YYYY-MM-DD",
		}},
	}
	return ParseResult{
		input:      input,
		candidates: []Candidate{c1, c2},
		status:     statusAmbiguous,
		kind:       kindDate,
		ambiguity:  ambiguityDateOrder,
	}
}
