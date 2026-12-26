package gotime

import "slices"

// Status is the outcome of a Parse call.
type Status string

const (
	// StatusResolved means Parse found exactly one interpretation.
	StatusResolved Status = "resolved"
	// StatusAmbiguous means Parse found multiple plausible interpretations.
	StatusAmbiguous Status = "ambiguous"
	// StatusInvalid means Parse could not parse the input.
	StatusInvalid Status = "invalid"
)

type statusTag uint8

const (
	statusNone statusTag = iota
	statusResolved
	statusAmbiguous
	statusInvalid
)

func (s statusTag) status() Status {
	switch s {
	case statusResolved:
		return StatusResolved
	case statusAmbiguous:
		return StatusAmbiguous
	case statusInvalid:
		return StatusInvalid
	default:
		return ""
	}
}

// Kind identifies the type of the parsed value.
type Kind string

const (
	// KindInstant identifies an absolute UTC timestamp.
	KindInstant Kind = "instant"
	// KindDateTime identifies a zoned local date-time.
	KindDateTime Kind = "datetime"
	// KindLocalDateTime identifies a local date-time without zone or offset.
	KindLocalDateTime Kind = "local_datetime"
	// KindDate identifies a calendar date.
	KindDate Kind = "date"
	// KindTime identifies a clock time.
	KindTime Kind = "time"
	// KindDuration identifies an exact-time duration.
	KindDuration Kind = "duration"
	// KindPeriod identifies a calendar period (years/months/days).
	KindPeriod Kind = "period"
	// KindInterval identifies a half-open time interval.
	KindInterval Kind = "interval"
)

type kindTag uint8

const (
	kindNone kindTag = iota
	kindInstant
	kindDateTime
	kindLocalDateTime
	kindDate
	kindTime
	kindDuration
	kindPeriod
	kindInterval
)

func (k kindTag) kind() Kind {
	switch k {
	case kindInstant:
		return KindInstant
	case kindDateTime:
		return KindDateTime
	case kindLocalDateTime:
		return KindLocalDateTime
	case kindDate:
		return KindDate
	case kindTime:
		return KindTime
	case kindDuration:
		return KindDuration
	case kindPeriod:
		return KindPeriod
	case kindInterval:
		return KindInterval
	default:
		return ""
	}
}

type ambiguityCause uint8

const (
	ambiguityNone ambiguityCause = iota
	ambiguityDateOrder
	ambiguityDuplicateTime
)

// Value is implemented by every concrete time value returned by Parse.
// The interface is sealed to types defined in package gotime so callers can
// type-switch exhaustively over resolved values.
type Value interface {
	isTimeValue()
}

func (Instant) isTimeValue()       {}
func (DateTime) isTimeValue()      {}
func (LocalDateTime) isTimeValue() {}
func (Date) isTimeValue()          {}
func (Time) isTimeValue()          {}
func (Duration) isTimeValue()      {}
func (Period) isTimeValue()        {}
func (Interval) isTimeValue()      {}

// WarningCode classifies a parse warning. Warnings are non-fatal lossy
// assumptions; they never change Status.
type WarningCode string

const (
	// WarnAssumedZone reports that a default Zone was applied because the
	// input did not carry an explicit zone or offset.
	WarnAssumedZone WarningCode = "assumed_zone"
	// WarnTruncatedPrecision reports that input precision exceeded what the
	// target type can represent and was truncated.
	WarnTruncatedPrecision WarningCode = "truncated_precision"
	// WarnInferredCalendar reports that a date/calendar interpretation was
	// inferred from date ordering.
	WarnInferredCalendar WarningCode = "inferred_calendar"
	// WarnDuplicateTime reports that a DST fall-back local time candidate is
	// one of multiple valid instants.
	WarnDuplicateTime WarningCode = "duplicate_time"
)

// Warning is a non-fatal advisory about a lossy assumption made during parsing.
type Warning struct {
	// Code classifies the warning.
	Code WarningCode `json:"code"`
	// Message is a short human-readable description.
	Message string `json:"message"`
	// Hint suggests how to silence the warning.
	Hint string `json:"hint,omitzero"`
}

