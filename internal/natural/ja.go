package natural

import (
	"strings"
	"time"
)

var jaSpec = localeSpec{
	prefixes: []string{"ja"},
	relDays: []dayEntry{
		{"明後日", 2},
		{"一昨日", -2},
		{"今日", 0},
		{"明日", 1},
		{"昨日", -1},
	},
	parseDate: parseJaWeekPrefix,
	parseClock: func(rest string) (int, int, Result, bool) {
		return parseCJKClock(rest, "の", "午前", "午後", "時", "分", false)
	},
	units: map[string]unitKind{
		"秒":  unitSecond,
		"分":  unitMinute,
		"時間": unitHour,
		"日":  unitDay,
		"週":  unitWeek,
		"ヶ月": unitMonth,
		"年":  unitYear,
	},
	amounts: []amountRule{
		{kind: amountCompact, marker: "後", past: false, allowSpace: false},
		{kind: amountCompact, marker: "前", past: true, allowSpace: false},
	},
}

func parseJaWeekPrefix(s string, base time.Time) (time.Time, string, bool) {
	var weekOffset int
	var rest string
	switch {
	case strings.HasPrefix(s, "来週"):
		weekOffset, rest = 1, s[len("来週"):]
	case strings.HasPrefix(s, "今週"):
		weekOffset, rest = 0, s[len("今週"):]
	case strings.HasPrefix(s, "先週"):
		weekOffset, rest = -1, s[len("先週"):]
	default:
		return time.Time{}, "", false
	}
	wd, afterWd, ok := cutJaWeekday(rest)
	if !ok {
		return time.Time{}, "", false
	}
	return calendarWeekDate(base, weekOffset, wd), afterWd, true
}

func cutJaWeekday(s string) (time.Weekday, string, bool) {
	for _, entry := range [...]struct {
		prefix string
		wd     time.Weekday
	}{
		{"月曜", time.Monday},
		{"火曜", time.Tuesday},
		{"水曜", time.Wednesday},
		{"木曜", time.Thursday},
		{"金曜", time.Friday},
		{"土曜", time.Saturday},
		{"日曜", time.Sunday},
	} {
		if rest, ok := strings.CutPrefix(s, entry.prefix); ok {
			rest, _ = strings.CutPrefix(rest, "日")
			return entry.wd, rest, true
		}
	}
	return 0, "", false
}
