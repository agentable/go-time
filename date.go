package gotime

import (
	"cmp"
	"fmt"
	"time"
)

// Date is a valid Gregorian calendar date (years 0000..9999) without time or
// timezone information. The zero value represents 0001-01-01, matching
// [Instant], [DateTime], and Go's [time.Time].
type Date struct {
	yearOff  int16 // year - 1 (0 => year 0001, -1 => year 0000, 9998 => year 9999)
	monthOff uint8 // month - 1 (0..11 => Jan..Dec)
	dayOff   uint8 // day - 1 (0..30 => 1..31)
}

// NewDate creates a Date from year, month, and day components.
func NewDate(year int, month time.Month, day int) (Date, error) {
	if msg := validateDateComponents(year, int(month), day); msg != "" {
		return Date{}, newTimeError(
			ErrInvalidDate,
			msg,
			fmt.Sprintf("year=%d month=%d day=%d", year, month, day),
			"provide a real calendar date, e.g. 2026-03-27",
		)
	}
	return dateFromComponents(year, month, day), nil
}

func dateFromComponents(year int, month time.Month, day int) Date {
	return Date{
		yearOff:  int16(year - 1),  //nolint:gosec // Callers validate year in 0..9999.
		monthOff: uint8(month - 1), //nolint:gosec // Callers validate month in 1..12.
		dayOff:   uint8(day - 1),   //nolint:gosec // Callers validate day in 1..31.
	}
}

// DateFromStd extracts the date from a time.Time using its location.
// It returns ErrOverflow when the projected year is outside 0000..9999.
func DateFromStd(t time.Time) (Date, error) {
	// Time.Date narrows the year to int. On 32-bit systems a distant year
	// can wrap into the civil range, so check local seconds first.
	_, offset := t.Zone()
	utc := InstantFromStd(t).sec
	local := utc + int64(offset)
	if local < minWireSec || local > maxWireSec ||
		(offset > 0 && local < utc) || (offset < 0 && local > utc) {
		return Date{}, newTimeError(
			ErrOverflow,
			"date year is outside the supported civil domain",
			fmt.Sprintf("secondsSinceYearOne=%d offset=%d", utc, offset),
			"use a time whose projected year is between 0000 and 9999",
		)
	}
	return civilFromDays(divFloor64(local, 86400) + civilEpoch01), nil
}

func dateFromTimeTrusted(t time.Time) Date {
	return dateFromComponents(t.Date())
}

// Year returns the year component (0..9999).
func (d Date) Year() int { return int(d.yearOff) + 1 }

// Month returns the month component (January..December).
func (d Date) Month() time.Month { return time.Month(d.monthOff) + 1 }

// Day returns the day of the month (1..31).
func (d Date) Day() int { return int(d.dayOff) + 1 }

// IsZero reports whether d is the zero value (0001-01-01).
func (d Date) IsZero() bool { return d.yearOff == 0 && d.monthOff == 0 && d.dayOff == 0 }

// Equal reports whether d and other represent the same calendar date.
func (d Date) Equal(other Date) bool {
	return d == other
}

// Before reports whether d is before other.
func (d Date) Before(other Date) bool { return d.Compare(other) < 0 }

// After reports whether d is after other.
func (d Date) After(other Date) bool { return d.Compare(other) > 0 }

// Add returns a new Date advanced by p (calendar arithmetic).
// Month/year arithmetic applies end-of-month clamping. To move back, pass a
// negative Period literal or handle the error returned by Period.Negate.
// Add returns ErrOverflow when the result would leave the supported 0000..9999
// civil year domain.
func (d Date) Add(p Period) (Date, error) {
	monthIndex := int64(d.monthOff) + int64(p.Months)
	year := int64(d.Year()) + int64(p.Years) + monthIndex/12
	monthIndex %= 12
	if monthIndex < 0 {
		monthIndex += 12
		year--
	}

	month := time.Month(monthIndex + 1)
	day := min(d.Day(), daysInMonth(year, month))
	serial := daysFromCivil(year, month, day) + int64(p.Days)
	if serial < minCivilDay || serial > maxCivilDay {
		return dateAddOverflow(d, p)
	}
	return civilFromDays(serial), nil
}

func dateAddOverflow(d Date, p Period) (Date, error) {
	return Date{}, newTimeError(
		ErrOverflow,
		"date addition leaves the supported civil domain",
		fmt.Sprintf("date=%s period=%s", d, p.String()),
		"use a smaller period so the resulting year remains between 0000 and 9999",
	)
}

// DaysUntil returns the signed number of calendar days from d to other.
func (d Date) DaysUntil(other Date) int {
	return other.dayNumber() - d.dayNumber()
}

const (
	minCivilDay int64 = -60       // 0000-01-01
	maxCivilDay int64 = 3_652_364 // 9999-12-31
)

func (d Date) dayNumber() int {
	return int(daysFromCivil(int64(d.Year()), d.Month(), d.Day()))
}

func daysFromCivil(year int64, m time.Month, day int) int64 {
	month := int64(m)
	if month <= 2 {
		year--
	}
	era := divFloor64(year, 400)
	yearOfEra := year - era*400
	monthPrime := month - 3
	if monthPrime < 0 {
		monthPrime += 12
	}
	dayOfYear := (153*monthPrime+2)/5 + int64(day) - 1
	dayOfEra := yearOfEra*365 + yearOfEra/4 - yearOfEra/100 + dayOfYear
	return era*146097 + dayOfEra
}