// parsedPayload packs any of the 8 concrete Value types without boxing or unsafe.
//   - kindInstant:       a
//   - kindDateTime:      DateTime{instant: a, zone: zone}
//   - kindLocalDateTime: local
//   - kindDate:          local.date
//   - kindTime:          local.time
//   - kindDuration:      Duration(a.sec)
//   - kindPeriod:        period
//   - kindInterval:      Interval{start: a, end: b}
type parsedPayload struct {
	a      Instant
	b      Instant
	local  LocalDateTime
	period Period
}

func payloadFromValue(v Value) (kindTag, parsedPayload, Zone, bool) {
	switch x := v.(type) {
	case Instant:
		return kindInstant, parsedPayload{a: x}, Zone{}, true
	case DateTime:
		z := normalizeZone(x.zone)
		return kindDateTime, parsedPayload{a: x.instant}, z, true
	case LocalDateTime:
		return kindLocalDateTime, parsedPayload{local: x}, Zone{}, true
	case Date:
		return kindDate, parsedPayload{local: LocalDateTime{date: x}}, Zone{}, true
	case Time:
		return kindTime, parsedPayload{local: LocalDateTime{time: x}}, Zone{}, true
	case Duration:
		return kindDuration, parsedPayload{a: Instant{sec: int64(x)}}, Zone{}, true
	case Period:
		return kindPeriod, parsedPayload{period: x}, Zone{}, true
	case Interval:
		return kindInterval, parsedPayload{a: x.start, b: x.end}, Zone{}, true
	default:
		return kindNone, parsedPayload{}, Zone{}, false
	}
}

func valueFromPayload(k kindTag, p parsedPayload, z Zone) Value {
	switch k {
	case kindInstant:
		return p.a
	case kindDateTime:
		return DateTime{instant: p.a, zone: z}
	case kindLocalDateTime:
		return p.local
	case kindDate:
		return p.local.date
	case kindTime:
		return p.local.time
	case kindDuration:
		return Duration(p.a.sec)
	case kindPeriod:
		return p.period
	case kindInterval:
		return Interval{start: p.a, end: p.b}
	default:
		return nil
	}
}

// Candidate holds one resolved interpretation of an ambiguous parse.
// Candidate is flat and immutable: it cannot nest candidates or hold errors.
type Candidate struct {
	warnings []Warning
	zone     Zone
	payload  parsedPayload
	kind     kindTag
}

// NewCandidate constructs an immutable Candidate from a concrete Value and optional warnings.
func NewCandidate(v Value, warnings ...Warning) (Candidate, error) {
	k, p, z, ok := payloadFromValue(v)
	if !ok {
		return Candidate{}, newTimeError(
			ErrInvalidFormat,
			"candidate value must be a non-nil gotime.Value",
			"",
			"pass a concrete Instant, DateTime, LocalDateTime, Date, Time, Duration, Period, or Interval",
		)
	}
	return Candidate{
		warnings: slices.Clone(warnings),
		zone:     z,
		payload:  p,
		kind:     k,
	}, nil
}

// Kind identifies the concrete value kind of c.
func (c Candidate) Kind() Kind { return c.kind.kind() }

// Zone returns the timezone applied to c, or the zero Zone for zone-free kinds.
func (c Candidate) Zone() Zone { return c.zone }

// Warnings returns a caller-owned copy of warnings attached to c.
func (c Candidate) Warnings() []Warning { return slices.Clone(c.warnings) }

// Value returns the boxed concrete Value held by c, or nil for a zero Candidate.
func (c Candidate) Value() Value { return valueFromPayload(c.kind, c.payload, c.zone) }

// Instant returns the candidate Instant.
func (c Candidate) Instant() (Instant, bool) {
	if c.kind != kindInstant {
		return Instant{}, false
	}
	return c.payload.a, true
}

// DateTime returns the candidate DateTime.
func (c Candidate) DateTime() (DateTime, bool) {
	if c.kind != kindDateTime {
		return DateTime{}, false
	}
	return DateTime{instant: c.payload.a, zone: c.zone}, true
}

// LocalDateTime returns the candidate LocalDateTime.
func (c Candidate) LocalDateTime() (LocalDateTime, bool) {
	if c.kind != kindLocalDateTime {
		return LocalDateTime{}, false
	}
	return c.payload.local, true
}

// Date returns the candidate Date.
func (c Candidate) Date() (Date, bool) {
	if c.kind != kindDate {
		return Date{}, false
	}
	return c.payload.local.date, true
}

