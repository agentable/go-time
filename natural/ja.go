package natural

import "time"

var jaSpec = localeSpec{
	prefixes: []string{"ja"},
	relDays: []dayEntry{
		{"明後日", 2},
		{"一昨日", -2},
		{"今日", 0},
		{"明日", 1},
		{"昨日", -1},
	},
	week: &weekSpec{
		prefixes: []weekPrefix{
			{"来週", 1},
			{"今週", 0},
			{"先週", -1},
		},
		weekdays: []weekdayEntry{
			{"月曜", time.Monday},
			{"火曜", time.Tuesday},
			{"水曜", time.Wednesday},
			{"木曜", time.Thursday},
			{"金曜", time.Friday},
			{"土曜", time.Saturday},
			{"日曜", time.Sunday},
		},
		optSuffix: "日",
	},
	parseClock: func(rest string) (int, int, result, bool) {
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
