// Package natural parses controlled multi-locale relative date, time, duration, and period grammars.
package natural

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Kind identifies the category of a natural language parse result.
type Kind uint8

const (
	// KindNone indicates that the input was not recognized as a natural expression.
	KindNone Kind = iota
	// KindDate indicates a calendar date (Year, Month, Day).
	KindDate
	// KindDateTime indicates a local date and clock time (Year..Nanosecond).
	KindDateTime
	// KindDuration indicates an exact nanosecond duration (DurNanos).
	KindDuration
	// KindPeriod indicates a calendar period (PeriodYears, PeriodMonths, PeriodDays).
	KindPeriod
	// KindInvalid indicates a recognized natural expression that violates domain bounds.
	KindInvalid
)

// ErrorKind identifies the structured failure category for KindInvalid results.
type ErrorKind uint8

const (
	// ErrorNone indicates no error.
	ErrorNone ErrorKind = iota
	// ErrorOverflow indicates numeric or calendar range overflow.
	ErrorOverflow
	// ErrorInvalidDate indicates an invalid or incomplete calendar date.
	ErrorInvalidDate
	// ErrorInvalidTime indicates an invalid clock time.
	ErrorInvalidTime
	// ErrorInvalidDuration indicates an invalid relative duration unit or value.
	ErrorInvalidDuration
)

// unitKind is the closed set of relative time/calendar units supported by natural grammars.
type unitKind uint8

const (
	unitNone unitKind = iota
	unitSecond
	unitMinute
	unitHour
	unitDay
	unitWeek
	unitMonth
	unitYear
)

// Context provides the locale and civil reference date for natural language parsing.
type Context struct {
	// Locale is the BCP 47 tag string (e.g. "en", "zh-Hans", "ja", "fr").
	Locale string
	// RelativeTo is the reference instant's civil date carried in UTC.
	RelativeTo time.Time
}

// Result holds the raw civil components extracted by a natural language parser.
type Result struct {
	Kind           Kind
	Year           int
	Month          time.Month
	Day            int
	Hour           int
	Minute         int
	Second         int
	Nanosecond     int
	DateOffsets    []int32
	NeedsReference bool
	DurNanos       int64
	PeriodYears    int32
	PeriodMonths   int32
	PeriodDays     int32
	ErrorKind      ErrorKind
	ErrMessage     string
	ErrHint        string
}

type dayEntry struct {
	word   string
	offset int
}

type amountKind uint8

const (
	amountPrefixNumUnit amountKind = iota
	amountNumUnitSuffix
	amountCompact
)

type amountRule struct {
	kind       amountKind
	marker     string
	past       bool
	allowSpace bool
}

type localeSpec struct {
	prefixes   []string
	caseFold   bool
	relDays    []dayEntry
	ambigDays  map[string][]int32
	parseDate  func(s string, base time.Time) (time.Time, string, bool)
	parseClock func(rest string) (int, int, Result, bool)
	parseExtra func(s string, base time.Time) (Result, bool)
	units      map[string]unitKind
	dualUnits  map[string]unitKind
	dualFuture string
	dualPast   string
	amounts    []amountRule
}

var allLocaleSpecs = []*localeSpec{
	&enSpec,
	&zhSpec,
	&jaSpec,
	&koSpec,
	&arSpec,
	&hiSpec,
	&frSpec,
	&deSpec,
	&esSpec,
	&ptSpec,
	&ruSpec,
}

func lookupLocale(locale string) *localeSpec {
	if locale == "" {
		return nil
	}
	for _, spec := range allLocaleSpecs {
		for _, prefix := range spec.prefixes {
			if matchesLocalePrefix(locale, prefix) {
				return spec
			}
		}
	}
	return nil
}

// SupportsLocale reports whether locale activates a supported natural grammar.
func SupportsLocale(locale string) bool {
	return lookupLocale(locale) != nil
}

// Parse dispatches to the locale-appropriate grammar without ambient state.
func Parse(input string, ctx Context) (Result, bool) {
	input = strings.TrimSpace(input)
	if input == "" || ctx.Locale == "" {
		return Result{}, false
	}
	spec := lookupLocale(ctx.Locale)
	if spec == nil {
		return Result{}, false
	}
	return parseWithSpec(input, ctx, spec)
}

