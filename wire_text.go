package gotime

import (
	"encoding"
	"encoding/json/v2"
	"errors"
	"time"
)

// Compile-time guarantees for the standard text and streaming JSON codecs.
var (
	_ encoding.TextAppender    = Instant{}
	_ encoding.TextMarshaler   = Instant{}
	_ encoding.TextUnmarshaler = (*Instant)(nil)

	_ encoding.TextAppender    = Date{}
	_ encoding.TextMarshaler   = Date{}
	_ encoding.TextUnmarshaler = (*Date)(nil)

	_ encoding.TextAppender    = Time{}
	_ encoding.TextMarshaler   = Time{}
	_ encoding.TextUnmarshaler = (*Time)(nil)

	_ encoding.TextAppender    = LocalDateTime{}
	_ encoding.TextMarshaler   = LocalDateTime{}
	_ encoding.TextUnmarshaler = (*LocalDateTime)(nil)

	_ encoding.TextAppender    = Duration(0)
	_ encoding.TextMarshaler   = Duration(0)
	_ encoding.TextUnmarshaler = (*Duration)(nil)

	_ encoding.TextAppender    = Period{}
	_ encoding.TextMarshaler   = Period{}
	_ encoding.TextUnmarshaler = (*Period)(nil)

	_ encoding.TextAppender    = Zone{}
	_ encoding.TextMarshaler   = Zone{}
	_ encoding.TextUnmarshaler = (*Zone)(nil)

	_ json.MarshalerTo     = DateTime{}
	_ json.UnmarshalerFrom = (*DateTime)(nil)

	_ json.MarshalerTo     = Interval{}
	_ json.UnmarshalerFrom = (*Interval)(nil)
)

func emptyTextError(typeName string) error {
	return newTimeError(
		ErrInvalidFormat,
		typeName+" requires a non-empty string",
		"",
		"provide the documented value as a non-empty text string",
	)
}

func attachStringInput(err error, input string) error {
	if err == nil {
		return nil
	}
	if te, ok := errors.AsType[*TimeError](err); ok && te.Input == "" {
		te.Input = input
	}
	return err
}

// attachTextInput sets TimeError.Input only on the cold error path so callers
// can pass string(text) into wire parsers without heap-allocating on success.
func attachTextInput(err error, text []byte) error {
	if err == nil {
		return nil
	}
	if te, ok := errors.AsType[*TimeError](err); ok && te.Input == "" {
		te.Input = string(text)
	}
	return err
}

// parseWireInstant parses the strict wire instant grammar:
// YYYY-MM-DDTHH:MM:SS[.<1..9 digits>](Z|[+-]HH:MM).
// Callers attach Input on error via attachTextInput so s never escapes on success.
func parseWireInstant(s string) (Instant, error) {
	if s == "" {
		return Instant{}, emptyTextError("instant")
	}
	if len(s) < 20 || s[10] != 'T' {
		return Instant{}, newTimeError(
			ErrInvalidFormat,
			"instant does not match the wire grammar",
			"",
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and Z or a signed HH:MM offset",
		)
	}
	year, mon, day, okDate := scanISODate(s[:10])
	if !okDate {
		return Instant{}, newTimeError(
			ErrInvalidFormat,
			"instant does not match the wire grammar",
			"",
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and Z or a signed HH:MM offset",
		)
	}

	// Split clock and offset suffix.
	offsetIdx := len(s) - 1
	if s[offsetIdx] != 'Z' {
		if len(s) < 25 {
			return Instant{}, newTimeError(
				ErrInvalidFormat,
				"instant does not match the wire grammar",
				"",
				"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and Z or a signed HH:MM offset",
			)
		}
		offsetIdx = len(s) - 6
	}
	clockText := s[11:offsetIdx]
	offsetText := s[offsetIdx:]

	offsetSec, rangeOK, shapeOK := scanOffsetSeconds(offsetText, true)
	if !shapeOK {
		return Instant{}, newTimeError(
			ErrInvalidFormat,
			"instant does not match the wire grammar",
			"",
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and Z or a signed HH:MM offset",
		)
	}
	hour, min, sec, nsec, precisionExceeded, clockShapeOK := scanWireClock(clockText)
	if !clockShapeOK {
		return Instant{}, newTimeError(
			ErrInvalidFormat,
			"instant does not match the wire grammar",
			"",
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and Z or a signed HH:MM offset",
		)
	}
	if precisionExceeded {
		return Instant{}, newTimeError(
			ErrInvalidFormat,
			"fractional seconds exceed nanosecond precision",
			"",
			"use at most 9 fractional second digits; wire decoding never truncates precision",
		)
	}
	if msg := validateDateComponents(year, mon, day); msg != "" {
		return Instant{}, newTimeError(
			ErrInvalidDate,
			msg,
			"",
			"provide a real calendar date, e.g. 2026-03-27T04:00:00Z",
		)
	}
	if msg := validateTimeComponents(hour, min, sec, nsec); msg != "" {
		return Instant{}, newTimeError(
			ErrInvalidTime,
			msg,
			"",
			"use hours 00-23 and minutes and seconds 00-59",
		)
	}
	if !rangeOK {
		return Instant{}, newTimeError(
			ErrInvalidFormat,
			"instant offset is outside the wire range",
			"",
			"use offset hours 00-23 and minutes 00-59",
		)
	}
	parsed := buildOffsetInstant(year, mon, day, hour, min, sec, nsec, offsetSec)
	if !parsed.inWireYearRange() {
		return Instant{}, newTimeError(
			ErrOverflow,
			"timestamp falls outside the supported UTC year range",
			"",
			"provide a timestamp whose UTC year is between 0000 and 9999 after applying the offset",
		)
	}
	return parsed, nil
}

