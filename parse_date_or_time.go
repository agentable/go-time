package gotime

import (
	"fmt"
	"strings"
	"time"
)

func tryParseDate(input string) (ParseResult, bool) {
	switch len(input) {
	case 10:
		if input[4] == '-' && input[7] == '-' {
			year, okY := parseFourDigits(input[0:4])
			mon, okM := parseTwoDigits(input[5], input[6])
			day, okD := parseTwoDigits(input[8], input[9])
			if okY && okM && okD {
				if msg := validateDateComponents(year, mon, day); msg != "" {
					return invalidResult(input, ErrInvalidDate, msg,
						"Provide a valid calendar date, e.g. 2026-03-27"), true
				}
				return resolvedDate(input, dateFromComponents(year, time.Month(mon), day)), true
			}
		}
		if input[4] == '-' && input[5] == 'W' && input[8] == '-' && isASCIIDigit(input[9]) {
			year, okY := parseFourDigits(input[0:4])
			week, okW := parseTwoDigits(input[6], input[7])
			if okY && okW {
				return parseISOWeekDate(input, year, week, int(input[9]-'0')), true
			}
		}
	case 8:
		if input[4] == '-' && input[5] == 'W' {
			if _, okY := parseFourDigits(input[0:4]); okY {
				if _, okW := parseTwoDigits(input[6], input[7]); okW {
					return invalidResult(input, ErrInvalidDate, "ISO week does not specify a weekday",
						"Provide an ISO week date with weekday, e.g. 2026-W13-5"), true
				}
			}
		}
		if input[4] == '-' {
			year, okY := parseFourDigits(input[0:4])
			if okY && allASCIIDigits(input[5:8]) {
				doy := int(input[5]-'0')*100 + int(input[6]-'0')*10 + int(input[7]-'0')
				return parseOrdinalDate(input, year, doy), true
			}
		}
		year, okY := parseFourDigits(input[0:4])
		mon, okM := parseTwoDigits(input[4], input[5])
		day, okD := parseTwoDigits(input[6], input[7])
		if okY && okM && okD {
			if msg := validateDateComponents(year, mon, day); msg != "" {
				return invalidResult(input, ErrInvalidDate, msg,
					"Provide a valid calendar date, e.g. 20260327"), true
			}
			return resolvedDate(input, dateFromComponents(year, time.Month(mon), day)), true
		}
	case 7:
		if input[4] == '-' {
			if _, okY := parseFourDigits(input[0:4]); okY {
				if _, okM := parseTwoDigits(input[5], input[6]); okM {
					return invalidResult(input, ErrInvalidDate, "year and month do not specify a calendar day",
						"Provide a complete date, e.g. 2026-03-27"), true
				}
			}
		}
		year, okY := parseFourDigits(input[0:4])
		if okY && allASCIIDigits(input[4:7]) {
			doy := int(input[4]-'0')*100 + int(input[5]-'0')*10 + int(input[6]-'0')
			return parseOrdinalDate(input, year, doy), true
		}
	}
	return ParseResult{}, false
}

func parseOrdinalDate(input string, year, doy int) ParseResult {
	maxDay := 365
	if isLeapYear(int64(year)) {
		maxDay = 366
	}
	if doy < 1 || doy > 366 {
		return invalidResult(input, ErrInvalidDate,
			fmt.Sprintf("invalid ordinal day %d", doy),
			"Ordinal day must be between 1 and 366")
	}
	if doy > maxDay {
		return invalidResult(input, ErrInvalidDate,
			fmt.Sprintf("ordinal day %d does not exist in year %d", doy, year),
			"Use 366 only for leap years; otherwise use an ordinal day between 1 and 365")
	}
	serial := daysFromCivil(int64(year), time.January, 1) + int64(doy-1)
	return resolvedDate(input, civilFromDays(serial))
}

