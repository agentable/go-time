package natural

import (
	"strings"
	"time"
)

var koSpec = localeSpec{
	prefixes: []string{"ko"},
	relDays: []dayEntry{
		{"오늘", 0},
		{"내일", 1},
		{"모레", 2},
		{"어제", -1},
		{"그제", -2},
	},
	parseDate: parseKoWeekPrefix,
	parseClock: func(rest string) (int, int, Result, bool) {
		return parseCJKClock(rest, "", "오전", "오후", "시", "분", true)
	},
	units: map[string]unitKind{
		"초":  unitSecond,
		"분":  unitMinute,
		"시간": unitHour,
		"일":  unitDay,
		"주":  unitWeek,
		"달":  unitMonth,
		"년":  unitYear,
	},
	amounts: []amountRule{
		{kind: amountCompact, marker: "후", past: false, allowSpace: true},
		{kind: amountCompact, marker: "전", past: true, allowSpace: true},
	},
}

func parseKoWeekPrefix(s string, base time.Time) (time.Time, string, bool) {
	var weekOffset int
	var rest string
	switch {
	case strings.HasPrefix(s, "다음"):
		weekOffset, rest = 1, s[len("다음"):]
	case strings.HasPrefix(s, "이번"):
		weekOffset, rest = 0, s[len("이번"):]
	case strings.HasPrefix(s, "지난"):
		weekOffset, rest = -1, s[len("지난"):]
	default:
		return time.Time{}, "", false
	}
	rest = skipSpaces(rest)
	rest, ok := strings.CutPrefix(rest, "주")
	if !ok {
		return time.Time{}, "", false
	}
	rest = skipSpaces(rest)
	wd, afterWd, ok := cutKoWeekday(rest)
	if !ok {
		return time.Time{}, "", false
	}
	return calendarWeekDate(base, weekOffset, wd), afterWd, true
}

func cutKoWeekday(s string) (time.Weekday, string, bool) {
	for _, entry := range [...]struct {
		prefix string
		wd     time.Weekday
	}{
		{"월요", time.Monday},
		{"화요", time.Tuesday},
		{"수요", time.Wednesday},
		{"목요", time.Thursday},
		{"금요", time.Friday},
		{"토요", time.Saturday},
		{"일요", time.Sunday},
	} {
		if rest, ok := strings.CutPrefix(s, entry.prefix); ok {
			rest, _ = strings.CutPrefix(rest, "일")
			return entry.wd, rest, true
		}
	}
	return 0, "", false
}