// Time returns the candidate Time.
func (c Candidate) Time() (Time, bool) {
	if c.kind != kindTime {
		return Time{}, false
	}
	return c.payload.local.time, true
}

// Duration returns the candidate Duration.
func (c Candidate) Duration() (Duration, bool) {
	if c.kind != kindDuration {
		return 0, false
	}
	return Duration(c.payload.a.sec), true
}

// Period returns the candidate Period.
func (c Candidate) Period() (Period, bool) {
	if c.kind != kindPeriod {
		return Period{}, false
	}
	return c.payload.period, true
}

// Interval returns the candidate Interval.
func (c Candidate) Interval() (Interval, bool) {
	if c.kind != kindInterval {
		return Interval{}, false
	}
	return Interval{start: c.payload.a, end: c.payload.b}, true
}

// ParseResult holds the immutable in-process outcome of Parse.
// Check Status before reading Value or calling typed comma-ok accessors.
type ParseResult struct {
	input      string
	warnings   []Warning
	candidates []Candidate
	err        *TimeError
	zone       Zone
	payload    parsedPayload
	status     statusTag
	kind       kindTag
	ambiguity  ambiguityCause
}

// NewResolvedResult constructs an immutable resolved ParseResult from a concrete Value.
func NewResolvedResult(input string, v Value, warnings ...Warning) (ParseResult, error) {
	k, p, z, ok := payloadFromValue(v)
	if !ok {
		return ParseResult{}, newTimeError(
			ErrInvalidFormat,
			"resolved result value must be a non-nil gotime.Value",
			input,
			"pass a concrete Instant, DateTime, LocalDateTime, Date, Time, Duration, Period, or Interval",
		)
	}
	return ParseResult{
		input:    input,
		warnings: slices.Clone(warnings),
		zone:     z,
		payload:  p,
		status:   statusResolved,
		kind:     k,
	}, nil
}

// NewAmbiguousResult constructs an immutable ambiguous ParseResult from at least
// two homogeneous candidates.
func NewAmbiguousResult(input string, candidates []Candidate, warnings ...Warning) (ParseResult, error) {
	if len(candidates) < 2 {
		return ParseResult{}, newTimeError(
			ErrInvalidFormat,
			"ambiguous result requires at least two candidates",
			input,
			"provide at least two resolved candidates of the same kind",
		)
	}
	kind := candidates[0].kind
	if kind == kindNone {
		return ParseResult{}, newTimeError(
			ErrInvalidFormat,
			"ambiguous candidate must have a concrete value",
			input,
			"construct each candidate with NewCandidate",
		)
	}
	copied := make([]Candidate, len(candidates))
	var zone Zone
	for i, c := range candidates {
		if c.kind != kind {
			return ParseResult{}, newTimeError(
				ErrInvalidFormat,
				"ambiguous candidates must all share the same kind",
				input,
				"ensure every candidate holds the same concrete value kind",
			)
		}
		if zone.IsZero() && !c.zone.IsZero() {
			zone = c.zone
		}
		c.warnings = slices.Clone(c.warnings)
		copied[i] = c
	}
	cause := ambiguityDateOrder
	if kind == kindDateTime || kind == kindInterval {
		cause = ambiguityDuplicateTime
	}
	return ParseResult{
		input:      input,
		warnings:   slices.Clone(warnings),
		candidates: copied,
		zone:       zone,
		status:     statusAmbiguous,
		kind:       kind,
		ambiguity:  cause,
	}, nil
}

// NewInvalidResult constructs an immutable invalid ParseResult.
// If err is nil, a default ErrInvalidFormat *TimeError is synthesized.
func NewInvalidResult(input string, err *TimeError) ParseResult {
	if err == nil {
		err = newTimeError(ErrInvalidFormat, "parse failed", input, "check the input format")
	} else {
		copied := *err
		copied.Input = input
		err = &copied
	}
	return ParseResult{
		input:  input,
		err:    err,
		status: statusInvalid,
	}
}

// Status reports whether parsing resolved, remained ambiguous, or failed.
// A zero ParseResult has an empty status and no parsed value.
func (r ParseResult) Status() Status { return r.status.status() }

// Kind identifies the parsed value type for resolved or ambiguous results.
func (r ParseResult) Kind() Kind { return r.kind.kind() }