func parseWithSpec(input string, ctx Context, spec *localeSpec) (Result, bool) {
	s := input
	if spec.caseFold {
		s = strings.ToLower(s)
	}
	base := midnight(ctx.RelativeTo)

	if offsets, ok := spec.ambigDays[s]; ok {
		r := dateResult(base)
		r.DateOffsets = append([]int32(nil), offsets...)
		return r, true
	}

	if dateBase, rest, ok := parseDatePrefix(s, base, spec); ok {
		if rest == "" {
			return dateResult(dateBase), true
		}
		if spec.parseClock != nil {
			hour, min, errRes, matched := spec.parseClock(rest)
			if matched {
				if errRes.Kind == KindInvalid {
					return errRes, true
				}
				return datetimeAt(dateBase, hour, min), true
			}
		}
	}

	if r, ok := parseSpecAmount(s, spec); ok {
		return r, true
	}
	if spec.parseExtra != nil {
		if r, ok := spec.parseExtra(s, base); ok {
			return r, true
		}
	}
	return Result{}, false
}

func parseDatePrefix(s string, base time.Time, spec *localeSpec) (time.Time, string, bool) {
	for _, entry := range spec.relDays {
		rest, ok := strings.CutPrefix(s, entry.word)
		if !ok {
			continue
		}
		if rest == "" || spec.parseClock != nil {
			// For space-delimited scripts (caseFold locales like en), require whitespace after the day word.
			if rest != "" && spec.caseFold && !isASCIISpace(rest[0]) {
				continue
			}
			return base.AddDate(0, 0, entry.offset), rest, true
		}
	}
	if spec.parseDate != nil {
		return spec.parseDate(s, base)
	}
	return time.Time{}, "", false
}

func parseSpecAmount(s string, spec *localeSpec) (Result, bool) {
	if len(spec.dualUnits) > 0 {
		if r, ok := parseDualAmount(s, spec); ok {
			return r, true
		}
	}
	for _, rule := range spec.amounts {
		switch rule.kind {
		case amountPrefixNumUnit:
			if r, ok := parsePrefixNumUnit(s, rule.marker, rule.past, spec.units); ok {
				return r, true
			}
		case amountNumUnitSuffix:
			if r, ok := parseNumUnitSuffix(s, rule.marker, rule.past, spec.units); ok {
				return r, true
			}
		case amountCompact:
			if r, ok := parseCompactAmount(s, rule.marker, rule.past, rule.allowSpace, spec.units); ok {
				return r, true
			}
		}
	}
	return Result{}, false
}

func parseDualAmount(s string, spec *localeSpec) (Result, bool) {
	dir, rest := cutWord(s)
	if rest == "" {
		return Result{}, false
	}
	var n int64
	switch dir {
	case spec.dualFuture:
		n = 2
	case spec.dualPast:
		n = -2
	default:
		return Result{}, false
	}
	word, tail := cutWord(rest)
	if tail != "" {
		return Result{}, false
	}
	if u, ok := spec.dualUnits[word]; ok {
		return relativeUnitResult(u, n), true
	}
	return Result{}, false
}

func parsePrefixNumUnit(s, prefix string, past bool, units map[string]unitKind) (Result, bool) {
	rest, ok := cutWordsPrefix(s, prefix)
	if !ok || rest == "" {
		return Result{}, false
	}
	numStr, rest := cutWord(rest)
	unitWord, tail := cutWord(rest)
	if tail != "" || !isASCIIDigits(numStr) {
		return Result{}, false
	}
	u, ok := units[unitWord]
	if !ok {
		return Result{}, false
	}
	return relativeCountResult(numStr, past, u), true
}

func parseNumUnitSuffix(s, suffix string, past bool, units map[string]unitKind) (Result, bool) {
	numStr, rest := cutWord(s)
	if !isASCIIDigits(numStr) || rest == "" {
		return Result{}, false
	}
	unitWord, rest := cutWord(rest)
	if rest == "" {
		return Result{}, false
	}
	tailWord, extra := cutWord(rest)
	if extra != "" || tailWord != suffix {
		return Result{}, false
	}
	u, ok := units[unitWord]
	if !ok {
		return Result{}, false
	}
	return relativeCountResult(numStr, past, u), true
}

func parseCompactAmount(s, dir string, past, allowSpace bool, units map[string]unitKind) (Result, bool) {
	beforeDir, ok := strings.CutSuffix(s, dir)
	if !ok {
		return Result{}, false
	}
	if allowSpace {
		beforeDir = trimRightSpaces(beforeDir)
	}
	digits, rest := cutDigits(beforeDir)
	if digits == "" {
		return Result{}, false
	}
	if allowSpace {
		rest = skipSpaces(rest)
	}
	u, ok := units[rest]
	if !ok {
		return Result{}, false
	}
	return relativeCountResult(digits, past, u), true
}

func relativeCountResult(digits string, past bool, u unitKind) Result {
	n, ok := parseRelativeCount(digits, past)
	if !ok {
		return invalidResult(ErrorOverflow, "relative count overflows int64", "use a smaller count")
	}
	return relativeUnitResult(u, n)
}

