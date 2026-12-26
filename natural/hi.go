package natural

var hiSpec = localeSpec{
	prefixes: []string{"hi"},
	relDays: []dayEntry{
		{"आज", 0},
	},
	ambigDays: map[string][]int32{
		"कल":    {-1, 1},
		"परसों": {-2, 2},
	},
	units: map[string]unitKind{
		"सेकंड":  unitSecond,
		"मिनट":   unitMinute,
		"घंटे":   unitHour,
		"घंटा":   unitHour,
		"दिन":    unitDay,
		"सप्ताह": unitWeek,
		"हफ्ते":  unitWeek,
		"महीने":  unitMonth,
		"महीना":  unitMonth,
		"साल":    unitYear,
		"वर्ष":   unitYear,
	},
	amounts: []amountRule{
		{kind: amountNumUnitSuffix, marker: "में", past: false},
		{kind: amountNumUnitSuffix, marker: "बाद", past: false},
		{kind: amountNumUnitSuffix, marker: "पहले", past: true},
	},
}
