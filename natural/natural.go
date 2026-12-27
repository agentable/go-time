// Package natural parses controlled multi-locale relative date, time, duration,
// and period grammars on top of github.com/agentable/go-time.
package natural

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type resultKind uint8

const (
	kindNone resultKind = iota
	kindDate
	kindDateTime
	kindDuration
	kindPeriod
	kindInvalid
)

type errorKind uint8

const (
	errorNone errorKind = iota
	errorOverflow
	errorInvalidDate
	errorInvalidTime
	errorInvalidDuration
)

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

type result struct {
	kind           resultKind
	year           int
	month          time.Month
	day            int
	hour           int
	minute         int
	second         int
	nanosecond     int
	dateOffsets    []int32
	needsReference bool
	durNanos       int64
	periodYears    int32
	periodMonths   int32
	periodDays     int32
	errorKind      errorKind
	errMessage     string
	errHint        string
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

type weekPrefix struct {
	text   string
	offset int
}

type weekdayEntry struct {
	prefix string
	wd     time.Weekday
}

type weekSpec struct {
	prefixes    []weekPrefix
	weekMarkers []string // optional marker between prefix and weekday (e.g. "周"/"週", "주")
	allowSpace  bool
	weekdays    []weekdayEntry
	optSuffix   string // optional suffix after weekday stem (e.g. "日", "일")
}

type localeSpec struct {
	prefixes   []string
	caseFold   bool
	relDays    []dayEntry
	ambigDays  map[string][]int32
	week       *weekSpec
	parseDate  func(s string, base time.Time) (time.Time, string, bool)
	parseClock func(rest string) (int, int, result, bool)
	parseExtra func(s string, base time.Time) (result, bool)
	parseCount func(s string) (int64, bool) // optional custom numeric parser for compact amounts (e.g. Chinese numerals)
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

// matchesLocalePrefix matches BCP-47 locale against a 1- or 2-subtag prefix
// (e.g. "en", "zh-Hans") ASCII case-insensitively on '-' boundaries.
func matchesLocalePrefix(locale, prefix string) bool {
	if len(locale) < len(prefix) {
		return false
	}
	if !asciiEqualFold(locale[:len(prefix)], prefix) {
		return false
	}
	if len(locale) == len(prefix) {
		return true
	}
	if locale[len(prefix)] != '-' {
		return false
	}
	for part := range strings.SplitSeq(locale[len(prefix)+1:], "-") {
		if len(part) == 0 || len(part) > 8 {
			return false
		}
		for _, r := range part {
			if r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return false
			}
		}
	}
	return true
}

func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range len(a) {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// lowerInto lowers s into stack buffer buf when it fits, avoiding heap allocation
// on short inputs when the lowered string does not escape.
func lowerInto(s string, buf *[128]byte) string {
	needsFold := false
	isASCII := true
	for i := range len(s) {
		b := s[i]
		if b >= utf8.RuneSelf {
			isASCII = false
			needsFold = true
			break
		}
		if b >= 'A' && b <= 'Z' {
			needsFold = true
		}
	}
	if !needsFold {
		return s
	}
	if isASCII && len(s) <= len(buf) {
		for i := range len(s) {
			b := s[i]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			buf[i] = b
		}
		return string(buf[:len(s)])
	}
	changed := false
	n := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		lr := unicode.ToLower(r)
		if lr != r {
			changed = true
		}
		lrLen := utf8.RuneLen(lr)
		if lrLen < 0 || n+lrLen > len(buf) {
			if !changed {
				for j := i + size; j < len(s); {
					r2, sz2 := utf8.DecodeRuneInString(s[j:])
					if unicode.ToLower(r2) != r2 {
						return strings.ToLower(s)
					}
					j += sz2
				}
				return s
			}
			return strings.ToLower(s)
		}
		n += utf8.EncodeRune(buf[n:], lr)
		i += size
	}
	if !changed {
		return s
	}
	return string(buf[:n])
}

func parseWithSpec(input string, relativeTo time.Time, spec *localeSpec) (result, bool) {
	var lowerBuf [128]byte
	s := input
	if spec.caseFold {
		s = lowerInto(s, &lowerBuf)
	}
	base := midnight(relativeTo)

	if offsets, ok := spec.ambigDays[s]; ok {
		r := dateResult(base)
		r.dateOffsets = append([]int32(nil), offsets...)
		return r, true
	}

	if dateBase, rest, ok := parseDatePrefix(s, base, spec); ok {
		if rest == "" {
			return dateResult(dateBase), true
		}
		if spec.parseClock != nil {
			hour, min, errRes, matched := spec.parseClock(rest)
			if matched {
				if errRes.kind == kindInvalid {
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
	return result{}, false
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
	if spec.week != nil {
		if t, rest, ok := parseWeekSpec(s, base, spec.week); ok {
			return t, rest, true
		}
	}
	if spec.parseDate != nil {
		return spec.parseDate(s, base)
	}
	return time.Time{}, "", false
}

func parseWeekSpec(s string, base time.Time, ws *weekSpec) (time.Time, string, bool) {
	var weekOffset int
	var rest string
	matchedPrefix := false
	for _, p := range ws.prefixes {
		if after, ok := strings.CutPrefix(s, p.text); ok {
			weekOffset = p.offset
			rest = after
			matchedPrefix = true
			break
		}
	}
	if !matchedPrefix {
		return time.Time{}, "", false
	}
	if ws.allowSpace {
		rest = skipSpaces(rest)
	}
	if len(ws.weekMarkers) > 0 {
		matchedMarker := false
		for _, m := range ws.weekMarkers {
			if after, ok := strings.CutPrefix(rest, m); ok {
				rest = after
				matchedMarker = true
				break
			}
		}
		if !matchedMarker {
			return time.Time{}, "", false
		}
		if ws.allowSpace {
			rest = skipSpaces(rest)
		}
	}
	for _, entry := range ws.weekdays {
		if after, ok := strings.CutPrefix(rest, entry.prefix); ok {
			if ws.optSuffix != "" {
				after, _ = strings.CutPrefix(after, ws.optSuffix)
			}
			return calendarWeekDate(base, weekOffset, entry.wd), after, true
		}
	}
	return time.Time{}, "", false
}

func parseSpecAmount(s string, spec *localeSpec) (result, bool) {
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
			if r, ok := parseCompactAmount(s, rule.marker, rule.past, rule.allowSpace, spec.units, spec.parseCount); ok {
				return r, true
			}
		}
	}
	return result{}, false
}

func parseDualAmount(s string, spec *localeSpec) (result, bool) {
	dir, rest := cutWord(s)
	if rest == "" {
		return result{}, false
	}
	var n int64
	switch dir {
	case spec.dualFuture:
		n = 2
	case spec.dualPast:
		n = -2
	default:
		return result{}, false
	}
	word, tail := cutWord(rest)
	if tail != "" {
		return result{}, false
	}
	if u, ok := spec.dualUnits[word]; ok {
		return relativeUnitResult(u, n), true
	}
	return result{}, false
}

func parsePrefixNumUnit(s, prefix string, past bool, units map[string]unitKind) (result, bool) {
	rest, ok := cutWordsPrefix(s, prefix)
	if !ok || rest == "" {
		return result{}, false
	}
	numStr, rest := cutWord(rest)
	unitWord, tail := cutWord(rest)
	if tail != "" || !isASCIIDigits(numStr) {
		return result{}, false
	}
	u, ok := units[unitWord]
	if !ok {
		return result{}, false
	}
	return relativeCountResult(numStr, past, u), true
}

func parseNumUnitSuffix(s, suffix string, past bool, units map[string]unitKind) (result, bool) {
	numStr, rest := cutWord(s)
	if !isASCIIDigits(numStr) || rest == "" {
		return result{}, false
	}
	unitWord, rest := cutWord(rest)
	if rest == "" {
		return result{}, false
	}
	tailWord, extra := cutWord(rest)
	if extra != "" || tailWord != suffix {
		return result{}, false
	}
	u, ok := units[unitWord]
	if !ok {
		return result{}, false
	}
	return relativeCountResult(numStr, past, u), true
}

func parseCompactAmount(s, dir string, past, allowSpace bool, units map[string]unitKind, parseCount func(string) (int64, bool)) (result, bool) {
	beforeDir, ok := strings.CutSuffix(s, dir)
	if !ok {
		return result{}, false
	}
	if allowSpace {
		beforeDir = trimRightSpaces(beforeDir)
	}
	if parseCount != nil {
		// Suffix-match longest unit name so non-ASCII numerals (e.g. "一百零一分钟") separate cleanly.
		bestUnit := unitNone
		bestLen := 0
		numStr := ""
		for unitText, u := range units {
			if len(unitText) > bestLen {
				if prefix, cut := strings.CutSuffix(beforeDir, unitText); cut {
					bestLen = len(unitText)
					bestUnit = u
					numStr = prefix
				}
			}
		}
		if bestUnit == unitNone || numStr == "" {
			return result{}, false
		}
		if allowSpace {
			numStr = trimRightSpaces(numStr)
		}
		n, ok := parseCount(numStr)
		if !ok {
			if isASCIIDigits(numStr) {
				return invalidResult(errorOverflow, "relative count overflows int64", "use a smaller count"), true
			}
			return result{}, false
		}
		if past {
			n = -n
		}
		return relativeUnitResult(bestUnit, n), true
	}

	digits, rest := cutDigits(beforeDir)
	if digits == "" {
		return result{}, false
	}
	if allowSpace {
		rest = skipSpaces(rest)
	}
	u, ok := units[rest]
	if !ok {
		return result{}, false
	}
	return relativeCountResult(digits, past, u), true
}

func relativeCountResult(digits string, past bool, u unitKind) result {
	n, ok := parseRelativeCount(digits, past)
	if !ok {
		return invalidResult(errorOverflow, "relative count overflows int64", "use a smaller count")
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

func dateResult(t time.Time) result {
	return result{
		kind:           kindDate,
		year:           t.Year(),
		month:          t.Month(),
		day:            t.Day(),
		needsReference: true,
	}
}

func durationResult(nanos int64) result {
	return result{
		kind:     kindDuration,
		durNanos: nanos,
	}
}

func periodResult(years, months, days int32) result {
	return result{
		kind:         kindPeriod,
		periodYears:  years,
		periodMonths: months,
		periodDays:   days,
	}
}

func invalidResult(kind errorKind, message, hint string) result {
	return result{
		kind:       kindInvalid,
		errorKind:  kind,
		errMessage: message,
		errHint:    hint,
	}
}

func invalidRelativeResult(kind errorKind, message, hint string) result {
	r := invalidResult(kind, message, hint)
	r.needsReference = true
	return r
}

func datetimeAt(dateBase time.Time, hour, min int) result {
	return result{
		kind:           kindDateTime,
		year:           dateBase.Year(),
		month:          dateBase.Month(),
		day:            dateBase.Day(),
		hour:           hour,
		minute:         min,
		needsReference: true,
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
func parseCJKClock(rest, connector, amMark, pmMark, hourSep, minSep string, allowSpace bool) (hour, min int, errRes result, ok bool) {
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
		return 0, 0, result{}, false
	}
	afterSep, hasHourSep := strings.CutPrefix(afterHour, hourSep)
	if !hasHourSep {
		return 0, 0, result{}, false
	}
	min = 0
	if afterSep != "" {
		rem := afterSep
		if allowSpace {
			rem = skipSpaces(rem)
		}
		minDigits, afterMin := cutDigits(rem)
		if len(minDigits) < 1 || len(minDigits) > 2 {
			return 0, 0, result{}, false
		}
		tail, hasMinSep := strings.CutPrefix(afterMin, minSep)
		if !hasMinSep || tail != "" {
			return 0, 0, result{}, false
		}
		min, _ = strconv.Atoi(minDigits)
	}
	rawHour, _ := strconv.Atoi(hourDigits)
	hour, validPeriod := applyHourPeriod(rawHour, marker, amMark, pmMark)
	if !validPeriod || hour < 0 || hour > 23 {
		return 0, 0, invalidRelativeResult(
			errorInvalidTime,
			fmt.Sprintf("invalid hour %d", rawHour),
			fmt.Sprintf("use 0-12 with %s/%s, or 0-23 without a day-period marker", amMark, pmMark),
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

func relativeUnitResult(unit unitKind, n int64) result {
	switch unit {
	case unitDay, unitMonth, unitYear:
		return checkedPeriodComponent(unit, n)
	case unitWeek:
		days, ok := checkedMulInt64(n, 7)
		if !ok {
			return invalidResult(errorOverflow, "calendar week count overflows int32 days", "use a smaller week count")
		}
		return checkedPeriodComponent(unitDay, days)
	case unitSecond, unitMinute, unitHour:
		nanos, ok := checkedMulInt64(canonicalNanos(unit), n)
		if !ok {
			return invalidResult(errorOverflow, "duration overflows nanoseconds", "use a smaller duration")
		}
		return durationResult(nanos)
	default:
		return invalidResult(errorInvalidDuration, "unknown relative unit", "use second, minute, hour, day, week, month, or year")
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

func checkedPeriodComponent(unit unitKind, n int64) result {
	if n < math.MinInt32 || n > math.MaxInt32 {
		switch unit {
		case unitYear:
			return invalidResult(errorOverflow, "calendar year count overflows int32", "use a smaller year count")
		case unitMonth:
			return invalidResult(errorOverflow, "calendar month count overflows int32", "use a smaller month count")
		default:
			return invalidResult(errorOverflow, "calendar day count overflows int32", "use a smaller day count")
		}
	}
	v := int32(n)
	switch unit {
	case unitYear:
		return periodResult(v, 0, 0)
	case unitMonth:
		return periodResult(0, v, 0)
	default:
		return periodResult(0, 0, v)
	}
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
