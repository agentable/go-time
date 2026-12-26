package natural

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var zhSpec = localeSpec{
	prefixes: []string{"zh-Hans", "zh-Hant"},
	relDays: []dayEntry{
		{"今天", 0},
		{"明天", 1},
		{"后天", 2},
		{"後天", 2},
		{"昨天", -1},
		{"前天", -2},
	},
	week: &weekSpec{
		prefixes: []weekPrefix{
			{"下", 1},
			{"本", 0},
			{"这", 0},
			{"這", 0},
			{"上", -1},
		},
		weekMarkers: []string{"周", "週"},
		weekdays: []weekdayEntry{
			{"一", time.Monday},
			{"二", time.Tuesday},
			{"三", time.Wednesday},
			{"四", time.Thursday},
			{"五", time.Friday},
			{"六", time.Saturday},
			{"日", time.Sunday},
			{"天", time.Sunday},
		},
	},
	parseClock: parseZhClock,
	parseExtra: parseZhExtra,
	parseCount: zhNumericValue,
	units: map[string]unitKind{
		"小时": unitHour,
		"小時": unitHour,
		"分钟": unitMinute,
		"分鐘": unitMinute,
		"个月": unitMonth,
		"個月": unitMonth,
		"秒":  unitSecond,
		"天":  unitDay,
		"周":  unitWeek,
		"週":  unitWeek,
		"年":  unitYear,
	},
	amounts: []amountRule{
		{kind: amountCompact, marker: "后", past: false},
		{kind: amountCompact, marker: "後", past: false},
		{kind: amountCompact, marker: "前", past: true},
	},
}

func parseZhClock(rest string) (int, int, result, bool) {
	s := rest
	timeWord := ""
	for _, w := range [...]string{"早上", "上午", "下午", "晚上"} {
		if after, ok := strings.CutPrefix(s, w); ok {
			timeWord = w
			s = after
			break
		}
	}

	rawHour, afterHour, ok := cutZhClockHour(s)
	if !ok {
		return 0, 0, result{}, false
	}
	afterDot, hasDot := strings.CutPrefix(afterHour, "点")
	if !hasDot {
		afterDot, hasDot = strings.CutPrefix(afterHour, "點")
	}
	if !hasDot {
		return 0, 0, result{}, false
	}

	min := 0
	if afterDot != "" {
		if afterDot == "半" {
			min = 30
		} else {
			minDigits, afterMin := cutDigits(afterDot)
			if len(minDigits) < 1 || len(minDigits) > 2 || afterMin != "分" {
				return 0, 0, result{}, false
			}
			min, _ = strconv.Atoi(minDigits)
		}
	}

	hour, valid := zhApplyTimeWord(rawHour, timeWord)
	if !valid {
		return 0, 0, invalidRelativeResult(
			errorInvalidTime,
			"hour and time-of-day word have no supported interpretation",
			"use an ISO date-time with an explicit date and a 24-hour clock",
		), true
	}
	if min < 0 || min > 59 {
		return 0, 0, invalidRelativeResult(
			errorInvalidTime,
			fmt.Sprintf("invalid minute %d: must be 0-59", min),
			"use minutes 0-59",
		), true
	}
	return hour, min, result{}, true
}

func cutZhClockHour(s string) (int, string, bool) {
	if digits, rest := cutDigits(s); len(digits) >= 1 && len(digits) <= 2 {
		n, _ := strconv.Atoi(digits)
		return n, rest, true
	}
	for _, entry := range [...]struct {
		text string
		hour int
	}{
		{"十二", 12},
		{"十一", 11},
		{"十", 10},
	} {
		if rest, ok := strings.CutPrefix(s, entry.text); ok {
			return entry.hour, rest, true
		}
	}
	r, size := utf8.DecodeRuneInString(s)
	if r == '两' || r == '兩' {
		return 0, "", false
	}
	if d, ok := zhDigitValue(r); ok {
		return int(d), s[size:], true
	}
	return 0, "", false
}

// zhApplyTimeWord validates the raw hour before interpreting its time-of-day word.
func zhApplyTimeWord(hour int, timeWord string) (int, bool) {
	if hour < 0 || hour > 23 {
		return 0, false
	}
	if timeWord == "" {
		return hour, true
	}
	if hour == 0 {
		return 0, false
	}
	switch timeWord {
	case "早上", "上午":
		return hour, hour < 12
	case "晚上":
		if hour == 12 {
			return 0, false
		}
	}
	if (timeWord == "下午" || timeWord == "晚上") && hour < 12 {
		hour += 12
	}
	return hour, true
}

func parseZhExtra(s string, base time.Time) (result, bool) {
	switch s {
	case "本月底":
		return dateResult(time.Date(base.Year(), base.Month()+1, 0, 0, 0, 0, 0, base.Location())), true
	case "下个月", "下個月", "上个月", "上個月":
		return invalidRelativeResult(
			errorInvalidDate,
			"month reference does not identify a calendar day",
			"provide a complete date including the day, such as 2026-02-15",
		), true
	}
	return result{}, false
}

// zhNumericValue converts a Chinese or Arabic number string to int64.
func zhNumericValue(s string) (int64, bool) {
	if s == "两" || s == "兩" {
		return 2, true
	}
	if isASCIIDigits(s) {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	}
	return zhChineseNumeral(s)
}

func zhDigitValue(r rune) (int64, bool) {
	switch r {
	case '一':
		return 1, true
	case '二', '两', '兩':
		return 2, true
	case '三':
		return 3, true
	case '四':
		return 4, true
	case '五':
		return 5, true
	case '六':
		return 6, true
	case '七':
		return 7, true
	case '八':
		return 8, true
	case '九':
		return 9, true
	default:
		return 0, false
	}
}

func zhUnitValue(r rune) int64 {
	switch r {
	case '十':
		return 10
	case '百':
		return 100
	case '千':
		return 1000
	default:
		return 0
	}
}

func zhChineseNumeral(s string) (int64, bool) {
	var total int64
	previousUnit := int64(10000)
	hasPreviousUnit := false
	hasZeroPlaceholder := false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == '零' || r == '〇' {
			if !hasPreviousUnit || hasZeroPlaceholder || i+size == len(s) {
				return 0, false
			}
			hasZeroPlaceholder = true
			i += size
			continue
		}

		coefficient := int64(1)
		unit := int64(0)
		if r == '十' {
			if hasPreviousUnit {
				return 0, false
			}
			unit = 10
			i += size
		} else {
			digit, ok := zhDigitValue(r)
			if !ok {
				return 0, false
			}
			coefficient = digit
			twoVariant := r == '两' || r == '兩'
			i += size
			if i == len(s) {
				requiresZeroPlaceholder := previousUnit > 10
				if hasPreviousUnit && (twoVariant || requiresZeroPlaceholder != hasZeroPlaceholder) {
					return 0, false
				}
				return total + coefficient, true
			}
			nextRune, nextSize := utf8.DecodeRuneInString(s[i:])
			unit = zhUnitValue(nextRune)
			if unit == 0 {
				return 0, false
			}
			if twoVariant && unit == 10 {
				return 0, false
			}
			i += nextSize
		}

		if unit >= previousUnit {
			return 0, false
		}
		if hasPreviousUnit {
			skippedUnit := previousUnit/unit > 10
			if skippedUnit != hasZeroPlaceholder {
				return 0, false
			}
		}
		total += coefficient * unit
		previousUnit = unit
		hasPreviousUnit = true
		hasZeroPlaceholder = false
	}
	return total, total > 0
}
