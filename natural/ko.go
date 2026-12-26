package natural

import "time"

var koSpec = localeSpec{
	prefixes: []string{"ko"},
	relDays: []dayEntry{
		{"오늘", 0},
		{"내일", 1},
		{"모레", 2},
		{"어제", -1},
		{"그제", -2},
	},
	week: &weekSpec{
		prefixes: []weekPrefix{
			{"다음", 1},
			{"이번", 0},
			{"지난", -1},
		},
		weekMarkers: []string{"주"},
		allowSpace:  true,
		weekdays: []weekdayEntry{
			{"월요", time.Monday},
			{"화요", time.Tuesday},
			{"수요", time.Wednesday},
			{"목요", time.Thursday},
			{"금요", time.Friday},
			{"토요", time.Saturday},
			{"일요", time.Sunday},
		},
		optSuffix: "일",
	},
	parseClock: func(rest string) (int, int, result, bool) {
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