func parseRelativeCount(digits string, neg bool) (int64, bool) {
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}

func matchesLocalePrefix(locale, prefix string) bool {
	if locale == prefix {
		return true
	}
	rest, ok := strings.CutPrefix(locale, prefix)
	return ok && strings.HasPrefix(rest, "-")
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func skipSpaces(s string) string {
	i := 0
	for i < len(s) && isASCIISpace(s[i]) {
		i++
	}
	return s[i:]
}

func trimRightSpaces(s string) string {
	i := len(s)
	for i > 0 && isASCIISpace(s[i-1]) {
		i--
	}
	return s[:i]
}

// cutWord splits off the first non-space token and returns the remaining trimmed tail.
func cutWord(s string) (word, rest string) {
	s = skipSpaces(s)
	i := 0
	for i < len(s) && !isASCIISpace(s[i]) {
		i++
	}
	return s[:i], skipSpaces(s[i:])
}

// cutWordsPrefix matches one or more space-separated prefix words followed by whitespace.
func cutWordsPrefix(s, prefix string) (string, bool) {
	for prefix != "" {
		want, remPrefix := cutWord(prefix)
		got, remS := cutWord(s)
		if got != want {
			return "", false
		}
		// Ensure whitespace existed after the matched prefix word before the next token.
		if remS == "" {
			return "", false
		}
		prefix = remPrefix
		s = remS
	}
	return s, true
}

func cutDigits(s string) (digits, rest string) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i], s[i:]
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// midnight returns the reference's civil date in the UTC carrier location.
func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// nextWeekday returns the next occurrence of wd strictly after base.
func nextWeekday(base time.Time, wd time.Weekday) time.Time {
	diff := int(wd) - int(base.Weekday())
	if diff <= 0 {
		diff += 7
	}
	return base.AddDate(0, 0, diff)
}

// thisWeekday returns the occurrence of wd in the Mon-Sun week containing base.
func thisWeekday(base time.Time, wd time.Weekday) time.Time {
	daysFromMon := int(base.Weekday()) - int(time.Monday)
	if daysFromMon < 0 {
		daysFromMon += 7
	}
	monday := base.AddDate(0, 0, -daysFromMon)
	daysToWd := int(wd) - int(time.Monday)
	if daysToWd < 0 {
		daysToWd += 7
	}
	return monday.AddDate(0, 0, daysToWd)
}

// lastWeekday returns the most recent past occurrence of wd before base.
func lastWeekday(base time.Time, wd time.Weekday) time.Time {
	diff := int(base.Weekday()) - int(wd)
	if diff <= 0 {
		diff += 7
	}
	return base.AddDate(0, 0, -diff)
}

// calendarWeekDate returns wd in the Mon-Sun week offset by weekOffset (-1, 0, +1).
func calendarWeekDate(base time.Time, weekOffset int, wd time.Weekday) time.Time {
	return thisWeekday(base, wd).AddDate(0, 0, weekOffset*7)
}

func dateResult(t time.Time) Result {
	return Result{
		Kind:           KindDate,
		Year:           t.Year(),
		Month:          t.Month(),
		Day:            t.Day(),
		NeedsReference: true,
	}
}

func durationResult(nanos int64) Result {
	return Result{
		Kind:     KindDuration,
		DurNanos: nanos,
	}
}

func periodResult(years, months, days int32) Result {
	return Result{
		Kind:         KindPeriod,
		PeriodYears:  years,
		PeriodMonths: months,
		PeriodDays:   days,
	}
}

func invalidResult(kind ErrorKind, message, hint string) Result {
	return Result{
		Kind:       KindInvalid,
		ErrorKind:  kind,
		ErrMessage: message,
		ErrHint:    hint,
	}
}

func invalidRelativeResult(kind ErrorKind, message, hint string) Result {
	r := invalidResult(kind, message, hint)
	r.NeedsReference = true
	return r
}

func datetimeAt(dateBase time.Time, hour, min int) Result {
	return Result{
		Kind:           KindDateTime,
		Year:           dateBase.Year(),
		Month:          dateBase.Month(),
		Day:            dateBase.Day(),
		Hour:           hour,
		Minute:         min,
		NeedsReference: true,
	}
}

// applyHourPeriod converts a 12-hour clock value to 0-23 using AM/PM markers.
// Returns (0, false) when marker is set and hour exceeds 12.
func applyHourPeriod(hour int, marker, amMark, pmMark string) (int, bool) {
	if marker != "" && (hour < 0 || hour > 12) {
		return 0, false
	}
	switch marker {
	case amMark:
		if hour == 12 {
			return 0, true
		}
		return hour, true
	case pmMark:
		if hour < 12 {
			return hour + 12, true
		}
		return hour, true
	default:
		return hour, true
	}
}