func civilFromDays(z int64) Date {
	era := divFloor64(z, 146097)
	dayOfEra := z - era*146097
	yearOfEra := (dayOfEra - dayOfEra/1460 + dayOfEra/36524 - dayOfEra/146096) / 365
	year := yearOfEra + era*400
	dayOfYear := dayOfEra - (365*yearOfEra + yearOfEra/4 - yearOfEra/100)
	monthPrime := (5*dayOfYear + 2) / 153
	day := dayOfYear - (153*monthPrime+2)/5 + 1
	month := monthPrime + 3
	if monthPrime >= 10 {
		month -= 12
	}
	if month <= 2 {
		year++
	}
	return dateFromComponents(int(year), time.Month(month), int(day))
}

func divFloor64(n, d int64) int64 {
	q := n / d
	r := n % d
	if r != 0 && (r < 0) != (d < 0) {
		q--
	}
	return q
}

func isLeapYear(year int64) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

var (
	monthLengths    = [13]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	daysBeforeMonth = [2][13]int{
		{0, 0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334},
		{0, 0, 31, 60, 91, 121, 152, 182, 213, 244, 274, 305, 335},
	}
)

func daysInMonth(year int64, month time.Month) int {
	if month == time.February && isLeapYear(year) {
		return 29
	}
	if month < time.January || month > time.December {
		return 0
	}
	return monthLengths[month]
}

// Compare returns -1 if d is before other, 0 if equal, 1 if d is after other.
func (d Date) Compare(other Date) int {
	return cmp.Or(
		cmp.Compare(d.yearOff, other.yearOff),
		cmp.Compare(d.monthOff, other.monthOff),
		cmp.Compare(d.dayOff, other.dayOff),
	)
}

// Weekday returns the day of the week (Sunday = 0 through Saturday = 6).
func (d Date) Weekday() time.Weekday {
	// daysFromCivil(0, Jan, 1) == -60 (Saturday = 6). Adding 66 keeps the
	// dividend non-negative for all civil years 0000..9999 and maps -60 -> 6.
	return time.Weekday((daysFromCivil(int64(d.Year()), d.Month(), d.Day()) + 66) % 7)
}

// YearDay returns the day of the year (1..366).
func (d Date) YearDay() int {
	leap := 0
	if isLeapYear(int64(d.Year())) {
		leap = 1
	}
	return daysBeforeMonth[leap][d.Month()] + d.Day()
}

// ISOWeek returns the ISO 8601 year and week number (1..53).
func (d Date) ISOWeek() (year, week int) {
	y := d.Year()
	wd := d.Weekday()
	isoWD := (int(wd)+6)%7 + 1 // Monday=1 .. Sunday=7
	w := (d.YearDay() + 10 - isoWD) / 7
	switch {
	case w < 1:
		return y - 1, isoWeeksInYear(y - 1)
	case w > isoWeeksInYear(y):
		return y + 1, 1
	default:
		return y, w
	}
}

func isoWeeksInYear(year int) int {
	// A Gregorian year has 53 ISO weeks iff Jan 1 is Thursday, or it is a leap
	// year and Jan 1 is Wednesday.
	jan1WD := (daysFromCivil(int64(year), time.January, 1) + 66) % 7
	if jan1WD < 0 {
		jan1WD += 7
	}
	if jan1WD == int64(time.Thursday) || (jan1WD == int64(time.Wednesday) && isLeapYear(int64(year))) {
		return 53
	}
	return 52
}

// DaysInMonth returns the number of days in the date's month.
func (d Date) DaysInMonth() int {
	return daysInMonth(int64(d.Year()), d.Month())
}

// IsLeapYear reports whether the date's year is a leap year.
func (d Date) IsLeapYear() bool {
	return isLeapYear(int64(d.Year()))
}

// String returns the ISO 8601 date string "YYYY-MM-DD".
func (d Date) String() string {
	var buf [10]byte
	return string(appendDate(buf[:0], d))
}

const asciiDigits = "0123456789"

func appendDate(dst []byte, d Date) []byte {
	y := d.Year()
	m := int(d.Month())
	day := d.Day()
	return append(dst,
		asciiDigits[y/1000],
		asciiDigits[(y/100)%10],
		asciiDigits[(y/10)%10],
		asciiDigits[y%10],
		'-',
		asciiDigits[m/10],
		asciiDigits[m%10],
		'-',
		asciiDigits[day/10],
		asciiDigits[day%10],
	)
}

// AppendText appends the canonical ISO 8601 date "YYYY-MM-DD" to b.
func (d Date) AppendText(b []byte) ([]byte, error) {
	return appendDate(b, d), nil
}

// MarshalText encodes d as "YYYY-MM-DD".
func (d Date) MarshalText() ([]byte, error) {
	return d.AppendText(make([]byte, 0, 10))
}

// UnmarshalText decodes d from "YYYY-MM-DD" and replaces d only after validation
// succeeds. Callers must not read or write the same receiver concurrently.
func (d *Date) UnmarshalText(text []byte) error {
	parsed, err := parseWireDate(string(text))
	if err != nil {
		return attachTextInput(err, text)
	}
	*d = parsed
	return nil
}

// validateDateComponents returns a non-empty error message if the date is invalid,
// or an empty string if valid.
func validateDateComponents(year, month, day int) string {
	if msg := validateDateYearMonth(year, month); msg != "" {
		return msg
	}
	if day < 1 || day > 31 {
		return fmt.Sprintf("invalid day %d: must be 1-31", day)
	}
	if day > daysInMonth(int64(year), time.Month(month)) {
		return "day does not exist in the selected month"
	}
	return ""
}

func validateDateYearMonth(year, month int) string {
	if year < 0 || year > 9999 {
		return fmt.Sprintf("invalid year %d: must be 0-9999", year)
	}
	if month < 1 || month > 12 {
		return fmt.Sprintf("invalid month %d: must be 1-12", month)
	}
	return ""
}