func parseWireDate(s string) (Date, error) {
	if s == "" {
		return Date{}, emptyTextError("date")
	}
	year, mon, day, ok := scanISODate(s)
	if !ok {
		return Date{}, newTimeError(
			ErrInvalidFormat,
			"date does not match the wire grammar",
			"",
			"use YYYY-MM-DD, e.g. 2026-03-27",
		)
	}
	if msg := validateDateComponents(year, mon, day); msg != "" {
		return Date{}, newTimeError(
			ErrInvalidDate,
			msg,
			"",
			"use a real calendar date such as 2026-03-27",
		)
	}
	return dateFromComponents(year, time.Month(mon), day), nil
}

func parseWireTime(s string) (Time, error) {
	if s == "" {
		return Time{}, emptyTextError("time")
	}
	hour, min, sec, nsec, precisionExceeded, shapeOK := scanWireClock(s)
	if !shapeOK {
		return Time{}, newTimeError(
			ErrInvalidFormat,
			"clock does not match the wire grammar",
			"",
			"use HH:MM:SS with at most nine decimal-point fraction digits and no offset",
		)
	}
	if precisionExceeded {
		return Time{}, newTimeError(
			ErrInvalidFormat,
			"fractional seconds exceed nanosecond precision",
			"",
			"use at most 9 fractional second digits; wire decoding never truncates precision",
		)
	}
	if msg := validateTimeComponents(hour, min, sec, nsec); msg != "" {
		return Time{}, newTimeError(
			ErrInvalidTime,
			msg,
			"",
			"use a clock time such as 13:30:45 or 13:30:45.123",
		)
	}
	return timeFromComponents(hour, min, sec, nsec), nil
}

func parseWireLocalDateTime(s string) (LocalDateTime, error) {
	if s == "" {
		return LocalDateTime{}, emptyTextError("local_datetime")
	}
	if len(s) < 19 || s[10] != 'T' {
		return LocalDateTime{}, newTimeError(
			ErrInvalidFormat,
			"local datetime does not match the wire grammar",
			"",
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and no offset",
		)
	}
	year, mon, day, okDate := scanISODate(s[:10])
	if !okDate {
		return LocalDateTime{}, newTimeError(
			ErrInvalidFormat,
			"local datetime does not match the wire grammar",
			"",
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and no offset",
		)
	}
	hour, min, sec, nsec, precisionExceeded, clockShapeOK := scanWireClock(s[11:])
	if !clockShapeOK {
		return LocalDateTime{}, newTimeError(
			ErrInvalidFormat,
			"local datetime does not match the wire grammar",
			"",
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and no offset",
		)
	}
	if precisionExceeded {
		return LocalDateTime{}, newTimeError(
			ErrInvalidFormat,
			"fractional seconds exceed nanosecond precision",
			"",
			"use at most 9 fractional second digits; wire decoding never truncates precision",
		)
	}
	if msg := validateDateComponents(year, mon, day); msg != "" {
		return LocalDateTime{}, newTimeError(
			ErrInvalidDate,
			msg,
			"",
			"use a real calendar date such as 2026-03-27",
		)
	}
	if msg := validateTimeComponents(hour, min, sec, nsec); msg != "" {
		return LocalDateTime{}, newTimeError(
			ErrInvalidTime,
			msg,
			"",
			"use a clock time such as 13:30:45 or 13:30:45.123",
		)
	}
	return NewLocalDateTime(
		dateFromComponents(year, time.Month(mon), day),
		timeFromComponents(hour, min, sec, nsec),
	), nil
}