func parseISOWeekDate(input string, year, week, weekday int) ParseResult {
	if week < 1 || week > 53 {
		return invalidResult(input, ErrInvalidDate,
			fmt.Sprintf("invalid ISO week %d", week),
			"ISO week must be between 1 and 53")
	}
	if weekday < 1 || weekday > 7 {
		return invalidResult(input, ErrInvalidDate,
			fmt.Sprintf("invalid day of week %d", weekday),
			"Day of week must be between 1 (Monday) and 7 (Sunday)")
	}
	if week > isoWeeksInYear(year) {
		return invalidResult(input, ErrInvalidDate,
			fmt.Sprintf("ISO week %d does not exist in year %d", week, year),
			"Use an ISO week that exists in the requested year")
	}
	// Jan 4 is always in ISO week 1.
	jan4 := daysFromCivil(int64(year), time.January, 4)
	jan4ISOWD := (jan4+66+6)%7 + 1 // Monday=1 .. Sunday=7
	serial := jan4 - (jan4ISOWD - 1) + int64((week-1)*7+(weekday-1))
	if serial < minCivilDay || serial > maxCivilDay {
		return invalidResult(input, ErrOverflow,
			"ISO week date falls outside the supported civil domain",
			"Use a date whose year is between 0000 and 9999")
	}
	return resolvedDate(input, civilFromDays(serial))
}

func tryParseTime24(input string) (ParseResult, bool) {
	h, i, ok := scan1Or2Digits(input, 0)
	if !ok || i+3 > len(input) || input[i] != ':' {
		return ParseResult{}, false
	}
	min, okM := parseTwoDigits(input[i+1], input[i+2])
	if !okM {
		return ParseResult{}, false
	}
	i += 3
	sec := 0
	fracStr := ""
	if i < len(input) {
		if input[i] != ':' || i+3 > len(input) {
			return ParseResult{}, false
		}
		var okS bool
		sec, okS = parseTwoDigits(input[i+1], input[i+2])
		if !okS {
			return ParseResult{}, false
		}
		i += 3
		var okF bool
		fracStr, i, okF = scanFraction(input, i, true)
		if !okF || i != len(input) {
			return ParseResult{}, false
		}
	}
	if validateTimeComponents(h, min, sec, 0) != "" {
		return invalidResult(input, ErrInvalidTime,
			"invalid clock time",
			"Hours must be 0-23, minutes and seconds 0-59"), true
	}
	ns, truncated := parseSecondFraction(fracStr)
	var warnings []Warning
	if truncated {
		warnings = []Warning{truncatedPrecisionWarning()}
	}
	return resolvedTime(input, timeFromComponents(h, min, sec, ns), warnings), true
}

func tryParseTime12(input string) (ParseResult, bool) {
	h, i, ok := scan1Or2Digits(input, 0)
	if !ok {
		return ParseResult{}, false
	}
	min, sec := 0, 0
	if i < len(input) && input[i] == ':' {
		if i+3 > len(input) {
			return ParseResult{}, false
		}
		var okM bool
		min, okM = parseTwoDigits(input[i+1], input[i+2])
		if !okM {
			return ParseResult{}, false
		}
		i += 3
		if i < len(input) && input[i] == ':' {
			if i+3 > len(input) {
				return ParseResult{}, false
			}
			var okS bool
			sec, okS = parseTwoDigits(input[i+1], input[i+2])
			if !okS {
				return ParseResult{}, false
			}
			i += 3
		}
	}
	for i < len(input) && (input[i] == ' ' || input[i] == '\t') {
		i++
	}
	suffix := input[i:]
	if len(suffix) != 2 {
		return ParseResult{}, false
	}
	isAM := strings.EqualFold(suffix, "am")
	isPM := !isAM && strings.EqualFold(suffix, "pm")
	if !isAM && !isPM {
		return ParseResult{}, false
	}
	if h < 1 || h > 12 {
		return invalidResult(input, ErrInvalidTime,
			"invalid 12-hour clock time",
			"12-hour clock hours must be 1-12"), true
	}
	if min > 59 || sec > 59 {
		return invalidResult(input, ErrInvalidTime,
			"invalid 12-hour clock time",
			"12-hour clock hours must be 1-12, minutes and seconds 0-59"), true
	}
	if isAM && h == 12 {
		h = 0
	}
	if isPM && h != 12 {
		h += 12
	}
	return resolvedTime(input, timeFromComponents(h, min, sec, 0), nil), true
}
