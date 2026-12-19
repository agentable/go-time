package gotime

import (
	"cmp"
	"fmt"
	"time"

	"encoding/json/v2"
)

// Date is a calendar date without time or timezone information.
type Date struct {
	year  int
	month time.Month
	day   int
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
	return Date{year: year, month: month, day: day}
}

// DateFromTime extracts the date from a time.Time using its location.
// It returns ErrOverflow when the projected year is outside 0000..9999.
func DateFromTime(t time.Time) (Date, error) {
	d := dateFromTimeTrusted(t)
	if d.year < 0 || d.year > 9999 {
		return Date{}, newTimeError(
			ErrOverflow,
			"date year is outside the supported civil domain",
			fmt.Sprintf("year=%d", d.year),
			"use a time whose projected year is between 0000 and 9999",
		)
	}
	return d, nil
}

func dateFromTimeTrusted(t time.Time) Date {
	return dateFromComponents(t.Date())
}

// Year returns the year component.
func (d Date) Year() int { return d.year }

// Month returns the month component.
func (d Date) Month() time.Month { return d.month }

// Day returns the day component.
func (d Date) Day() int { return d.day }

// IsZero reports whether d is the zero value.
func (d Date) IsZero() bool { return d.year == 0 && d.month == 0 && d.day == 0 }

// Equal reports whether d and other represent the same calendar date.
func (d Date) Equal(other Date) bool {
	return d.year == other.year && d.month == other.month && d.day == other.day
}

// Before reports whether d is before other.
func (d Date) Before(other Date) bool { return d.Compare(other) < 0 }

// After reports whether d is after other.
func (d Date) After(other Date) bool { return d.Compare(other) > 0 }

// Add returns a new Date advanced by p (calendar arithmetic).
// Month/year arithmetic applies end-of-month clamping. To move back, pass a
// negative Period literal or handle the error returned by Period.Negate.
// Add returns ErrInvalidDate for an invalid receiver and ErrOverflow when the
// result would leave the supported civil year domain.
func (d Date) Add(p Period) (Date, error) {
	if msg := validateDateComponents(d.year, int(d.month), d.day); msg != "" {
		return Date{}, newTimeError(
			ErrInvalidDate,
			msg,
			d.String(),
			"construct Date with NewDate before applying calendar arithmetic",
		)
	}

	monthIndex := int64(d.month) - 1 + int64(p.Months)
	year := int64(d.year) + int64(p.Years) + monthIndex/12
	monthIndex %= 12
	if monthIndex < 0 {
		monthIndex += 12
		year--
	}

	month := time.Month(monthIndex + 1)
	day := min(d.day, daysInMonth(year, month))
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
// It returns ErrInvalidDate if either endpoint is invalid.
func (d Date) DaysUntil(other Date) (int, error) {
	if msg := validateDateComponents(d.year, int(d.month), d.day); msg != "" {
		return 0, newTimeError(
			ErrInvalidDate,
			msg,
			d.String(),
			"construct the start Date with NewDate before calculating a day difference",
		)
	}
	if msg := validateDateComponents(other.year, int(other.month), other.day); msg != "" {
		return 0, newTimeError(
			ErrInvalidDate,
			msg,
			other.String(),
			"construct the end Date with NewDate before calculating a day difference",
		)
	}
	return other.dayNumber() - d.dayNumber(), nil
}

const (
	minCivilDay int64 = -60       // 0000-01-01
	maxCivilDay int64 = 3_652_364 // 9999-12-31
)

func (d Date) dayNumber() int {
	return int(daysFromCivil(int64(d.year), d.month, d.day))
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

var monthLengths = [13]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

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
		cmp.Compare(d.year, other.year),
		cmp.Compare(d.month, other.month),
		cmp.Compare(d.day, other.day),
	)
}

// toTime returns the Date as a time.Time at midnight UTC.
func (d Date) toTime() time.Time {
	return time.Date(d.year, d.month, d.day, 0, 0, 0, 0, time.UTC)
}

// Weekday returns the day of the week (Sunday = 0 through Saturday = 6).
// It returns ErrInvalidDate when d is not a valid complete calendar date.
func (d Date) Weekday() (time.Weekday, error) {
	if err := d.calendarQueryError(); err != nil {
		return time.Weekday(0), err
	}
	return d.toTime().Weekday(), nil
}

// ISOWeek returns the ISO 8601 year and week number.
// It returns ErrInvalidDate when d is not a valid complete calendar date.
func (d Date) ISOWeek() (year, week int, err error) {
	if err := d.calendarQueryError(); err != nil {
		return 0, 0, err
	}
	year, week = d.toTime().ISOWeek()
	return year, week, nil
}

// YearDay returns the day of the year (1–366).
// It returns ErrInvalidDate when d is not a valid complete calendar date.
func (d Date) YearDay() (int, error) {
	if err := d.calendarQueryError(); err != nil {
		return 0, err
	}
	return d.toTime().YearDay(), nil
}

// DaysInMonth returns the number of days in the date's month.
// It returns ErrInvalidDate when the year or month is invalid. The day is not
// validated because it does not affect the result.
func (d Date) DaysInMonth() (int, error) {
	if msg := validateDateYearMonth(d.year, int(d.month)); msg != "" {
		return 0, newTimeError(
			ErrInvalidDate,
			msg,
			d.String(),
			"use a year from 0000 through 9999 and a month from January through December",
		)
	}
	return daysInMonth(int64(d.year), d.month), nil
}

func (d Date) calendarQueryError() error {
	if msg := validateDateComponents(d.year, int(d.month), d.day); msg != "" {
		return newTimeError(
			ErrInvalidDate,
			msg,
			d.String(),
			"construct Date with NewDate before querying calendar-derived values",
		)
	}
	return nil
}

// IsLeapYear reports whether the date's year is a leap year.
// It is a year-only query and does not validate the month or day.
func (d Date) IsLeapYear() bool {
	return isLeapYear(int64(d.year))
}

// String returns the ISO 8601 date string "YYYY-MM-DD".
func (d Date) String() string {
	if d.year < 0 || d.year > 9999 || d.month < 0 || d.month > 99 || d.day < 0 || d.day > 99 {
		return fmt.Sprintf("%04d-%02d-%02d", d.year, int(d.month), d.day)
	}
	var buf [10]byte
	return string(appendDate(buf[:0], d))
}

const asciiDigits = "0123456789"

func appendDate(dst []byte, d Date) []byte {
	y := d.year
	m := int(d.month)
	day := d.day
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

// MarshalJSON encodes the date as a JSON string.
func (d Date) MarshalJSON() ([]byte, error) {
	if msg := validateDateComponents(d.year, int(d.month), d.day); msg != "" {
		return nil, newTimeError(
			ErrInvalidDate,
			msg,
			d.String(),
			"marshal a Date constructed with NewDate",
		)
	}
	return json.Marshal(d.String())
}

// UnmarshalJSON decodes the date from a JSON string
// and replaces d. Callers must not read or write the same receiver concurrently.
func (d *Date) UnmarshalJSON(b []byte) error {
	value, err := unmarshalJSONString(b, "date")
	if err != nil {
		return err
	}
	t, err := time.Parse("2006-01-02", value)
	if err != nil {
		return newTimeErrorWithCause(
			ErrInvalidDate,
			err,
			"date value is not a valid calendar date",
			value,
			"use a real calendar date such as 2026-03-27",
		)
	}
	*d = dateFromTimeTrusted(t)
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
		return fmt.Sprintf("date %04d-%02d-%02d does not exist", year, month, day)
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
