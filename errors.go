package gotime

import "errors"

// ErrorCode is the stable machine-readable JSON/wire category.
type ErrorCode string

// Error code constants — string-typed, prefixed Code*. These are the
// stable codes that appear in JSON, logs, and tooling. Pair each with
// a sentinel error below for use in errors.Is matching.
const (
	// CodeInvalidFormat reports empty, unparseable, or syntactically invalid input.
	CodeInvalidFormat ErrorCode = "INVALID_FORMAT"
	// CodeInvalidDate reports an invalid calendar date.
	CodeInvalidDate ErrorCode = "INVALID_DATE"
	// CodeInvalidTime reports an invalid clock time.
	CodeInvalidTime ErrorCode = "INVALID_TIME"
	// CodeInvalidDuration reports an invalid duration string or negative length.
	CodeInvalidDuration ErrorCode = "INVALID_DURATION"
	// CodeInvalidPeriod reports an invalid period string.
	CodeInvalidPeriod ErrorCode = "INVALID_PERIOD"
	// CodeInvalidZone reports an invalid or unresolvable timezone identifier.
	CodeInvalidZone ErrorCode = "INVALID_ZONE"
	// CodeAmbiguousDate reports multiple plausible date interpretations.
	CodeAmbiguousDate ErrorCode = "AMBIGUOUS_DATE"
	// CodeNonexistentTime reports a local time that falls in a DST gap.
	CodeNonexistentTime ErrorCode = "NONEXISTENT_LOCAL_TIME"
	// CodeDuplicateTime reports a local time that occurs twice during DST fall-back.
	CodeDuplicateTime ErrorCode = "DUPLICATE_LOCAL_TIME"
	// CodeIntervalReversed reports an Interval where end is before start.
	CodeIntervalReversed ErrorCode = "INTERVAL_END_BEFORE_START"
	// CodeIntervalsDisjoint reports an Interval Union where the inputs do not touch.
	CodeIntervalsDisjoint ErrorCode = "INTERVALS_DISJOINT"
	// CodeOverflow reports arithmetic or range overflow.
	CodeOverflow ErrorCode = "OVERFLOW"
	// CodeIncompatibleTypes reports an operation on incompatible time types.
	CodeIncompatibleTypes ErrorCode = "INCOMPATIBLE_TYPES"
)

// TimeError is the structured error type for every failure in this package.
// It composes with the standard library: errors.Is matches the Err sentinel,
// while errors.As extracts Input, Hint, Message, and Code for inspection.
// Untrusted caller input lives exclusively in Input and is never interpolated
// into Message or Error(). JSON is diagnostic output: it omits Err and does not
// preserve sentinel or underlying-cause identity.
type TimeError struct {
	// Code is the stable machine-readable error code.
	Code ErrorCode `json:"code"`
	// Message is the static, safe diagnostic summary (never contains raw caller input).
	Message string `json:"message,omitzero"`
	// Input is the original input that triggered the error.
	Input string `json:"input,omitzero"`
	// Hint explains how to correct the input.
	Hint string `json:"hint,omitzero"`
	// Err is the unwrap chain containing the sentinel and any underlying cause.
	Err error `json:"-"`
}

func newTimeError(sentinel error, message, input, hint string) *TimeError {
	return newTimeErrorWithCause(sentinel, nil, message, input, hint)
}

func newTimeErrorWithCause(sentinel, cause error, message, input, hint string) *TimeError {
	err := sentinel
	if cause != nil {
		if errors.Is(cause, sentinel) {
			err = cause
		} else {
			err = errors.Join(sentinel, cause)
		}
	}
	return &TimeError{
		Code:    codeForSentinel(sentinel),
		Message: message,
		Input:   input,
		Hint:    hint,
		Err:     err,
	}
}

// Error implements the error interface. It combines the sentinel category with
// the safe diagnostic Message and omits raw caller Input.
func (e *TimeError) Error() string {
	if e == nil {
		return "<nil>"
	}
	sentinel := sentinelForCode(e.Code)
	if sentinel == nil {
		return "time error"
	}
	if e.Message != "" {
		return sentinel.Error() + ": " + e.Message
	}
	return sentinel.Error()
}

// Unwrap returns the chain containing the sentinel and any underlying cause.
func (e *TimeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Sentinel errors — one per ErrorCode. Use these with errors.Is for
// control-flow matching. Use errors.As(err, &te) or errors.AsType[*TimeError](err)
// to extract Input/Hint/Message from a returned *TimeError.
var (
	ErrInvalidFormat     = errors.New("invalid format")
	ErrInvalidDate       = errors.New("invalid date")
	ErrInvalidTime       = errors.New("invalid time")
	ErrInvalidDuration   = errors.New("invalid duration")
	ErrInvalidPeriod     = errors.New("invalid period")
	ErrInvalidZone       = errors.New("invalid zone")
	ErrAmbiguousDate     = errors.New("ambiguous date")
	ErrNonexistentTime   = errors.New("nonexistent local time")
	ErrDuplicateTime     = errors.New("duplicate local time")
	ErrIntervalReversed  = errors.New("interval end before start")
	ErrIntervalsDisjoint = errors.New("intervals disjoint")
	ErrOverflow          = errors.New("overflow")
	ErrIncompatibleTypes = errors.New("incompatible types")
)

func codeForSentinel(sentinel error) ErrorCode {
	switch {
	case errors.Is(sentinel, ErrInvalidFormat):
		return CodeInvalidFormat
	case errors.Is(sentinel, ErrInvalidDate):
		return CodeInvalidDate
	case errors.Is(sentinel, ErrInvalidTime):
		return CodeInvalidTime
	case errors.Is(sentinel, ErrInvalidDuration):
		return CodeInvalidDuration
	case errors.Is(sentinel, ErrInvalidPeriod):
		return CodeInvalidPeriod
	case errors.Is(sentinel, ErrInvalidZone):
		return CodeInvalidZone
	case errors.Is(sentinel, ErrAmbiguousDate):
		return CodeAmbiguousDate
	case errors.Is(sentinel, ErrNonexistentTime):
		return CodeNonexistentTime
	case errors.Is(sentinel, ErrDuplicateTime):
		return CodeDuplicateTime
	case errors.Is(sentinel, ErrIntervalReversed):
		return CodeIntervalReversed
	case errors.Is(sentinel, ErrIntervalsDisjoint):
		return CodeIntervalsDisjoint
	case errors.Is(sentinel, ErrOverflow):
		return CodeOverflow
	case errors.Is(sentinel, ErrIncompatibleTypes):
		return CodeIncompatibleTypes
	default:
		return ""
	}
}

func sentinelForCode(code ErrorCode) error {
	switch code {
	case CodeInvalidFormat:
		return ErrInvalidFormat
	case CodeInvalidDate:
		return ErrInvalidDate
	case CodeInvalidTime:
		return ErrInvalidTime
	case CodeInvalidDuration:
		return ErrInvalidDuration
	case CodeInvalidPeriod:
		return ErrInvalidPeriod
	case CodeInvalidZone:
		return ErrInvalidZone
	case CodeAmbiguousDate:
		return ErrAmbiguousDate
	case CodeNonexistentTime:
		return ErrNonexistentTime
	case CodeDuplicateTime:
		return ErrDuplicateTime
	case CodeIntervalReversed:
		return ErrIntervalReversed
	case CodeIntervalsDisjoint:
		return ErrIntervalsDisjoint
	case CodeOverflow:
		return ErrOverflow
	case CodeIncompatibleTypes:
		return ErrIncompatibleTypes
	default:
		return nil
	}
}
