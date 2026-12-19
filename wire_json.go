package gotime

import (
	"fmt"
	"strings"
	"time"

	"encoding/json/v2"
)

func unmarshalJSONWire(b []byte, out any) error {
	if err := json.Unmarshal(b, out, json.RejectUnknownMembers(true)); err != nil {
		return newTimeErrorWithCause(
			ErrInvalidFormat,
			err,
			"JSON does not match the required wire structure",
			"",
			"provide the documented JSON string or closed object with matching value types",
		)
	}
	return nil
}

func unmarshalJSONString(b []byte, typeName string) (string, error) {
	var value string
	if err := unmarshalJSONWire(b, &value); err != nil {
		return "", err
	}
	if err := requireJSONString(typeName, "", value); err != nil {
		return "", err
	}
	return value, nil
}

func requireJSONString(typeName, field, value string) error {
	if value != "" {
		return nil
	}
	if field == "" {
		return newTimeError(ErrInvalidFormat, typeName+" requires a non-empty string", "",
			"provide the documented value as a non-empty JSON string")
	}
	return newTimeError(
		ErrInvalidFormat,
		fmt.Sprintf("%s %s is required", typeName, field),
		"",
		fmt.Sprintf("include a non-empty %s field in %s JSON", field, typeName),
	)
}

func requireJSONPrecision(value string) error {
	index := strings.IndexAny(value, ".,")
	if index < 0 {
		return nil
	}
	digits := 0
	for i := index + 1; i < len(value); i++ {
		if !isASCIIDigit(value[i]) {
			break
		}
		digits++
	}
	if digits <= 9 {
		return nil
	}
	return newTimeError(ErrInvalidFormat, "fractional seconds exceed nanosecond precision", value,
		"use at most 9 fractional second digits; wire decoding never truncates precision")
}

// isJSONInstantShape checks YYYY-MM-DDTHH:MM:SS[.<digits>](Z|[+-]HH:MM) without regexes.
func isJSONInstantShape(s string) bool {
	if len(s) < 20 {
		return false
	}
	if !allASCIIDigits(s[0:4]) || s[4] != '-' || !allASCIIDigits(s[5:7]) || s[7] != '-' || !allASCIIDigits(s[8:10]) ||
		s[10] != 'T' || !allASCIIDigits(s[11:13]) || s[13] != ':' || !allASCIIDigits(s[14:16]) || s[16] != ':' || !allASCIIDigits(s[17:19]) {
		return false
	}
	i := 19
	if i < len(s) && s[i] == '.' {
		i++
		start := i
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
		}
		if i == start {
			return false
		}
	}
	rest := s[i:]
	if rest == "Z" {
		return true
	}
	return len(rest) == 6 && (rest[0] == '+' || rest[0] == '-') &&
		allASCIIDigits(rest[1:3]) && rest[3] == ':' && allASCIIDigits(rest[4:6])
}

func parseJSONInstant(value string) (Instant, error) {
	// Preserve stdlib parse causes before checking the narrower wire profile.
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return Instant{}, newTimeErrorWithCause(ErrInvalidFormat, err,
			"instant is not valid RFC3339", value,
			"use an RFC3339 instant such as 2026-03-27T04:00:00Z")
	}
	if !isJSONInstantShape(value) {
		return Instant{}, newTimeError(ErrInvalidFormat,
			"instant does not match the JSON wire grammar", value,
			"use YYYY-MM-DDTHH:MM:SS with optional decimal-point seconds and Z or a signed HH:MM offset")
	}
	if !strings.HasSuffix(value, "Z") {
		offset := value[len(value)-len("-07:00"):]
		if _, err := parseOffsetSeconds(offset); err != nil {
			return Instant{}, newTimeErrorWithCause(ErrInvalidFormat, err,
				"instant offset is outside the JSON wire range", value,
				"use offset hours 00-23 and minutes 00-59")
		}
	}
	if err := requireJSONPrecision(value); err != nil {
		return Instant{}, err
	}
	parsed := InstantFromTime(t)
	if err := parsed.ValidateWire(); err != nil {
		return Instant{}, err
	}
	return parsed, nil
}

// isJSONClockShape checks HH:MM:SS[.<1..9 digits>] without regexes.
func isJSONClockShape(s string) bool {
	if len(s) < 8 {
		return false
	}
	if !allASCIIDigits(s[0:2]) || s[2] != ':' || !allASCIIDigits(s[3:5]) || s[5] != ':' || !allASCIIDigits(s[6:8]) {
		return false
	}
	if len(s) == 8 {
		return true
	}
	if s[8] != '.' {
		return false
	}
	frac := s[9:]
	return len(frac) >= 1 && len(frac) <= 9 && allASCIIDigits(frac)
}

func requireJSONClock(value string) error {
	if isJSONClockShape(value) {
		return nil
	}
	return newTimeError(ErrInvalidFormat, "clock does not match the JSON wire grammar", value,
		"use HH:MM:SS with at most nine decimal-point fraction digits and no offset")
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func allASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if !isASCIIDigit(s[i]) {
			return false
		}
	}
	return true
}
