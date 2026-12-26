package natural

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var enSpec = localeSpec{
	prefixes: []string{"en"},
	caseFold: true,
	relDays: []dayEntry{
		{"day before yesterday", -2},
		{"day after tomorrow", 2},
		{"yesterday", -1},
		{"tomorrow", 1},
		{"today", 0},
	},
	parseDate:  parseEnWeekPrefix,
	parseClock: parseEnClock,
	units: map[string]unitKind{
		"second":  unitSecond,
		"seconds": unitSecond,
		"minute":  unitMinute,
		"minutes": unitMinute,
		"hour":    unitHour,
		"hours":   unitHour,
		"day":     unitDay,
		"days":    unitDay,
		"week":    unitWeek,
		"weeks":   unitWeek,
		"month":   unitMonth,
		"months":  unitMonth,
		"year":    unitYear,
		"years":   unitYear,
	},
	amounts: []amountRule{
		{kind: amountPrefixNumUnit, marker: "in", past: false},
		{kind: amountNumUnitSuffix, marker: "ago", past: true},
	},
}

func parseEnWeekPrefix(s string, base time.Time) (time.Time, string, bool) {
	mod, rest := cutWord(s)
	if mod != "next" && mod != "this" && mod != "last" {
		return time.Time{}, "", false
	}
	// Find weekday word directly so we preserve any trailing whitespace slice without allocating.
	i := 0
	for i < len(rest) && !isASCIISpace(rest[i]) {
		i++
	}
	wd, ok := enWeekdayName(rest[:i])
	if !ok {
		return time.Time{}, "", false
	}
	tail := rest[i:]
	switch mod {
	case "next":
		return nextWeekday(base, wd), tail, true
	case "this":
		return thisWeekday(base, wd), tail, true
	default:
		return lastWeekday(base, wd), tail, true
	}
}

func parseEnClock(rest string) (int, int, result, bool) {
	if rest == "" || !isASCIISpace(rest[0]) {
		return 0, 0, result{}, false
	}
	atWord, rem := cutWord(rest)
	if atWord != "at" || rem == "" {
		return 0, 0, result{}, false
	}
	hourDigits, rem := cutDigits(rem)
	if len(hourDigits) < 1 || len(hourDigits) > 2 {
		return 0, 0, result{}, false
	}
	min := 0
	if afterColon, hasColon := strings.CutPrefix(rem, ":"); hasColon {
		minDigits, afterMin := cutDigits(afterColon)
		if len(minDigits) != 2 {
			return 0, 0, result{}, false
		}
		min, _ = strconv.Atoi(minDigits)
		rem = afterMin
	}
	rem = skipSpaces(rem)
	if rem != "am" && rem != "pm" {
		return 0, 0, result{}, false
	}
	rawHour, _ := strconv.Atoi(hourDigits)
	if rawHour < 1 || rawHour > 12 {
		return 0, 0, invalidRelativeResult(errorInvalidTime, "AM/PM hour must be between 1 and 12", "use 12am for midnight or 12pm for noon"), true
	}
	if min < 0 || min > 59 {
		return 0, 0, invalidRelativeResult(errorInvalidTime, fmt.Sprintf("invalid minute %d: must be 0-59", min), "use minutes 0-59"), true
	}
	hour, _ := applyHourPeriod(rawHour, rem, "am", "pm")
	return hour, min, result{}, true
}

func enWeekdayName(name string) (time.Weekday, bool) {
	switch name {
	case "monday":
		return time.Monday, true
	case "tuesday":
		return time.Tuesday, true
	case "wednesday":
		return time.Wednesday, true
	case "thursday":
		return time.Thursday, true
	case "friday":
		return time.Friday, true
	case "saturday":
		return time.Saturday, true
	case "sunday":
		return time.Sunday, true
	default:
		return 0, false
	}
}