// parseCJKClock parses Japanese ("の?[午前|午後]H時[M分]") or Korean ("\s*[오전|오후]\s*H시[\s*M분]") clocks.
func parseCJKClock(rest, connector, amMark, pmMark, hourSep, minSep string, allowSpace bool) (hour, min int, errRes Result, ok bool) {
	s := rest
	if allowSpace {
		s = skipSpaces(s)
	}
	if connector != "" {
		s, _ = strings.CutPrefix(s, connector)
	}
	marker := ""
	if trimmed, matched := strings.CutPrefix(s, amMark); matched {
		marker = amMark
		s = trimmed
	} else if trimmed, matched := strings.CutPrefix(s, pmMark); matched {
		marker = pmMark
		s = trimmed
	}
	if allowSpace {
		s = skipSpaces(s)
	}
	hourDigits, afterHour := cutDigits(s)
	if len(hourDigits) < 1 || len(hourDigits) > 2 {
		return 0, 0, Result{}, false
	}
	afterSep, hasHourSep := strings.CutPrefix(afterHour, hourSep)
	if !hasHourSep {
		return 0, 0, Result{}, false
	}
	min = 0
	if afterSep != "" {
		rem := afterSep
		if allowSpace {
			rem = skipSpaces(rem)
		}
		minDigits, afterMin := cutDigits(rem)
		if len(minDigits) < 1 || len(minDigits) > 2 {
			return 0, 0, Result{}, false
		}
		tail, hasMinSep := strings.CutPrefix(afterMin, minSep)
		if !hasMinSep || tail != "" {
			return 0, 0, Result{}, false
		}
		min, _ = strconv.Atoi(minDigits)
	}
	rawHour, _ := strconv.Atoi(hourDigits)
	hour, validPeriod := applyHourPeriod(rawHour, marker, amMark, pmMark)
	if !validPeriod || hour < 0 || hour > 23 {
		return 0, 0, invalidRelativeResult(
			ErrorInvalidTime,
			fmt.Sprintf("invalid hour %d", rawHour),
			fmt.Sprintf("use 0-12 with %s/%s, or 0-23 without a day-period marker", amMark, pmMark),
		), true
	}
	if min < 0 || min > 59 {
		return 0, 0, invalidRelativeResult(
			ErrorInvalidTime,
			fmt.Sprintf("invalid minute %d: must be 0-59", min),
			"use minutes 0-59",
		), true
	}
	return hour, min, Result{}, true
}

func relativeUnitResult(unit unitKind, n int64) Result {
	switch unit {
	case unitDay:
		return checkedPeriodDays(n)
	case unitWeek:
		days, ok := checkedMulInt64(n, 7)
		if !ok {
			return invalidResult(ErrorOverflow, "calendar week count overflows int32 days", "use a smaller week count")
		}
		return checkedPeriodDays(days)
	case unitMonth:
		return checkedPeriodMonths(n)
	case unitYear:
		return checkedPeriodYears(n)
	case unitSecond, unitMinute, unitHour:
		nanos, ok := checkedMulInt64(canonicalNanos(unit), n)
		if !ok {
			return invalidResult(ErrorOverflow, "duration overflows nanoseconds", "use a smaller duration")
		}
		return durationResult(nanos)
	default:
		return invalidResult(ErrorInvalidDuration, "unknown relative unit", "use second, minute, hour, day, week, month, or year")
	}
}

func canonicalNanos(unit unitKind) int64 {
	switch unit {
	case unitSecond:
		return int64(time.Second)
	case unitMinute:
		return int64(time.Minute)
	case unitHour:
		return int64(time.Hour)
	default:
		return int64(time.Second)
	}
}

func checkedPeriodYears(n int64) Result {
	if n < math.MinInt32 || n > math.MaxInt32 {
		return invalidResult(ErrorOverflow, "calendar year count overflows int32", "use a smaller year count")
	}
	return periodResult(int32(n), 0, 0)
}

func checkedPeriodMonths(n int64) Result {
	if n < math.MinInt32 || n > math.MaxInt32 {
		return invalidResult(ErrorOverflow, "calendar month count overflows int32", "use a smaller month count")
	}
	return periodResult(0, int32(n), 0)
}

func checkedPeriodDays(n int64) Result {
	if n < math.MinInt32 || n > math.MaxInt32 {
		return invalidResult(ErrorOverflow, "calendar day count overflows int32", "use a smaller day count")
	}
	return periodResult(0, 0, int32(n))
}

func checkedMulInt64(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	result := a * b
	if (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) {
		return 0, false
	}
	if result/a != b {
		return 0, false
	}
	return result, true
}