// Input returns the original caller input passed to Parse.
func (r ParseResult) Input() string { return r.input }

// Zone returns the timezone applied when floating input was resolved into a
// zoned value, or the zero Zone for zone-free kinds.
func (r ParseResult) Zone() Zone { return r.zone }

// Warnings returns a caller-owned copy of non-fatal parse advisories.
func (r ParseResult) Warnings() []Warning { return slices.Clone(r.warnings) }

// Candidates returns a caller-owned copy of alternative interpretations when
// Status is StatusAmbiguous, or nil otherwise.
func (r ParseResult) Candidates() []Candidate { return slices.Clone(r.candidates) }

// Err returns a shallow copy of the structured *TimeError when Status is
// StatusInvalid, or nil otherwise.
func (r ParseResult) Err() *TimeError {
	if r.status != statusInvalid || r.err == nil {
		return nil
	}
	copied := *r.err
	return &copied
}

// Value returns the boxed concrete Value when Status is StatusResolved, or nil otherwise.
func (r ParseResult) Value() Value {
	if r.status != statusResolved {
		return nil
	}
	return valueFromPayload(r.kind, r.payload, r.zone)
}

// Instant returns the parsed Instant. ok is false unless Status is Resolved and Kind == KindInstant.
func (r ParseResult) Instant() (Instant, bool) {
	if r.status != statusResolved || r.kind != kindInstant {
		return Instant{}, false
	}
	return r.payload.a, true
}

// DateTime returns the parsed DateTime. ok is false unless Status is Resolved and Kind == KindDateTime.
func (r ParseResult) DateTime() (DateTime, bool) {
	if r.status != statusResolved || r.kind != kindDateTime {
		return DateTime{}, false
	}
	return DateTime{instant: r.payload.a, zone: r.zone}, true
}

// LocalDateTime returns the parsed LocalDateTime. ok is false unless Status is Resolved and Kind == KindLocalDateTime.
func (r ParseResult) LocalDateTime() (LocalDateTime, bool) {
	if r.status != statusResolved || r.kind != kindLocalDateTime {
		return LocalDateTime{}, false
	}
	return r.payload.local, true
}

// Date returns the parsed Date. ok is false unless Status is Resolved and Kind == KindDate.
func (r ParseResult) Date() (Date, bool) {
	if r.status != statusResolved || r.kind != kindDate {
		return Date{}, false
	}
	return r.payload.local.date, true
}

// Time returns the parsed Time. ok is false unless Status is Resolved and Kind == KindTime.
func (r ParseResult) Time() (Time, bool) {
	if r.status != statusResolved || r.kind != kindTime {
		return Time{}, false
	}
	return r.payload.local.time, true
}

// Duration returns the parsed Duration. ok is false unless Status is Resolved and Kind == KindDuration.
func (r ParseResult) Duration() (Duration, bool) {
	if r.status != statusResolved || r.kind != kindDuration {
		return 0, false
	}
	return Duration(r.payload.a.sec), true
}

// Period returns the parsed Period. ok is false unless Status is Resolved and Kind == KindPeriod.
func (r ParseResult) Period() (Period, bool) {
	if r.status != statusResolved || r.kind != kindPeriod {
		return Period{}, false
	}
	return r.payload.period, true
}

// Interval returns the parsed Interval. ok is false unless Status is Resolved and Kind == KindInterval.
func (r ParseResult) Interval() (Interval, bool) {
	if r.status != statusResolved || r.kind != kindInterval {
		return Interval{}, false
	}
	return Interval{start: r.payload.a, end: r.payload.b}, true
}

// Parse is the diagnostic dispatch entry point for formal ISO 8601, RFC 3339,
// slash dates, clock times, durations, periods, and intervals. It never returns
// a Go error — semantic states live on [ParseResult.Status].
//
// For natural-language input ("tomorrow", "明天下午三点半", "in 2 hours"), use
// package github.com/agentable/go-time/natural.
//
// When you already know which concrete type you expect, prefer the typed
// helpers ([ParseInstant], [ParseDateTime], [ParseLocalDateTime], [ParseDate],
// [ParseTime], [ParseDuration], [ParsePeriod], [ParseInterval]).
func Parse(input string, opts ...Option) ParseResult {
	cfg := applyOptions(opts)
	return parseWithConfig(input, &cfg)
}
